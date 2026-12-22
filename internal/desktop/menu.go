package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

// newMenu builds the native menu bar. Without the Edit role the webview gets
// no Cmd+C, Cmd+V or Cmd+Z, because macOS routes those through the menu.
func newMenu() *application.Menu {
	menu := application.NewMenu()
	menu.AddRole(application.AppMenu)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	return menu
}
