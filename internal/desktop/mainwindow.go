package desktop

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/fascari/personal-translator/internal/settings"
)

const (
	defaultWidth  = 700
	defaultHeight = 620
	minWidth      = 560
	minHeight     = 480
)

type (
	nativeWindow interface {
		Bounds() application.Rect
		IsFullscreen() bool
		SetSize(width int, height int) application.Window
		SetPosition(x int, y int)
		Focus()
	}

	mainWindow struct {
		preferences settings.Store
		logger      *slog.Logger

		resizing sync.Mutex

		mu      sync.Mutex
		native  nativeWindow
		sidebar int
	}
)

func newMainWindow(preferences settings.Store, logger *slog.Logger) *mainWindow {
	return &mainWindow{
		preferences: preferences,
		logger:      logger,
	}
}

func (w *mainWindow) open(ctx context.Context, app *application.App) {
	areas := waitForWorkAreas(ctx, app.Screen.GetAll)
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     appName,
		Width:     defaultWidth,
		Height:    defaultHeight,
		MinWidth:  minWidth,
		MinHeight: minHeight,
		URL:       "/",
		Mac:       nativeLook(),
	})
	w.restore(ctx, window, areas)

	// A hook and not a listener, because Wails destroys the window in a listener of this event.
	window.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		w.save(ctx)
	})
	// Quits here, because an open Settings window would keep the app running without its main window.
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		app.Quit()
	})
}

func (w *mainWindow) restore(ctx context.Context, native nativeWindow, areas []application.Rect) {
	w.mu.Lock()
	w.native = native
	w.mu.Unlock()

	saved, err := w.preferences.WindowFrame(ctx)
	if errors.Is(err, settings.ErrNotSaved) {
		return
	}
	if err != nil {
		w.logger.Error("read the window frame", "error", err)
		return
	}
	frame := fitFrame(application.Rect(saved), areas)
	// The size goes first, because Wails resizes from the bottom edge and would move the top.
	native.SetSize(frame.Width, frame.Height)
	native.SetPosition(frame.X, frame.Y)
}

func (w *mainWindow) save(ctx context.Context) {
	w.mu.Lock()
	native, sidebar := w.native, w.sidebar
	w.mu.Unlock()
	if native == nil || native.IsFullscreen() {
		return
	}
	frame := native.Bounds()
	if frame.IsEmpty() {
		return
	}
	frame.Width = max(frame.Width-sidebar, minWidth)
	if err := w.preferences.SaveWindowFrame(ctx, settings.WindowFrame(frame)); err != nil {
		w.logger.Error("save the window frame", "error", err)
	}
}

func (w *mainWindow) focus() {
	w.mu.Lock()
	native := w.native
	w.mu.Unlock()
	if native != nil {
		native.Focus()
	}
}

// resizeForSidebar calls the window without mu, because those calls wait for the main thread,
// which may itself be waiting for mu to save the frame.
func (w *mainWindow) resizeForSidebar(width int) {
	w.resizing.Lock()
	defer w.resizing.Unlock()

	w.mu.Lock()
	native := w.native
	w.mu.Unlock()
	if native == nil || native.IsFullscreen() {
		return
	}

	w.mu.Lock()
	added := width - w.sidebar
	w.sidebar = width
	w.mu.Unlock()
	if added == 0 {
		return
	}
	bounds := native.Bounds()
	native.SetSize(max(bounds.Width+added, minWidth), bounds.Height)
}
