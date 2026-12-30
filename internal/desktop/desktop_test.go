package desktop

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/keychain/keychaintest"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/settings"
)

func composeWithOllama(t *testing.T, address string) (*application.App, application.Options, *mainWindow) {
	t.Helper()
	opts := Options{
		Assets:     fstest.MapFS{},
		Logger:     slog.New(slog.DiscardHandler),
		DataDir:    t.TempDir(),
		Secrets:    keychaintest.NewMemory(),
		OllamaHost: address,
	}
	app, err := New(t.Context(), opts)
	require.NoError(t, err)
	opts.DataDir = t.TempDir()
	config, native, err := newAppOptions(t.Context(), opts, func() {})
	require.NoError(t, err)
	t.Cleanup(config.OnShutdown)
	return app, config, native.window
}

func TestNew_ShouldInstallEditMenuForClipboardAndUndo(t *testing.T) {
	app, err := New(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		DataDir: t.TempDir(),
		Secrets: keychaintest.NewMemory(),
	})
	require.NoError(t, err)

	menu := app.Menu.GetApplicationMenu()
	require.NotNil(t, menu)

	tests := []struct {
		name  string
		label string
	}{
		{
			name:  "should offer Undo",
			label: "Undo",
		},
		{
			name:  "should offer Cut",
			label: "Cut",
		},
		{
			name:  "should offer Copy",
			label: "Copy",
		},
		{
			name:  "should offer Paste",
			label: "Paste",
		},
		{
			name:  "should offer Select All",
			label: "Select All",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NotNil(t, menu.FindByLabel(tt.label))
		})
	}
}

func TestNewMenu_ShouldOpenSettingsWithItsShortcut(t *testing.T) {
	_, err := New(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.DiscardHandler),
		DataDir: t.TempDir(),
		Secrets: keychaintest.NewMemory(),
	})
	require.NoError(t, err)

	item := newMenu(menuActions{openSettings: func() {}}).FindByLabel("Settings…")

	require.NotNil(t, item)
	require.Equal(t, "Cmd+,", item.GetAccelerator())
}

func TestNew_ShouldOfferUpdatesOnlyInARelease(t *testing.T) {
	compose := func(version string) *application.App {
		app, err := New(t.Context(), Options{
			Assets:  fstest.MapFS{},
			Logger:  slog.New(slog.DiscardHandler),
			DataDir: t.TempDir(),
			Secrets: keychaintest.NewMemory(),
			Version: version,
		})
		require.NoError(t, err)
		return app
	}
	app := compose("")
	require.Nil(t, app.Menu.GetApplicationMenu().FindByLabel("Check for Updates…"))
	require.Equal(t, updater.StateUnconfigured, app.Updater.State())
	original := app.Updater
	t.Cleanup(func() {
		app.Updater = original
	})
	app.Updater = updater.New(updaterHost{})

	compose(runningVersion)

	require.NotNil(t, app.Menu.GetApplicationMenu().FindByLabel("Check for Updates…"))
	require.Equal(t, runningVersion, app.Updater.CurrentVersion())
}

func TestNew_ShouldNotOpenTheDatabaseInTheProcessThatSwapsTheApp(t *testing.T) {
	const dirVariable = "HELPER_TEST_DATA_DIR"
	if dir := os.Getenv(dirVariable); dir != "" {
		_, err := New(t.Context(), Options{
			Assets:  fstest.MapFS{},
			Logger:  slog.New(slog.DiscardHandler),
			DataDir: dir,
			Secrets: keychaintest.NewMemory(),
		})
		require.NoError(t, err)
		return
	}
	dir := t.TempDir()
	helper := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	helper.Env = append(os.Environ(), dirVariable+"="+dir, "WAILS_UPDATER_HELPER=1")

	err := helper.Run()

	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 2, exit.ExitCode())
	require.NoFileExists(t, filepath.Join(dir, databaseFile))
}

func TestNewAppOptions_ShouldRunTheUpdatesUntilShutdown(t *testing.T) {
	app, config, _ := composeWithOllama(t, "")
	updates, ok := config.Services[9].Instance().(*UpdatesService)
	require.True(t, ok)
	changed := make(chan struct{}, 1)
	t.Cleanup(app.Event.On("update:changed", func(*application.CustomEvent) {
		changed <- struct{}{}
	}))

	updates.Dismiss()
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		require.Fail(t, "the window was not told")
	}
	require.NoError(t, updates.lifetime.Err())
	config.OnShutdown()

	require.ErrorIs(t, updates.lifetime.Err(), context.Canceled)
}

