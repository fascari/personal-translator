package desktop

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func laptopScreen() application.Rect {
	return application.Rect{
		Y:      25,
		Width:  1440,
		Height: 875,
	}
}

func externalScreen() application.Rect {
	return application.Rect{
		X:      -1920,
		Width:  1920,
		Height: 1080,
	}
}

func TestFitFrame_ShouldKeepTheWindowInReach(t *testing.T) {
	tests := []struct {
		name  string
		frame application.Rect
		areas []application.Rect
		want  application.Rect
	}{
		{
			name: "should keep a frame that fits",
			frame: application.Rect{
				X:      200,
				Y:      100,
				Width:  700,
				Height: 620,
			},
			areas: []application.Rect{laptopScreen()},
			want: application.Rect{
				X:      200,
				Y:      100,
				Width:  700,
				Height: 620,
			},
		},
		{
			name: "should keep a frame on the second screen",
			frame: application.Rect{
				X:      -1900,
				Y:      50,
				Width:  700,
				Height: 1000,
			},
			areas: []application.Rect{laptopScreen(), externalScreen()},
			want: application.Rect{
				X:      -1900,
				Y:      50,
				Width:  700,
				Height: 1000,
			},
		},
		{
			name: "should center on the main screen when its screen is gone",
			frame: application.Rect{
				X:      -1900,
				Y:      50,
				Width:  700,
				Height: 1000,
			},
			areas: []application.Rect{laptopScreen()},
			want: application.Rect{
				X:      370,
				Y:      25,
				Width:  700,
				Height: 875,
			},
		},
		{
			name: "should center when it is outside every screen both ways",
			frame: application.Rect{
				X:      9000,
				Y:      9000,
				Width:  800,
				Height: 700,
			},
			areas: []application.Rect{laptopScreen(), externalScreen()},
			want: application.Rect{
				X:      320,
				Y:      112,
				Width:  800,
				Height: 700,
			},
		},
		{
			name: "should bring back a frame that hangs over an edge",
			frame: application.Rect{
				X:      1400,
				Y:      800,
				Width:  700,
				Height: 620,
			},
			areas: []application.Rect{laptopScreen()},
			want: application.Rect{
				X:      740,
				Y:      280,
				Width:  700,
				Height: 620,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, fitFrame(tt.frame, tt.areas))
		})
	}
}
