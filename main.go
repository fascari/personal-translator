package main

import (
	"embed"
	"log/slog"
	"os"

	"github.com/fascari/personal-translator/internal/desktop"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	app := desktop.New(desktop.Options{
		Assets: assets,
		Logger: logger,
	})

	if err := app.Run(); err != nil {
		logger.Error("run application", "error", err)
		os.Exit(1)
	}
}