func TestNewAppOptions_ShouldStartWithNoProviderChosen(t *testing.T) {
	config, _, err := newAppOptions(t.Context(), Options{
		Assets:   fstest.MapFS{},
		Logger:   slog.New(slog.DiscardHandler),
		DataDir:  t.TempDir(),
		Secrets:  keychaintest.NewMemory(),
		UserName: "Ana Souza",
	}, func() {})
	require.NoError(t, err)
	t.Cleanup(config.OnShutdown)
	connections, ok := config.Services[0].Instance().(*ConnectionsService)
	require.True(t, ok)
	saved, ok := config.Services[4].Instance().(*SettingsService)
	require.True(t, ok)

	listed, err := connections.List(t.Context())
	require.NoError(t, err)
	loaded, err := saved.Load(t.Context())
	require.NoError(t, err)

	require.Empty(t, listed)
	require.Equal(t, macLoginItem{}, saved.loginItem)
	require.Equal(t, SettingsDTO{
		DisplayName:   "Ana Souza",
		OllamaAddress: "http://127.0.0.1:11434",
		OllamaIsLocal: true,

		History:          "not_asked",
		HistoryRetention: "forever",

		ChecksForUpdates: true,
	}, loaded)
}

func TestNewAppOptions_ShouldApplyTheHistoryRetentionWhenItStarts(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(t.Context(), filepath.Join(dir, databaseFile))
	require.NoError(t, err)
	preferences := settings.New(db)
	require.NoError(t, preferences.SaveHistoryRetention(t.Context(), "7_days"))
	for _, age := range []int{8, 6} {
		entries := history.NewStore(db, func() time.Time {
			return time.Now().AddDate(0, 0, -age)
		}, historySwitch(true))
		_, err := entries.SaveIfEnabled(t.Context(), history.Entry{Source: fmt.Sprintf("%d days", age)})
		require.NoError(t, err)
	}
	require.NoError(t, db.Close())

	config, _, err := newAppOptions(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.DiscardHandler),
		DataDir: dir,
		Secrets: keychaintest.NewMemory(),
	}, func() {})
	require.NoError(t, err)
	t.Cleanup(config.OnShutdown)
	svc, ok := config.Services[6].Instance().(*HistoryService)
	require.True(t, ok)
	page, err := svc.List(t.Context(), HistoryQueryDTO{})

	require.NoError(t, err)
	require.Len(t, page.Entries, 1)
	require.Equal(t, HistoryPageDTO{
		Entries: []HistoryEntryDTO{
			{
				ID:        2,
				CreatedAt: page.Entries[0].CreatedAt,
				Source:    "6 days",
			},
		},
	}, page)
}

func TestNewAppOptions_ShouldSendTranslationPiecesToTheWindow(t *testing.T) {
	opts := Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		DataDir: t.TempDir(),
		Secrets: keychaintest.NewMemory(),
	}
	app, err := New(t.Context(), opts)
	require.NoError(t, err)
	opts.DataDir = t.TempDir()
	config, _, err := newAppOptions(t.Context(), opts, func() {})
	require.NoError(t, err)
	t.Cleanup(config.OnShutdown)
	svc, ok := config.Services[1].Instance().(*TranslationsService)
	require.True(t, ok)
	received := make(chan any, 1)
	t.Cleanup(app.Event.On("translation:delta", func(event *application.CustomEvent) {
		received <- event.Data
	}))
	delta := TranslationDeltaDTO{
		RequestID: requestID001,
		Provider:  "ChatGPT",
		Model:     "Model A",
		Text:      "RESULT",
	}

	svc.emit(delta)

	select {
	case got := <-received:
		require.Equal(t, delta, got)
	case <-time.After(5 * time.Second):
		require.Fail(t, "the window received nothing")
	}
	require.True(t, svc.isDevelopment())
}

func TestNewAppOptions_ShouldTranslateWithOllamaOnceItIsConnected(t *testing.T) {
	server := httptest.NewServer(fakeOllamaServer{})
	t.Cleanup(server.Close)
	app, config, _ := composeWithOllama(t, server.URL)
	translations, ok := config.Services[1].Instance().(*TranslationsService)
	require.True(t, ok)
	local, ok := config.Services[3].Instance().(*OllamaService)
	require.True(t, ok)
	changed := make(chan struct{}, 3)
	t.Cleanup(app.Event.On("state:changed", func(*application.CustomEvent) {
		changed <- struct{}{}
	}))

	models, ok := config.Services[2].Instance().(*ModelsService)
	require.True(t, ok)

	require.NoError(t, local.Connect(t.Context()))
	require.NoError(t, models.Choose(t.Context(), "ollama", "Model B"))
	listed, err := models.List(t.Context(), "ollama")
	require.NoError(t, err)
	require.Equal(t, ModelsDTO{
		Models: []ModelDTO{
			{
				ID:   "Model A",
				Name: "Model A",
			},
			{
				ID:   "Model B",
				Name: "Model B",
			},
		},
		Selected: "Model B",
	}, listed)
	profiles, ok := config.Services[5].Instance().(*ProfilesService)
	require.True(t, ok)
	voice, err := profiles.Create(t.Context())
	require.NoError(t, err)
	request := translationRequest()
	request.ProfileID = voice.ID
	saved, ok := config.Services[4].Instance().(*SettingsService)
	require.True(t, ok)
	_, err = saved.SaveHistory(t.Context(), true)
	require.NoError(t, err)
	got := translations.Translate(t.Context(), request)
	entries, ok := config.Services[6].Instance().(*HistoryService)
	require.True(t, ok)
	page, err := entries.List(t.Context(), HistoryQueryDTO{})
	require.NoError(t, err)
	require.Len(t, page.Entries, 1)
	require.Equal(t, resultText, page.Entries[0].Result)

	require.Equal(t, TranslationDTO{
		Text:     resultText,
		Provider: "Ollama",
		Model:    "Model B",

		HistoryID: page.Entries[0].ID,
	}, got)
	for _, change := range []string{"the connection", "the profile", "the history choice"} {
		select {
		case <-changed:
		case <-time.After(5 * time.Second):
			require.Fail(t, "the windows were not told", change)
		}
	}
}

