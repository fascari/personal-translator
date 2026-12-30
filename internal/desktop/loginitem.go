package desktop

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework ServiceManagement
#include <stdbool.h>
#import <ServiceManagement/ServiceManagement.h>

static bool loginItemNeedsApproval(void) {
	@autoreleasepool {
		return SMAppService.mainAppService.status == SMAppServiceStatusRequiresApproval;
	}
}

static void showLoginItems(void) {
	@autoreleasepool {
		[SMAppService openSystemSettingsLoginItems];
	}
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

const (
	loginItemOff     loginItemState = "off"
	loginItemOn      loginItemState = "on"
	loginItemBlocked loginItemState = "blocked"
)

type (
	loginItemState string

	macLoginItem struct{}
)

func (macLoginItem) State() (loginItemState, error) {
	// Asked directly, because Wails reports an item that the user blocked as one that was never added.
	if C.loginItemNeedsApproval() {
		return loginItemBlocked, nil
	}
	isOn, err := application.Get().Autostart.IsEnabled()
	if err != nil {
		return "", err
	}
	if isOn {
		return loginItemOn, nil
	}
	return loginItemOff, nil
}

func (macLoginItem) Enable() error {
	return application.Get().Autostart.Enable()
}

func (macLoginItem) Disable() error {
	return application.Get().Autostart.Disable()
}

func (macLoginItem) ShowInSystemSettings() {
	C.showLoginItems()
}
