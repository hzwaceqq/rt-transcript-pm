package monitoring

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"
	"traupoly/internal/analyzer"
	"traupoly/internal/config"
	"traupoly/internal/deepgram"
	"traupoly/internal/ffmpeg"
	"traupoly/internal/models"

	tele "gopkg.in/telebot.v4"
)

type Session struct {
	ChatID        int64
	Bot           *tele.Bot
	Config        *config.Config
	Rules         models.MarketRules
	Cancel        context.CancelFunc
	StatusMsg     *tele.Message
	StartTime     time.Time
	LastCheckTime time.Time
	Counters      map[string]int
	HasAlerted    map[string]bool
}

func NewSession(bot *tele.Bot, cfg *config.Config, chatID int64, rules models.MarketRules) *Session {
	return &Session{
		Bot:        bot,
		Config:     cfg,
		ChatID:     chatID,
		Rules:      rules,
		Counters:   make(map[string]int),
		HasAlerted: make(map[string]bool),
	}
}

func (s *Session) UpdateDashboard(status string) {
	if s.StatusMsg == nil {
		return
	}

	var progressList strings.Builder
	for word, limit := range s.Rules.KeywordLimits {
		current := s.Counters[word]
		icon := "[X]"
		if current >= limit {
			icon = "[✓]"
		}
		progressList.WriteString(fmt.Sprintf("%s <b>%s:</b> %d/%d\n", icon, word, current, limit))
	}

	uptime := time.Since(s.StartTime).Round(time.Second)
	text := fmt.Sprintf(
		"<b>dashboard</b>\n\n"+
			"<b>event:</b> %s\n"+
			"<b>speaker:</b> %s\n\n"+
			"<blockquote>%s</blockquote>\n"+
			"<b>uptime:</b> %s\n"+
			"<b>last ai check:</b> %s\n"+
			"<b>status:</b> %s\n",
		s.Rules.Title,
		s.Rules.TargetSpeaker,
		progressList.String(),
		uptime,
		s.LastCheckTime.Format("15:04:05"),
		status,
	)

	s.Bot.Edit(s.StatusMsg, text, tele.ModeHTML)
}

func (s *Session) Start(streamLink string) {
	ctx, cancel := context.WithCancel(context.Background())
	s.Cancel = cancel
	s.StartTime = time.Now()

	msg, _ := s.Bot.Send(tele.ChatID(s.ChatID), "<b>initializing session...</b>", tele.ModeHTML)
	s.StatusMsg = msg
	s.UpdateDashboard("extracting stream url...")

	media := ffmpeg.NewMediaManager()
	defer media.Cleanup()

	directURL, err := media.GetDirectURL(ctx, streamLink)
	if err != nil {
		s.UpdateDashboard("error: " + err.Error())
		return
	}

	s.UpdateDashboard("connecting AI & Deepgram...")

	ai := analyzer.NewChatAnalyzer(s.Config.OpenaiApi)
	ai.SetRules(s.Rules)

	dg := deepgram.NewClient(s.Config.DeepgramApi)
	if err := dg.Connect(ctx); err != nil {
		s.UpdateDashboard("deepgram error: " + err.Error())
		return
	}
	defer dg.Close()

	audioPipe, _ := media.StartAudioPipe(ctx, directURL)
	go cmdStartPipe(audioPipe, dg)
	media.StartRecorder(ctx, directURL)

	s.UpdateDashboard("live monitoring (batch mode)")

	transcriptCh := dg.Listen()

	ticker := time.NewTicker(22 * time.Second)
	defer ticker.Stop()

	var textBuffer strings.Builder

	for {
		select {
		case <-ctx.Done():
			s.UpdateDashboard("stopped")
			return

		case resp, ok := <-transcriptCh:
			if !ok {
				return
			}
			if resp.IsFinal && len(resp.Channel.Alternatives) > 0 {
				text := resp.Channel.Alternatives[0].Transcript
				if len(text) > 3 {
					textBuffer.WriteString(text + " ")
				}
			}

		case <-ticker.C:
			s.LastCheckTime = time.Now()
			fullText := textBuffer.String()

			if len(fullText) < 10 {
				go s.UpdateDashboard("active (silence...)")
				continue
			}

			textBuffer.Reset()
			go s.UpdateDashboard("active (analyzing...)")

			verdict, err := ai.AnalyzeBatch(ctx, fullText)
			if err != nil {
				slog.Error("AI Error", "err", err)
				continue
			}

			somethingChanged := false

			for word, count := range verdict.Matches {
				if count > 0 {
					lowerWord := strings.ToLower(word)
					s.Counters[lowerWord] += count
					somethingChanged = true

					goal := s.Rules.KeywordLimits[lowerWord]
					if goal > 0 && s.Counters[lowerWord] >= goal && !s.HasAlerted[lowerWord] {
						slog.Info("reached goal", "word", word)

						clipName := fmt.Sprintf("alert_%d.mp4", time.Now().Unix())
						media.CreateClip(clipName)

						textAlert := fmt.Sprintf(
							"<b>goal reached!</b>\n\n"+
								"<b>keyword:</b> %s\n"+
								"<b>count:</b> %d / %d\n"+
								"<b>speaker:</b> %s\n\n"+
								"<b>quote:</b> \"%s\"\n"+
								"<b>uploading video proof...</b>",
							word, s.Counters[lowerWord], goal, verdict.SpeakerName, verdict.Quote,
						)
						s.Bot.Send(tele.ChatID(s.ChatID), textAlert, tele.ModeHTML)

						go func(w string, c int, q string) {
							clipName := fmt.Sprintf("alert_%d.mp4", time.Now().Unix())

							if err := media.CreateClip(clipName); err != nil {
								slog.Error("Clip failed", "err", err)
								return
							}
							defer os.Remove(clipName)

							menu := &tele.ReplyMarkup{}
							btnDelete := menu.Data("delete", "delete_alert")
							menu.Inline(menu.Row(btnDelete))

							caption := fmt.Sprintf(
								"<b>video proof</b> (%s)\n"+
									"<i>\"%s\"</i>",
								w, q,
							)

							video := &tele.Video{
								File:    tele.FromDisk(clipName),
								Caption: caption,
							}

							opts := &tele.SendOptions{
								ParseMode:   tele.ModeHTML,
								ReplyMarkup: menu,
							}

							s.Bot.Send(tele.ChatID(s.ChatID), video, opts)
						}(word, s.Counters[lowerWord], verdict.Quote)

						s.HasAlerted[lowerWord] = true
					}
				}
			}

			if somethingChanged {
				go s.UpdateDashboard("active (count updated)")
			} else {
				go s.UpdateDashboard("active")
			}
		}
	}
}

func (s *Session) Stop() {
	if s.Cancel != nil {
		s.Cancel()
	}
}

func cmdStartPipe(r io.ReadCloser, dg *deepgram.Client) error {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if err := dg.SendAudio(buf[:n]); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
	}
}
