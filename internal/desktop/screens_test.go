package desktop

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWaitForWorkAreas_ShouldAnswerOnceTheScreensAreListed(t *testing.T) {
	listed := []*application.Screen{
		{WorkArea: externalScreen()},
		{
			WorkArea:  laptopScreen(),
			IsPrimary: true,
		},
	}

	tests := []struct {
		name  string
		after time.Duration
		want  []application.Rect
	}{
		{
			name:  "should wait and put the main screen first",
			after: 20 * time.Millisecond,
			want:  []application.Rect{laptopScreen(), externalScreen()},
		},
		{
			name:  "should give up on screens that never come",
			after: time.Hour,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()

				got := waitForWorkAreas(t.Context(), func() []*application.Screen {
					if time.Since(start) < tt.after {
						return nil
					}
					return listed
				})

				require.Equal(t, tt.want, got)
			})
		})
	}
}
