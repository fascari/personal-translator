package main

import (
	"cmp"
	"context"
	"embed"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"

	"github.com/fascari/personal-translator/internal/desktop"
	"github.com/fascari/personal-translator/internal/keychain"
)

const (
	dataFolder      = "PersonalTranslator"
	keychainService = "com.fascari.personaltranslator"
)

var (
	//go:embed all:frontend/dist
	assets embed.FS

	version string
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	configDir, err := os.UserConfigDir()
	if err != nil {
		logger.Error("find the config folder", "error", err)
		os.Exit(1)
	}

	var userName string
	account, err := user.Current()
	if err != nil {
		logger.Warn("find the macOS user", "error", err)
	}
	if err == nil {
		userName = cmp.Or(account.Name, account.Username)
	}

	app, err := desktop.New(context.Background(), desktop.Options{
		Assets:  assets,
		Logger:  logger,
		DataDir: filepath.Join(configDir, dataFolder),
		Secrets: keychain.New(keychainService),

		UserName:   userName,
		OllamaHost: os.Getenv("OLLAMA_HOST"),

		Version: version,
	})
	if err != nil {
		logger.Error("build application", "error", err)
		os.Exit(1)
	}

	if err := app.Run(); err != nil {
		logger.Error("run application", "error", err)
		os.Exit(1)
	}
}
