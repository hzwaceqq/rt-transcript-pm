package bot

import (
	"context"
	"fmt"
	"strings"
	"traupoly/internal/analyzer"
	"traupoly/internal/markets"
	"traupoly/internal/models"
	"traupoly/internal/monitoring"

	tele "gopkg.in/telebot.v4"
)

func (b *Bot) onStart(c tele.Context) error {
	b.Users[c.Chat().ID] = &UserContext{State: models.StateIdle}
	return c.Send("<b>send me a polymarket event link to begin</b>", tele.ModeHTML)
}

func (b *Bot) onStop(c tele.Context) error {
	user, exists := b.Users[c.Chat().ID]
	if exists && user.Session != nil {
		user.Session.Stop()
		user.Session = nil
	}
	if exists {
		user.State = models.StateIdle
	}
	return c.Send("<b>session stopped. send new link to start</b>", tele.ModeHTML)
}

func (b *Bot) onText(c tele.Context) error {
	userID := c.Chat().ID
	user, exists := b.Users[userID]
	if !exists {
		user = &UserContext{State: models.StateIdle}
		b.Users[userID] = user
	}

	text := c.Text()

	switch user.State {
	case models.StateIdle:
		return b.handleMarketLink(c, user, text)
	case models.StateWaitingStream:
		return b.handleStreamLink(c, user, text)
	case models.StateMonitoring:
		return c.Send("<b>already monitoring. send /stop to reset</b>", tele.ModeHTML)
	}
	return nil
}

func (b *Bot) handleMarketLink(c tele.Context, user *UserContext, url string) error {
	msg, _ := b.API.Send(c.Chat(), "<b>parsing polymarket data...</b>", tele.ModeHTML)

	title, rawText, err := markets.GetMarketDetails(url)
	if err != nil {
		b.API.Edit(msg, "<b>polymarket error: </b>"+err.Error())
		return nil
	}

	b.API.Edit(msg, "<b>ai is configuring rules for:</b>\n"+title, tele.ModeHTML)

	ai := analyzer.NewChatAnalyzer(b.Config.OpenaiApi)
	rules, err := ai.GenerateRules(context.Background(), rawText)
	if err != nil {
		b.API.Edit(msg, "<b>ai config error: </b>"+err.Error())
		return nil
	}

	rules.Title = title
	rules.Description = rawText

	user.Rules = rules
	user.State = models.StateWaitingStream

	var report strings.Builder
	for k, v := range rules.KeywordLimits {
		report.WriteString(fmt.Sprintf("- <b>%s</b> (goal: %d)\n", k, v))
	}

	response := fmt.Sprintf(
		"<b>ai configuration complete</b>\n\n"+
			"<b>event:</b> %s\n"+
			"<b>target speaker:</b> %s\n\n"+
			"<b>tracking rules:</b>\n\n%s\n"+
			"<b>now send the stream link:</b>",
		rules.Title, rules.TargetSpeaker, report.String(),
	)

	b.API.Edit(msg, response, tele.ModeHTML)
	return nil
}

func (b *Bot) handleStreamLink(c tele.Context, user *UserContext, url string) error {
	sess := monitoring.NewSession(b.API, b.Config, c.Chat().ID, user.Rules)
	user.Session = sess
	user.State = models.StateMonitoring

	go sess.Start(url)

	return nil
}
