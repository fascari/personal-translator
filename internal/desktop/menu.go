package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

const (
	settingsLabel        = "Settings…"
	checkForUpdatesLabel = "Check for Updates…"
)

type (
	menuActions struct {
		togglePanel  func()
		openMain     func()
		openSettings func()
		// Nil in a build without a version, because nothing tells it which release is newer.
		checkForUpdates func()
	}
)

// newMenu includes the Edit role, because macOS routes Cmd+C, Cmd+V and Cmd+Z
// through the menu and the webview gets none of them otherwise.
func newMenu(actions menuActions) *application.Menu {
	menu := application.NewMenu()
	addAppMenu(menu, actions)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	return menu
}

// addAppMenu repeats the AppMenu role of Wails, because that role has no place for Settings or updates.
func addAppMenu(menu *application.Menu, actions menuActions) {
	app := menu.AddSubmenu(appName)
	app.AddRole(application.About)
	if actions.checkForUpdates != nil {
		app.Add(checkForUpdatesLabel).OnClick(func(*application.Context) {
			actions.checkForUpdates()
		})
	}
	app.AddSeparator()
	app.Add(settingsLabel).SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) {
		actions.openSettings()
	})
	app.AddSeparator()
	app.AddRole(application.ServicesMenu)
	app.AddSeparator()
	app.AddRole(application.Hide)
	app.AddRole(application.HideOthers)
	app.AddRole(application.UnHide)
	app.AddSeparator()
	app.AddRole(application.Quit)
}
