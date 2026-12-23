package desktop

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/settings"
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
		Width:  900,
		Height: 600,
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
	)
	chatgpt := openai.New(openai.Options{
		Accounts: accounts,
		HostIDs:  settings.New(db),
		OpenBrowser: func(url string) error {
			return application.Get().Browser.OpenURL(url)
		},
		AgentName: appName,
	})

	return application.Options{
		Name:        appName,
		Description: "Translate and improve text in your own voice",
		Logger:      opts.Logger,
		Services: []application.Service{
			application.NewService(NewConnectionsService(chatgpt, accounts, opts.Logger)),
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
