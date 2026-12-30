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
		Show() application.Window
		Hide() application.Window
		UnFullscreen()
		IsMinimised() bool
		UnMinimise()
		Focus()
	}

	mainWindow struct {
		preferences settings.Store
		logger      *slog.Logger

		// Never taken on the main thread, because its holder waits for that thread.
		changing sync.Mutex

		mu       sync.Mutex
		native   nativeWindow
		sidebar  int
		isHidden bool
		// Kept because the user can ask for the window before it exists, and at login it would open hidden.
		wasAskedFor bool
	}
)

func newMainWindow(preferences settings.Store, logger *slog.Logger) *mainWindow {
	return &mainWindow{
		preferences: preferences,
		logger:      logger,
	}
}

func (w *mainWindow) open(ctx context.Context, app *application.App, isAtLogin bool) {
	areas := waitForWorkAreas(ctx, app.Screen.GetAll)

	// Held until the window exists, so a click on the Dock icon in between waits and then shows it.
	w.changing.Lock()
	defer w.changing.Unlock()
	window := app.Window.NewWithOptions(w.options(isAtLogin))
	w.restore(ctx, window, areas)

	// A hook and not a listener, because Wails destroys the window in a listener of this event.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		event.Cancel()
		w.close(ctx)
	})
	window.OnWindowEvent(events.Mac.WindowDidExitFullScreen, func(*application.WindowEvent) {
		w.finishClosing(ctx)
	})
}

func (w *mainWindow) options(isAtLogin bool) application.WebviewWindowOptions {
	w.mu.Lock()
	w.isHidden = isAtLogin && !w.wasAskedFor
	isHidden := w.isHidden
	w.mu.Unlock()
	return application.WebviewWindowOptions{
		Title:     appName,
		Width:     defaultWidth,
		Height:    defaultHeight,
		MinWidth:  minWidth,
		MinHeight: minHeight,
		URL:       "/",
		Hidden:    isHidden,
		Mac:       nativeLook(),
	}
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

// close leaves full screen first and hides in finishClosing, because hiding at once would leave an empty Space.
func (w *mainWindow) close(ctx context.Context) {
	w.changing.Lock()
	defer w.changing.Unlock()

	native := w.markHidden(true)
	if native == nil {
		return
	}
	if native.IsFullscreen() {
		native.UnFullscreen()
		return
	}
	w.save(ctx)
	native.Hide()
}

func (w *mainWindow) finishClosing(ctx context.Context) {
	w.changing.Lock()
	defer w.changing.Unlock()

	w.mu.Lock()
	native, isHidden := w.native, w.isHidden
	w.mu.Unlock()
	if native == nil || !isHidden {
		return
	}
	w.save(ctx)
	native.Hide()
}

func (w *mainWindow) show() {
	w.changing.Lock()
	defer w.changing.Unlock()

	native := w.markHidden(false)
	if native == nil {
		w.mu.Lock()
		w.wasAskedFor = true
		w.mu.Unlock()
		return
	}
	native.UnMinimise()
	// Focus alone is not enough, because Wails ignores the close button until Show clears its hidden flag.
	native.Show()
	native.Focus()
}

// reopen leaves an open window where it is, because it would cover the Settings window.
func (w *mainWindow) reopen() {
	w.mu.Lock()
	native, isHidden := w.native, w.isHidden
	w.mu.Unlock()
	if native == nil || isHidden || native.IsMinimised() {
		w.show()
	}
}

func (w *mainWindow) markHidden(isHidden bool) nativeWindow {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.isHidden = isHidden
	return w.native
}

// resizeForSidebar calls the window without mu, because those calls wait for the main thread,
// which may itself be waiting for mu to save the frame.
func (w *mainWindow) resizeForSidebar(width int) {
	w.changing.Lock()
	defer w.changing.Unlock()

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
