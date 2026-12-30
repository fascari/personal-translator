//go:build darwin

package keychain

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

// Frees both strings, so the caller hands over what C.CString returns.
static OSStatus deleteItem(char *service, char *account) {
	SecKeychainItemRef item = NULL;
	OSStatus status = SecKeychainFindGenericPassword(NULL,
		(UInt32)strlen(service), service, (UInt32)strlen(account), account, NULL, NULL, &item);
	free(service);
	free(account);
	if (status != errSecSuccess) {
		return status;
	}
	status = SecKeychainItemDelete(item);
	CFRelease(item);
	return status;
}
*/
import "C"

import gokeychain "github.com/keybase/go-keychain"

// deleteFromAnotherBuild uses the older API, because after an update SecItemDelete refuses
// an item that the previous build created, even when the user lets the new build read it.
func (s Store) deleteFromAnotherBuild(account string) error {
	status := C.deleteItem(C.CString(s.service), C.CString(account))
	if status != C.errSecSuccess {
		return gokeychain.Error(status)
	}
	return nil
}
