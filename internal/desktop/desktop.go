package desktop

import (
	"io/fs"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const appName = "Personal Translator"

type Options struct {
	Assets fs.FS
	Logger *slog.Logger
}

// New assembles the application with its window and menu. It does not start
// the event loop, so tests can inspect the result and main calls Run.
func New(opts Options) *application.App {
	app := application.New(application.Options{
		Name:        appName,
		Description: "Translate and improve text in your own voice",
		Logger:      opts.Logger,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(opts.Assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Menu.SetApplicationMenu(newMenu())

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  appName,
		Width:  900,
		Height: 600,
		URL:    "/",
	})

	return app
}
