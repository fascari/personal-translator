package desktop

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	settingsWindow = "settings"
)

func openMainWindow(app *application.App) {
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  appName,
		Width:  560,
		Height: 620,
		URL:    "/",
	})
	// Quits here, because an open Settings window would keep the app running without its main window.
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		app.Quit()
	})
}

func newSettingsOpener() func() {
	var mu sync.Mutex
	return func() {
		mu.Lock()
		defer mu.Unlock()

		app := application.Get()
		if window, ok := app.Window.GetByName(settingsWindow); ok {
			window.Focus()
			return
		}
		app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:          settingsWindow,
			Title:         "Settings",
			Width:         560,
			Height:        360,
			DisableResize: true,
			URL:           "/#settings",
		})
	}
}
