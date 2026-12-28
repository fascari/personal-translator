package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

// newMenu includes the Edit role, because macOS routes Cmd+C, Cmd+V and Cmd+Z
// through the menu and the webview gets none of them otherwise.
func newMenu(openSettings func()) *application.Menu {
	menu := application.NewMenu()
	addAppMenu(menu, openSettings)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	return menu
}

// addAppMenu repeats the AppMenu role of Wails, because that role has no place for Settings.
func addAppMenu(menu *application.Menu, openSettings func()) {
	app := menu.AddSubmenu(appName)
	app.AddRole(application.About)
	app.AddSeparator()
	app.Add("Settings…").SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) {
		openSettings()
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
