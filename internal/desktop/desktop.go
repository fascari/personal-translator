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
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/profile"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
)

const (
	appName      = "Personal Translator"
	databaseFile = "app.db"

	stateChangedEvent = "state:changed"
)

type (
	Options struct {
		Assets  fs.FS
		Logger  *slog.Logger
		DataDir string
		Secrets Secrets

		UserName   string
		OllamaHost string
	}
)

func New(ctx context.Context, opts Options) (*application.App, error) {
	openSettings := newSettingsOpener()
	appOptions, window, err := newAppOptions(ctx, opts, openSettings)
	if err != nil {
		return nil, err
	}

	app := application.New(appOptions)
	app.Menu.SetApplicationMenu(newMenu(openSettings))
	// Waits for the start, because Wails lists the screens only then.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		window.open(ctx, app)
	})
	return app, nil
}

func newAppOptions(ctx context.Context, opts Options, openSettings func()) (application.Options, *mainWindow, error) {
	db, err := database.Open(ctx, filepath.Join(opts.DataDir, databaseFile))
	if err != nil {
		return application.Options{}, nil, fmt.Errorf("opening the app database: %w", err)
	}

	connections := connection.NewStore(db, time.Now)
	preferences := settings.New(db)
	profiles := profile.NewStore(db, time.Now)
	entries := history.NewStore(db, time.Now, preferences)
	deleteExpiredHistory(ctx, opts.Logger, entries, preferences)
	accounts := openai.NewAccounts(
		chatGPTRecords{store: connections},
		chatGPTSecrets{Secrets: opts.Secrets},
	)
	session := openai.NewSession(openai.SessionOptions{Accounts: accounts})
	chatgpt := composeSignIn(session, preferences)

	isDevelopment := newDevelopmentCheck()
	access := ollamaAccess{
		preferences:    preferences,
		connections:    connections,
		defaultAddress: opts.OllamaHost,
	}
	responses := openai.NewResponses(openai.ResponsesOptions{Session: session})
	window := newMainWindow(preferences, opts.Logger)

	return application.Options{
		Name:        appName,
		Description: "Translate and improve text in your own voice",
		Logger:      newWailsLogger(opts.Logger),
		Services: append([]application.Service{
			application.NewService(NewConnectionsService(ConnectionsOptions{
				SignIn:        chatgpt,
				Session:       session,
				Accounts:      accounts,
				Ollama:        access,
				Choice:        preferences,
				Logger:        opts.Logger,
				IsDevelopment: isDevelopment,
				Changed:       emitStateChanged,
			})),
			application.NewService(NewTranslationsService(TranslationsOptions{
				Translator:    newTranslator(opts.Logger, responses, access),
				Profiles:      profiles,
				History:       entries,
				Emit:          emitTranslationDelta,
				Logger:        opts.Logger,
				IsDevelopment: isDevelopment,
			})),
			application.NewService(composeModels(opts.Logger, responses, access)),
		}, append(newLocalServices(opts, access, openSettings),
			application.NewService(composeProfiles(opts.Logger, profiles, preferences)),
			application.NewService(composeHistory(opts.Logger, entries)),
			application.NewService(composeFallbacks(opts.Logger, preferences)),
			application.NewService(NewWindowService(window)),
		)...),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(opts.Assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		ShouldQuit: func() bool {
			window.save(ctx)
			return true
		},
		OnShutdown: func() {
			// Wails does not cancel bound calls on quit, so a sign-in or a refresh could still be saving.
			chatgpt.Close()
			session.Close()
			if err := db.Close(); err != nil {
				opts.Logger.Error("close the app database", "error", err)
			}
		},
	}, window, nil
}

func composeSignIn(session *openai.Session, preferences settings.Store) *openai.Auth {
	return openai.New(openai.Options{
		Session: session,
		HostIDs: preferences,
		OpenBrowser: func(url string) error {
			return application.Get().Browser.OpenURL(url)
		},
		AgentName: appName,
	})
}

func newTranslator(logger *slog.Logger, responses *openai.Responses, access ollamaAccess) translate.Translator {
	return translate.New(chainGenerator{
		preferences: access.preferences,
		connections: access.connections,
		generators: map[connection.Provider]translate.Generator{
			connection.ProviderChatGPT: chatGPTGenerator{responses: responses},
			connection.ProviderOllama:  ollamaGenerator{access: access},
		},
		logger: logger,
	})
}

func composeModels(logger *slog.Logger, responses *openai.Responses, access ollamaAccess) *ModelsService {
	return NewModelsService(ModelsOptions{
		Connections: access.connections,
		Sources: map[connection.Provider]modelSource{
			connection.ProviderChatGPT: chatGPTModels{responses: responses},
			connection.ProviderOllama:  access,
		},
		Logger:        logger,
		IsDevelopment: newDevelopmentCheck(),
	})
}

func composeProfiles(logger *slog.Logger, profiles profile.Store, preferences settings.Store) *ProfilesService {
	return NewProfilesService(ProfilesOptions{
		Profiles:      profiles,
		Preferences:   preferences,
		Files:         nativeProfileFiles{},
		Logger:        logger,
		IsDevelopment: newDevelopmentCheck(),
		Changed:       emitStateChanged,
	})
}

func composeHistory(logger *slog.Logger, entries history.Store) *HistoryService {
	return NewHistoryService(HistoryOptions{
		Entries: entries,
		Logger:  logger,
		Changed: emitStateChanged,
	})
}

func composeFallbacks(logger *slog.Logger, preferences settings.Store) *FallbacksService {
	return NewFallbacksService(FallbacksOptions{
		Preferences: preferences,
		Logger:      logger,
		Changed:     emitStateChanged,
	})
}

func newLocalServices(opts Options, access ollamaAccess, openSettings func()) []application.Service {
	return []application.Service{
		application.NewService(NewOllamaService(OllamaOptions{
			Access:        access,
			Logger:        opts.Logger,
			IsDevelopment: newDevelopmentCheck(),
			Changed:       emitStateChanged,
		})),
		application.NewService(NewSettingsService(SettingsOptions{
			Preferences: access.preferences,
			Ollama:      access,
			DefaultName: opts.UserName,
			OpenWindow:  openSettings,
			Logger:      opts.Logger,
			Changed:     emitStateChanged,
		})),
	}
}

func newDevelopmentCheck() func() bool {
	return sync.OnceValue(func() bool {
		return application.Get().Env.Info().Debug
	})
}

func emitStateChanged() {
	application.Get().Event.Emit(stateChangedEvent)
}

func emitTranslationDelta(delta TranslationDeltaDTO) {
	application.Get().Event.Emit(translationDeltaEvent, delta)
}
