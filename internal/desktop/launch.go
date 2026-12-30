package desktop

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include <stdbool.h>
#import <Cocoa/Cocoa.h>

static bool isLoginLaunch = false;

static void watchLaunch(void) {
	[NSNotificationCenter.defaultCenter
		addObserverForName:NSApplicationDidFinishLaunchingNotification
		object:nil
		queue:nil
		usingBlock:^(NSNotification *notification) {
			NSAppleEventDescriptor *event = NSAppleEventManager.sharedAppleEventManager.currentAppleEvent;
			isLoginLaunch = event.eventID == kAEOpenApplication &&
				[event paramDescriptorForKeyword:keyAEPropData].enumCodeValue == keyAELaunchedAsLogInItem;
		}];
}

static bool openedAtLogin(void) {
	return isLoginLaunch;
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// watchLaunch runs before the app starts, because macOS offers the event that opened it only during the launch.
func watchLaunch() (openedAtLogin func() bool) {
	C.watchLaunch()
	return func() bool {
		// On the main thread, so the answer comes after the launch that is being watched.
		return application.InvokeSyncWithResult(func() bool {
			return bool(C.openedAtLogin())
		})
	}
}
