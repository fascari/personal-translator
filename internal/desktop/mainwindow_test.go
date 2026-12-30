package desktop

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fascari/personal-translator/internal/settings"
)

type (
	fakeWindow struct {
		application.Window

		bounds       application.Rect
		isFullscreen bool
		isMinimised  bool
		isHidden     bool

		isLeavingFullscreen bool

		shown   int
		focused int
	}
)

func (f *fakeWindow) Bounds() application.Rect {
	return f.bounds
}

func (f *fakeWindow) IsFullscreen() bool {
	return f.isFullscreen
}

func (f *fakeWindow) SetSize(width int, height int) application.Window {
	if f.isFullscreen {
		return f
	}
	f.bounds.Y += f.bounds.Height - height
	f.bounds.Width = width
	f.bounds.Height = height
	return f
}

func (f *fakeWindow) SetPosition(x int, y int) {
	f.bounds.X = x
	f.bounds.Y = y
}

func (f *fakeWindow) Focus() {
	f.focused++
}

func (f *fakeWindow) Show() application.Window {
	f.isHidden = false
	f.shown++
	return f
}

func (f *fakeWindow) Hide() application.Window {
	f.isHidden = true
	return f
}

func (f *fakeWindow) UnFullscreen() {
	f.isLeavingFullscreen = true
}

func (f *fakeWindow) IsMinimised() bool {
	return f.isMinimised
}

func (f *fakeWindow) UnMinimise() {
	f.isMinimised = false
}

func (f *fakeWindow) finishLeavingFullscreen(bounds application.Rect) {
	f.isFullscreen = false
	f.isLeavingFullscreen = false
	f.bounds = bounds
}

func windowedFrame() application.Rect {
	return application.Rect{
		X:      200,
		Y:      100,
		Width:  800,
		Height: 640,
	}
}

func mainWindowIn(preferences settings.Store, native *fakeWindow) *mainWindow {
	w := newMainWindow(preferences, slog.New(slog.DiscardHandler))
	w.native = native
	return w
}

func TestMainWindow_ShouldReopenWhereItWasClosed(t *testing.T) {
	want := application.Rect{
		X:      200,
		Y:      100,
		Width:  800,
		Height: 640,
	}
	preferences := settings.New(openDatabase(t))
	closed := &fakeWindow{bounds: want}
	w := mainWindowIn(preferences, closed)
	w.resizeForSidebar(280)
	wide := closed.bounds.Width
	w.save(t.Context())
	reopened := &fakeWindow{bounds: application.Rect{
		X:      370,
		Y:      140,
		Width:  700,
		Height: 651,
	}}

	mainWindowIn(preferences, nil).restore(t.Context(), reopened, []application.Rect{laptopScreen()})

	require.Equal(t, 1080, wide)
	require.Equal(t, want, reopened.bounds)
}

func TestMainWindow_Save_ShouldKeepTheLastFrameWhenThisOneSaysNothing(t *testing.T) {
	want := settings.WindowFrame{
		X:      200,
		Y:      100,
		Width:  800,
		Height: 640,
	}

	tests := []struct {
		name   string
		native fakeWindow
	}{
		{
			name: "should skip a window in full screen",
			native: fakeWindow{
				bounds:       laptopScreen(),
				isFullscreen: true,
			},
		},
		{
			name: "should skip a window that is already gone",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			preferences := settings.New(openDatabase(t))
			require.NoError(t, preferences.SaveWindowFrame(t.Context(), want))

			mainWindowIn(preferences, &tt.native).save(t.Context())
			got, err := preferences.WindowFrame(t.Context())

			require.NoError(t, err)
			require.Equal(t, want, got)
		})
	}
}

func TestMainWindow_ShouldStayHiddenAtLoginUntilAskedFor(t *testing.T) {
	native := &fakeWindow{isHidden: true}
	w := newMainWindow(settings.New(openDatabase(t)), slog.New(slog.DiscardHandler))

	opts := w.options(true)
	w.native = native
	w.reopen()

	require.True(t, opts.Hidden)
	require.False(t, native.isHidden)
	require.Equal(t, 1, native.focused)
}

func TestMainWindow_Options_ShouldShowTheWindow(t *testing.T) {
	tests := []struct {
		name      string
		isAtLogin bool
		askEarly  func(*mainWindow)
	}{
		{
			name:     "should show it when the user opens the app",
			askEarly: func(*mainWindow) {},
		},
		{
			name:      "should show it at login when Open was chosen before it existed",
			isAtLogin: true,
			askEarly:  (*mainWindow).show,
		},
		{
			name:      "should show it at login when the Dock was clicked before it existed",
			isAtLogin: true,
			askEarly:  (*mainWindow).reopen,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newMainWindow(settings.New(openDatabase(t)), slog.New(slog.DiscardHandler))
			tt.askEarly(w)

			opts := w.options(tt.isAtLogin)

			require.False(t, opts.Hidden)
			require.False(t, w.isHidden)
		})
	}
}

func TestMainWindow_ResizeForSidebar_ShouldTakeBackOnlyWhatItAdded(t *testing.T) {
	native := &fakeWindow{
		bounds: application.Rect{
			Width:  700,
			Height: 620,
		},
		isFullscreen: true,
	}
	w := mainWindowIn(settings.New(openDatabase(t)), native)

	w.resizeForSidebar(280)
	native.isFullscreen = false
	w.resizeForSidebar(0)
	untouched := native.bounds.Width
	w.resizeForSidebar(280)
	w.resizeForSidebar(280)
	wide := native.bounds.Width
	native.bounds.Width = 600
	w.resizeForSidebar(0)

	require.Equal(t, 700, untouched)
	require.Equal(t, 980, wide)
	require.Equal(t, 560, native.bounds.Width)
}

