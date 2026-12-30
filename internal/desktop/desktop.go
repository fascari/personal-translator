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
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/profile"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
	"github.com/fascari/personal-translator/internal/update"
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

		Version      string
		UpdateServer string
	}

	shell struct {
		window  *mainWindow
		panel   *quickPanel
		updates *UpdatesService
	}
)

func New(ctx context.Context, opts Options) (*application.App, error) {
	// Goes first, because the process that swaps an update must not open the database.
	updater.HandleHelperMode()

	openedAtLogin := watchLaunch()

	openSettings := newSettingsOpener()
	appOptions, native, err := newAppOptions(ctx, opts, openSettings)
	if err != nil {
		return nil, err
	}

	app := application.New(appOptions)
	if err := startUpdater(app.Updater, opts); err != nil {
		return nil, err
	}
	actions := menuActions{
		togglePanel:  native.panel.toggle,
		openMain:     native.window.show,
		openSettings: openSettings,
	}
	if opts.Version != "" {
		actions.checkForUpdates = native.updates.checkNow
	}
	app.Menu.SetApplicationMenu(newMenu(actions))
	addMenuBarIcon(app, opts.Version, actions)
	app.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, native.reopen)
	// Waits for the start, because Wails lists the screens only then.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		native.panel.create(app)
		native.window.open(ctx, app, openedAtLogin())
	})
	return app, nil
}

func newAppOptions(ctx context.Context, opts Options, openSettings func()) (application.Options, shell, error) {
	db, err := database.Open(ctx, filepath.Join(opts.DataDir, databaseFile))
	if err != nil {
		return application.Options{}, shell{}, fmt.Errorf("opening the app database: %w", err)
	}

	connections := connection.NewStore(db, time.Now)
	preferences := settings.New(db)
	profiles := profile.NewStore(db, time.Now)
	entries := history.NewStore(db, time.Now, preferences)
	cleanup := composeHistoryCleanup(ctx, opts.Logger, entries, preferences)
	accounts := openai.NewAccounts(chatGPTRecords{store: connections}, chatGPTSecrets{Secrets: opts.Secrets})
	session := openai.NewSession(openai.SessionOptions{Accounts: accounts})
	chatgpt := composeSignIn(session, preferences)

	access := ollamaAccess{
		preferences:    preferences,
		connections:    connections,
		defaultAddress: opts.OllamaHost,
	}
	responses := openai.NewResponses(openai.ResponsesOptions{Session: session})
	native := composeShell(ctx, opts, preferences)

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
				IsDevelopment: newDevelopmentCheck(),
				Changed:       emitStateChanged,
			})),
			application.NewService(NewTranslationsService(TranslationsOptions{
				Translator:    newTranslator(opts.Logger, responses, access),
				Profiles:      profiles,
				History:       entries,
				Emit:          emitTranslationDelta,
				Logger:        opts.Logger,
				IsDevelopment: newDevelopmentCheck(),
			})),
			application.NewService(composeModels(opts.Logger, responses, access)),
		}, append(newLocalServices(opts, access, openSettings),
			application.NewService(composeProfiles(opts.Logger, profiles, preferences)),
			application.NewService(composeHistory(opts.Logger, entries)),
			application.NewService(composeFallbacks(opts.Logger, preferences)),
			application.NewService(NewWindowService(native.window)),
			application.NewService(native.updates),
			application.NewService(composeQuickPanel(native)),
		)...),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(opts.Assets),
		},
		ShouldQuit: func() bool {
			native.window.save(ctx)
			return true
		},
		OnShutdown: func() {
			// Wails does not cancel bound calls on quit, so a sign-in or a refresh could still be saving.
			chatgpt.Close()
			session.Close()
			native.updates.close()
			cleanup.close()
			if err := db.Close(); err != nil {
				opts.Logger.Error("close the app database", "error", err)
			}
		},
	}, native, nil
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

func composeHistoryCleanup(ctx context.Context, logger *slog.Logger, entries history.Store, preferences settings.Store) *historyCleanup {
	return startHistoryCleanup(ctx, historyCleanupOptions{
		Entries:     entries,
		Preferences: preferences,
		Now:         time.Now,
		Logger:      logger,
	})
}

func composeFallbacks(logger *slog.Logger, preferences settings.Store) *FallbacksService {
	return NewFallbacksService(FallbacksOptions{
		Preferences: preferences,
		Logger:      logger,
		Changed:     emitStateChanged,
	})
}

func composeShell(ctx context.Context, opts Options, preferences settings.Store) shell {
	window := newMainWindow(preferences, opts.Logger)
	updates := NewUpdatesService(ctx, UpdatesOptions{
		Version: opts.Version,
		Installer: func() updateInstaller {
			return application.Get().Updater
		},
		Preferences: preferences,
		ShowWindow:  window.show,
		Now:         time.Now,
		Logger:      opts.Logger,
		Changed: func() {
			application.Get().Event.Emit(updateChangedEvent)
		},
	})
	return shell{
		window: window,
		panel: newQuickPanel(quickPanelOptions{
			ClickedArea: clickedWorkArea,
			OnMain:      application.InvokeSync,
		}),
		updates: updates,
	}
}

// reopen cancels the event, because Wails would answer it by showing every hidden window, the panel too.
func (s shell) reopen(event *application.ApplicationEvent) {
	event.Cancel()
	s.window.reopen()
}

func composeQuickPanel(native shell) *QuickPanelService {
	return NewQuickPanelService(QuickPanelOptions{
		Panel:    native.panel,
		OpenMain: native.window.show,
		Emit: func(content PanelContentDTO) {
			application.Get().Event.Emit(panelContentEvent, content)
		},
	})
}

func startUpdater(target *updater.Updater, opts Options) error {
	if opts.Version == "" {
		return nil
	}
	source, err := update.New(opts.UpdateServer)
	if err != nil {
		return fmt.Errorf("creating the update source: %w", err)
	}
	err = target.Init(updater.Config{
		CurrentVersion: opts.Version,
		Providers:      []updater.Provider{source},
		Window:         updater.WindowNone,
	})
	if err != nil {
		return fmt.Errorf("starting the updater for version %s: %w", opts.Version, err)
	}
	return nil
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
			LoginItem:   macLoginItem{},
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
