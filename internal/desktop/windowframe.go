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

// panelFrame centers the starting height and not the current one, so the top stays still while the panel grows.
func panelFrame(area application.Rect, height int) application.Rect {
	top := area.Y + (area.Height-panelHeight)/2
	return application.Rect{
		X:      area.X + (area.Width-panelWidth)/2,
		Y:      top,
		Width:  panelWidth,
		Height: min(height, area.Y+area.Height-top),
	}
}
