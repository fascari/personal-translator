package desktop

import (
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func fitFrame(frame application.Rect, areas []application.Rect) application.Rect {
	if len(areas) == 0 {
		return frame
	}
	shared := func(area application.Rect) int {
		common := area.Intersect(frame)
		return common.Width * common.Height
	}
	area := slices.MaxFunc(areas, func(a, b application.Rect) int {
		return shared(a) - shared(b)
	})
	isGone := shared(area) == 0
	if isGone {
		area = areas[0]
	}
	frame.Width = min(frame.Width, area.Width)
	frame.Height = min(frame.Height, area.Height)
	if isGone {
		frame.X = area.X + (area.Width-frame.Width)/2
		frame.Y = area.Y + (area.Height-frame.Height)/2
		return frame
	}
	frame.X = min(max(frame.X, area.X), area.X+area.Width-frame.Width)
	frame.Y = min(max(frame.Y, area.Y), area.Y+area.Height-frame.Height)
	return frame
}
