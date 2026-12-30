package desktop

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	panelWindow = "panel"

	panelWidth  = 600
	panelHeight = 200
)

type (
	nativePanel interface {
		IsFocused() bool
		SetSize(width int, height int) application.Window
		SetPosition(x int, y int)
		Show() application.Window
		Hide() application.Window
		Focus()
	}

	quickPanelOptions struct {
		ClickedArea func() application.Rect
		OnMain      func(func())
	}

	quickPanel struct {
		clickedArea func() application.Rect
		onMain      func(func())

		// Never taken on the main thread, because its holder waits for that thread.
		mu     sync.Mutex
		native nativePanel
		isOpen bool
		area   application.Rect
		height int
	}
)

func newQuickPanel(opts quickPanelOptions) *quickPanel {
	return &quickPanel{
		clickedArea: opts.ClickedArea,
		onMain:      opts.OnMain,
		height:      panelHeight,
	}
}

func (p *quickPanel) create(app *application.App) {
	look := nativeLook()
	look.WindowClass = application.MacWindowClassPanel
	look.PanelPreferences = application.MacPanelPreferences{
		FloatingPanel: true,
		NonActivating: true,
	}
	look.CollectionBehavior = application.MacWindowCollectionBehaviorCanJoinAllSpaces |
		application.MacWindowCollectionBehaviorFullScreenAuxiliary
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:          panelWindow,
		Title:         "Quick panel",
		Width:         panelWidth,
		Height:        panelHeight,
		Frameless:     true,
		DisableResize: true,
		Hidden:        true,
		URL:           "/#panel",
		Mac:           look,
	})
	// A hook and not a listener, because Wails destroys the window in a listener of this event.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		event.Cancel()
		p.hide()
	})
	window.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		p.loseFocus()
	})
	p.attach(window)
}

func (p *quickPanel) attach(native nativePanel) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.native = native
}

func (p *quickPanel) toggle() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.native == nil {
		return
	}
	if p.isOpen {
		p.close()
		return
	}
	p.isOpen = true
	p.area = p.clickedArea()
	p.place()
	p.native.Show()
	p.native.Focus()
}

func (p *quickPanel) hide() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.close()
}

// loseFocus ignores a late event, because the panel may be open again by the time it arrives.
func (p *quickPanel) loseFocus() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.isOpen && !p.native.IsFocused() {
		p.close()
	}
}

func (p *quickPanel) resize(height int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if height <= 0 || height == p.height {
		return
	}
	p.height = height
	if p.isOpen {
		p.place()
	}
}

func (p *quickPanel) close() {
	if !p.isOpen {
		return
	}
	p.isOpen = false
	p.native.Hide()
}

// place does both changes in one turn of the main thread, because Wails resizes from the bottom edge
// and the panel would jump on the screen between them.
func (p *quickPanel) place() {
	frame := panelFrame(p.area, p.height)
	p.onMain(func() {
		p.native.SetSize(frame.Width, frame.Height)
		p.native.SetPosition(frame.X, frame.Y)
	})
}
