package desktop

/*
#cgo LDFLAGS: -framework ApplicationServices
#include <ApplicationServices/ApplicationServices.h>

static CGPoint mouseLocation(void) {
	CGEventRef event = CGEventCreate(NULL);
	if (event == NULL) {
		return CGPointZero;
	}
	CGPoint location = CGEventGetLocation(event);
	CFRelease(event);
	return location;
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// mousePosition asks macOS, because Wails tells neither where the menu bar icon is nor where it was clicked.
func mousePosition() application.Point {
	location := C.mouseLocation()
	return application.Point{
		X: int(location.x),
		Y: int(location.y),
	}
}
