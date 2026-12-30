package desktop

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	settingsWindow = "settings"
)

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
		window := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:      settingsWindow,
			Title:     "Settings",
			Width:     760,
			Height:    620,
			MinWidth:  640,
			MinHeight: 420,
			URL:       "/#settings",
			Mac:       nativeLook(),
		})
		// Otherwise it opens behind other apps, because the menu of the menu bar icon does not activate this one.
		window.Focus()
	}
}

func nativeLook() application.MacWindow {
	return application.MacWindow{
		// Shows only in a build with the tag private_mac_apis, because WebKit has no public way to be transparent.
		Backdrop: application.MacBackdropTranslucent,
		// Otherwise Esc leaves full screen and never reaches the translation it should cancel.
		DisableEscapeExitsFullscreen: true,
	}
}
