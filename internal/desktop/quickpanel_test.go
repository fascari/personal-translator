package desktop

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type (
	fakePanel struct {
		fakeWindow

		hasFocus bool
	}
)

func (f *fakePanel) IsFocused() bool {
	return f.hasFocus
}

func (f *fakePanel) Focus() {
	f.fakeWindow.Focus()
	f.hasFocus = true
}

func (f *fakePanel) Hide() application.Window {
	f.hasFocus = false
	return f.fakeWindow.Hide()
}

func hiddenPanel() *fakePanel {
	return &fakePanel{isHidden: true}
}

func centeredPanel() application.Rect {
	return application.Rect{
		X:      420,
		Y:      362,
		Width:  600,
		Height: 200,
	}
}

func openPanelAt(bounds application.Rect) fakePanel {
	return fakePanel{
		bounds:   bounds,
		shown:    1,
		focused:  1,
		hasFocus: true,
	}
}

func quickPanelIn(area application.Rect, native *fakePanel) *quickPanel {
	p := newQuickPanel(quickPanelOptions{
		ClickedArea: func() application.Rect {
			return area
		},
		OnMain: func(work func()) {
			work()
		},
	})
	p.attach(native)
	return p
}

func TestQuickPanel_Toggle_ShouldOpenInTheMiddleOfTheClickedScreen(t *testing.T) {
	tests := []struct {
		name string
		area application.Rect
		want application.Rect
	}{
		{
			name: "should center below the menu bar",
			area: laptopScreen(),
			want: centeredPanel(),
		},
		{
			name: "should center on a second screen to the left",
			area: externalScreen(),
			want: application.Rect{
				X:      -1260,
				Y:      440,
				Width:  600,
				Height: 200,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			native := hiddenPanel()

			quickPanelIn(tt.area, native).toggle()

			require.Equal(t, openPanelAt(tt.want), *native)
		})
	}
}

func TestQuickPanel_ShouldHide(t *testing.T) {
	tests := []struct {
		name string
		act  func(p *quickPanel, native *fakePanel)
	}{
		{
			name: "should hide when the icon is clicked again",
			act: func(p *quickPanel, _ *fakePanel) {
				p.toggle()
			},
		},
		{
			name: "should hide when a click elsewhere takes the focus",
			act: func(p *quickPanel, native *fakePanel) {
				native.hasFocus = false
				p.loseFocus()
			},
		},
		{
			name: "should hide when the page asks",
			act: func(p *quickPanel, _ *fakePanel) {
				p.hide()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			native := hiddenPanel()
			p := quickPanelIn(laptopScreen(), native)
			p.toggle()

			tt.act(p, native)
			hidden := *native
			p.toggle()

			wantHidden := openPanelAt(centeredPanel())
			wantHidden.isHidden = true
			wantHidden.hasFocus = false
			wantReopened := openPanelAt(centeredPanel())
			wantReopened.shown = 2
			wantReopened.focused = 2
			require.Equal(t, wantHidden, hidden)
			require.Equal(t, wantReopened, *native)
		})
	}
}

func TestQuickPanel_LoseFocus_ShouldIgnoreAnEventFromBeforeItReopened(t *testing.T) {
	native := hiddenPanel()
	p := quickPanelIn(laptopScreen(), native)
	p.toggle()
	p.toggle()
	p.toggle()

	p.loseFocus()

	want := openPanelAt(centeredPanel())
	want.shown = 2
	want.focused = 2
	require.Equal(t, want, *native)
}

func TestQuickPanel_Resize_ShouldGrowDownwards(t *testing.T) {
	tests := []struct {
		name       string
		height     int
		wantHeight int
	}{
		{
			name:       "should keep the top still",
			height:     420,
			wantHeight: 420,
		},
		{
			name:       "should stop at the bottom of the screen",
			height:     2000,
			wantHeight: 538,
		},
		{
			name:       "should ignore a page without a layout",
			height:     0,
			wantHeight: 200,
		},
	}
	for _, tt := range tests {
		want := application.Rect{
			X:      420,
			Y:      362,
			Width:  600,
			Height: tt.wantHeight,
		}
		t.Run(tt.name, func(t *testing.T) {
			native := hiddenPanel()
			p := quickPanelIn(laptopScreen(), native)
			p.toggle()

			p.resize(tt.height)

			require.Equal(t, openPanelAt(want), *native)
		})
		t.Run(tt.name+" when it grew while hidden", func(t *testing.T) {
			native := hiddenPanel()
			p := quickPanelIn(laptopScreen(), native)

			p.resize(tt.height)
			before := *native
			p.toggle()

			require.Equal(t, *hiddenPanel(), before)
			require.Equal(t, openPanelAt(want), *native)
		})
	}
}

func TestQuickPanel_ShouldIgnoreEverythingBeforeItsWindowExists(t *testing.T) {
	p := newQuickPanel(quickPanelOptions{})

	require.NotPanics(t, p.toggle)
	require.NotPanics(t, p.hide)
	require.NotPanics(t, p.loseFocus)
	require.NotPanics(t, func() {
		p.resize(300)
	})
}

func TestQuickPanel_ShouldMoveAndResizeInOneTurnOfTheMainThread(t *testing.T) {
	native := hiddenPanel()
	var turns []func()
	p := newQuickPanel(quickPanelOptions{
		ClickedArea: laptopScreen,
		OnMain: func(work func()) {
			turns = append(turns, work)
		},
	})
	p.attach(native)

	p.toggle()
	before := native.bounds

	require.Empty(t, before)
	require.Len(t, turns, 1)
	turns[0]()
	require.Equal(t, openPanelAt(centeredPanel()), *native)
}
