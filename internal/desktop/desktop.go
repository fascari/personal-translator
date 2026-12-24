package desktop

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
)

const (
	appName      = "Personal Translator"
	databaseFile = "app.db"
)

type Options struct {
	Assets  fs.FS
	Logger  *slog.Logger
	DataDir string
	Secrets Secrets
}

func New(ctx context.Context, opts Options) (*application.App, error) {
	appOptions, err := newAppOptions(ctx, opts)
	if err != nil {
		return nil, err
	}

	app := application.New(appOptions)
	app.Menu.SetApplicationMenu(newMenu())
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  appName,
		Width:  560,
		Height: 620,
		URL:    "/",
	})
	return app, nil
}

func newAppOptions(ctx context.Context, opts Options) (application.Options, error) {
	db, err := database.Open(ctx, filepath.Join(opts.DataDir, databaseFile))
	if err != nil {
		return application.Options{}, fmt.Errorf("opening the app database: %w", err)
	}

	accounts := openai.NewAccounts(
		chatGPTRecords{store: connection.NewStore(db, time.Now)},
		chatGPTSecrets{Secrets: opts.Secrets},
		time.Now,
	)
	chatgpt := openai.New(openai.Options{
		Accounts: accounts,
		HostIDs:  settings.New(db),
		OpenBrowser: func(url string) error {
			return application.Get().Browser.OpenURL(url)
		},
		AgentName: appName,
	})

	translations := NewTranslationsService(TranslationsOptions{
		Translator: translate.New(chatGPTGenerator{
			responses: openai.NewResponses(openai.ResponsesOptions{Accounts: accounts}),
		}),
		Emit: func(delta TranslationDeltaDTO) {
			application.Get().Event.Emit(translationDeltaEvent, delta)
		},
		Logger: opts.Logger,
		IsDevelopment: sync.OnceValue(func() bool {
			return application.Get().Env.Info().Debug
		}),
	})

	return application.Options{
		Name:        appName,
		Description: "Translate and improve text in your own voice",
		Logger:      newWailsLogger(opts.Logger),
		Services: []application.Service{
			application.NewService(NewConnectionsService(chatgpt, accounts, opts.Logger)),
			application.NewService(translations),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(opts.Assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: func() {
			// Wails does not cancel bound calls on quit, so a sign-in could still be saving.
			chatgpt.Close()
			if err := db.Close(); err != nil {
				opts.Logger.Error("close the app database", "error", err)
			}
		},
	}, nil
}