func TestMainWindow_Restore_ShouldLeaveTheWindowAloneWithoutAFrame(t *testing.T) {
	tests := []struct {
		name    string
		saved   string
		wantLog string
	}{
		{
			name: "should say nothing on the first launch",
		},
		{
			name:    "should log a frame it cannot read",
			saved:   `INSERT INTO settings (key, value) VALUES ('window_frame', '[')`,
			wantLog: "read the window frame",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openDatabase(t)
			_, err := db.ExecContext(t.Context(), tt.saved)
			require.NoError(t, err)
			var logs bytes.Buffer
			native := &fakeWindow{bounds: laptopScreen()}

			newMainWindow(settings.New(db), slog.New(slog.NewTextHandler(&logs, nil))).
				restore(t.Context(), native, []application.Rect{laptopScreen()})

			require.Equal(t, laptopScreen(), native.bounds)
			require.Contains(t, logs.String(), tt.wantLog)
			require.Equal(t, tt.wantLog == "", logs.Len() == 0)
		})
	}
}

func TestMainWindow_ResizeForSidebar_ShouldKeepTheWidthWhenCallsOverlap(t *testing.T) {
	native := &fakeWindow{bounds: application.Rect{
		Width:  700,
		Height: 620,
	}}
	w := mainWindowIn(settings.New(openDatabase(t)), native)

	var calls sync.WaitGroup
	for range 50 {
		calls.Go(func() {
			w.resizeForSidebar(280)
		})
		calls.Go(func() {
			w.resizeForSidebar(0)
		})
	}
	calls.Wait()
	w.resizeForSidebar(0)

	require.Equal(t, 700, native.bounds.Width)
}

func TestMainWindow_Close_ShouldHideTheWindowAndSaveItsFrame(t *testing.T) {
	preferences := settings.New(openDatabase(t))
	native := &fakeWindow{bounds: windowedFrame()}
	w := mainWindowIn(preferences, native)

	w.close(t.Context())
	got, err := preferences.WindowFrame(t.Context())

	require.NoError(t, err)
	require.Equal(t, settings.WindowFrame(windowedFrame()), got)
	require.Equal(t, fakeWindow{
		bounds:   windowedFrame(),
		isHidden: true,
	}, *native)
}

func TestMainWindow_Close_ShouldLeaveFullScreenBeforeItHides(t *testing.T) {
	preferences := settings.New(openDatabase(t))
	native := &fakeWindow{
		bounds:       laptopScreen(),
		isFullscreen: true,
	}
	w := mainWindowIn(preferences, native)

	w.close(t.Context())
	during := *native
	native.finishLeavingFullscreen(windowedFrame())
	w.finishClosing(t.Context())
	got, err := preferences.WindowFrame(t.Context())

	require.Equal(t, fakeWindow{
		bounds:              laptopScreen(),
		isFullscreen:        true,
		isLeavingFullscreen: true,
	}, during)
	require.NoError(t, err)
	require.Equal(t, settings.WindowFrame(windowedFrame()), got)
	require.Equal(t, fakeWindow{
		bounds:   windowedFrame(),
		isHidden: true,
	}, *native)
}

func TestMainWindow_FinishClosing_ShouldKeepAWindowThatIsWanted(t *testing.T) {
	tests := []struct {
		name string
		act  func(ctx context.Context, w *mainWindow)
		want fakeWindow
	}{
		{
			name: "should stay when only full screen was left",
			act:  func(context.Context, *mainWindow) {},
			want: fakeWindow{bounds: windowedFrame()},
		},
		{
			name: "should stay when it was opened again on the way out",
			act: func(ctx context.Context, w *mainWindow) {
				w.close(ctx)
				w.show()
			},
			want: fakeWindow{
				bounds:  windowedFrame(),
				shown:   1,
				focused: 1,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			native := &fakeWindow{isFullscreen: true}
			w := mainWindowIn(settings.New(openDatabase(t)), native)

			tt.act(t.Context(), w)
			native.finishLeavingFullscreen(windowedFrame())
			w.finishClosing(t.Context())

			require.Equal(t, tt.want, *native)
		})
	}
}

func TestMainWindow_ShouldComeBackInFront(t *testing.T) {
	tests := []struct {
		name   string
		native fakeWindow
		close  bool
	}{
		{
			name:   "should show a closed window",
			native: fakeWindow{bounds: windowedFrame()},
			close:  true,
		},
		{
			name: "should restore a minimized window",
			native: fakeWindow{
				bounds:      windowedFrame(),
				isMinimised: true,
			},
		},
	}
	opens := map[string]func(*mainWindow){
		"from the icon": (*mainWindow).show,
		"from the Dock": (*mainWindow).reopen,
	}
	for _, tt := range tests {
		for from, open := range opens {
			t.Run(tt.name+" "+from, func(t *testing.T) {
				native := tt.native
				w := mainWindowIn(settings.New(openDatabase(t)), &native)
				if tt.close {
					w.close(t.Context())
				}

				open(w)

				require.Equal(t, fakeWindow{
					bounds:  windowedFrame(),
					shown:   1,
					focused: 1,
				}, native)
			})
		}
	}
}

func TestMainWindow_Reopen_ShouldNotCoverSettingsWithAnOpenWindow(t *testing.T) {
	native := &fakeWindow{bounds: windowedFrame()}

	mainWindowIn(settings.New(openDatabase(t)), native).reopen()

	require.Equal(t, fakeWindow{bounds: windowedFrame()}, *native)
}

func TestMainWindow_ShouldIgnoreTheIconBeforeTheWindowExists(t *testing.T) {
	w := newMainWindow(settings.New(openDatabase(t)), slog.New(slog.DiscardHandler))

	require.NotPanics(t, w.show)
	require.NotPanics(t, w.reopen)
}
