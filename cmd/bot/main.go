package main

import (
	"log/slog"
	"os"
	"traupoly/internal/bot"
	"traupoly/internal/config"
)

func main() {
	cfg, err := config.ParseConfig("./config.yaml")
	if err != nil {
		slog.Error("failed to parse config", "error", err)
		os.Exit(1)
	}

	bot, err := bot.NewBot(cfg)
	if err != nil {
		slog.Error("failed to create bot", "error", err)
		os.Exit(1)
	}

	bot.Start()
}
