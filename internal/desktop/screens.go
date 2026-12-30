package desktop

import (
	"context"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	screensWait = time.Second
	screensPoll = 5 * time.Millisecond
)

// waitForWorkAreas polls, because Wails lists the screens in a goroutine that starts together with
// this one and has no event for when it is done.
func waitForWorkAreas(ctx context.Context, screens func() []*application.Screen) []application.Rect {
	ctx, cancel := context.WithTimeout(ctx, screensWait)
	defer cancel()
	ticker := time.NewTicker(screensPoll)
	defer ticker.Stop()
	for {
		if areas := workAreas(screens()); len(areas) > 0 {
			return areas
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// workAreas puts the main screen first, because fitFrame centers a lost window on the first one.
func workAreas(screens []*application.Screen) []application.Rect {
	var areas []application.Rect
	for _, screen := range screens {
		if screen.IsPrimary {
			areas = slices.Insert(areas, 0, screen.WorkArea)
			continue
		}
		areas = append(areas, screen.WorkArea)
	}
	return areas
}

func clickedWorkArea() application.Rect {
	screen := application.Get().Screen.ScreenNearestDipPoint(mousePosition())
	if screen == nil {
		return application.Rect{}
	}
	return screen.WorkArea
}
