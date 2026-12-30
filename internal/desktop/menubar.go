package desktop

import (
	_ "embed"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	//go:embed menubar.png
	menuBarIcon []byte
)

func addMenuBarIcon(app *application.App, version string, actions menuActions) {
	app.SystemTray.New().
		SetTemplateIcon(menuBarIcon).
		SetMenu(newMenuBarMenu(version, actions)).
		OnClick(func() {
			// Wails calls this on the main thread, where a change to the window in progress would deadlock,
			// because it holds a lock that opening takes while it waits for that thread.
			go actions.togglePanel()
		})
}

func newMenuBarMenu(version string, actions menuActions) *application.Menu {
	menu := application.NewMenu()
	menu.Add(strings.TrimSpace(appName + " " + version)).SetEnabled(false)
	menu.AddSeparator()
	menu.Add("Open").OnClick(func(*application.Context) {
		actions.openMain()
	})
	menu.Add(settingsLabel).OnClick(func(*application.Context) {
		actions.openSettings()
	})
	if actions.checkForUpdates != nil {
		menu.Add(checkForUpdatesLabel).OnClick(func(*application.Context) {
			actions.checkForUpdates()
		})
	}
	menu.AddSeparator()
	menu.AddRole(application.Quit)
	return menu
}
