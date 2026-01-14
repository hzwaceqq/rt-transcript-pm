package bot

import (
	"time"
	"traupoly/internal/config"
	"traupoly/internal/models"
	"traupoly/internal/monitoring"

	tele "gopkg.in/telebot.v4"
)

type UserContext struct {
	State   models.BotState
	Rules   models.MarketRules
	Session *monitoring.Session
}

type Bot struct {
	API    *tele.Bot
	Config *config.Config
	Users  map[int64]*UserContext
}

func NewBot(cfg *config.Config) (*Bot, error) {
	pref := tele.Settings{
		Token:  cfg.BotToken,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}
	b, err := tele.NewBot(pref)
	if err != nil {
		return nil, err
	}

	bot := &Bot{
		API:    b,
		Config: cfg,
		Users:  make(map[int64]*UserContext),
	}

	b.Handle("/start", bot.onStart)
	b.Handle("/stop", bot.onStop)
	b.Handle(tele.OnText, bot.onText)

	b.Handle("\fdelete_alert", func(c tele.Context) error {
		return c.Delete()
	})

	return bot, nil
}

func (b *Bot) Start() {
	b.API.Start()
}