func TestNewAppOptions_ShouldAnswerWithTheFallbackChosenInSettings(t *testing.T) {
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/chat" && asked.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fakeOllamaServer{}.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	_, config, _ := composeWithOllama(t, server.URL)
	translations, ok := config.Services[1].Instance().(*TranslationsService)
	require.True(t, ok)
	local, ok := config.Services[3].Instance().(*OllamaService)
	require.True(t, ok)
	fallbacks, ok := config.Services[7].Instance().(*FallbacksService)
	require.True(t, ok)

	require.NoError(t, local.Connect(t.Context()))
	require.NoError(t, fallbacks.Save(t.Context(), []FallbackDTO{{
		Provider: "ollama",
		Model:    "Model B",
	}}))
	got := translations.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Text:     resultText,
		Provider: "Ollama",
		Model:    "Model B",

		OtherFailures: []FailedAttemptDTO{
			{
				Provider: "Ollama",
				Model:    "Model A",
				Message:  "The provider can't be reached right now. Try again in a moment.",
			},
		},
	}, got)
}

func TestNewAppOptions_ShouldSaveTheWindowBeforeItQuits(t *testing.T) {
	_, config, window := composeWithOllama(t, "")
	sidebar, ok := config.Services[8].Instance().(*WindowService)
	require.True(t, ok)
	window.native = &fakeWindow{bounds: application.Rect{
		X:      200,
		Y:      100,
		Width:  800,
		Height: 640,
	}}

	sidebar.ResizeForSidebar(280)
	canQuit := config.ShouldQuit()
	got, err := window.preferences.WindowFrame(t.Context())

	require.True(t, canQuit)
	require.NoError(t, err)
	require.Equal(t, settings.WindowFrame{
		X:      200,
		Y:      100,
		Width:  800,
		Height: 640,
	}, got)
}

func TestNewAppOptions_ShouldKeepRunningWithoutAWindow(t *testing.T) {
	_, config, _ := composeWithOllama(t, "")

	require.False(t, config.Mac.ApplicationShouldTerminateAfterLastWindowClosed)
}

func TestNewAppOptions_ShouldNeverGiveWailsADebugLog(t *testing.T) {
	var logs bytes.Buffer
	config, _, err := newAppOptions(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		DataDir: t.TempDir(),
		Secrets: keychaintest.NewMemory(),
	}, func() {})
	require.NoError(t, err)
	t.Cleanup(config.OnShutdown)

	config.Logger.Debug("one", "args", sourceText)
	config.Logger.With("id", 1).WithGroup("call").Debug("two", "args", sourceText)
	config.Logger.With("id", 1).Info("three")

	require.NotContains(t, logs.String(), sourceText)
	require.Contains(t, logs.String(), "msg=three id=1")
}

func TestNewAppOptions_ShouldCloseSignInAndDatabaseOnShutdown(t *testing.T) {
	var logs bytes.Buffer
	dir := t.TempDir()
	config, _, err := newAppOptions(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.NewTextHandler(&logs, nil)),
		DataDir: dir,
		Secrets: keychaintest.NewMemory(),
	}, func() {})
	require.NoError(t, err)
	svc, ok := config.Services[0].Instance().(*ConnectionsService)
	require.True(t, ok)
	require.FileExists(t, filepath.Join(dir, databaseFile+"-wal"))

	config.OnShutdown()
	_, signInErr := svc.ConnectChatGPT(t.Context())

	require.Error(t, signInErr)
	require.Contains(t, logs.String(), openai.ErrClosed.Error())
	logs.Reset()
	_, signOutErr := svc.SignOutChatGPT(t.Context(), "CONN001")
	require.Error(t, signOutErr)
	require.Contains(t, logs.String(), openai.ErrClosed.Error())
	require.NoFileExists(t, filepath.Join(dir, databaseFile+"-wal"))
}

func TestShell_Reopen_ShouldBringBackOnlyTheMainWindow(t *testing.T) {
	native := hiddenPanel()
	window := &fakeWindow{bounds: windowedFrame()}
	s := shell{
		window: mainWindowIn(settings.New(openDatabase(t)), window),
		panel:  quickPanelIn(laptopScreen(), native),
	}
	s.window.close(t.Context())
	event := &application.ApplicationEvent{}

	s.reopen(event)

	require.True(t, event.IsCancelled())
	require.False(t, window.isHidden)
	require.Equal(t, *hiddenPanel(), *native)
}
