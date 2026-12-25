//go:build darwin && cgo

package keychain

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>

// Use the local file-based Keychain APIs for an unbundled command-line
// executable. Restrict lookups and deletes to the same default keychain.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
enum { readItem, addItem, saveItem, replaceItem, deleteItem };
static OSStatus operate(int op, Boolean interactive, const char *service, UInt32 slen,
 const char *account, UInt32 alen, const void *password, UInt32 plen, void **out, UInt32 *len) {
 Boolean previous = false;
 OSStatus status = SecKeychainGetUserInteractionAllowed(&previous);
 if (status) return status;
 if (!interactive && previous) {
   status = SecKeychainSetUserInteractionAllowed(false);
   if (status) return status;
 }
 SecKeychainRef keychain = NULL;
 SecKeychainItemRef item = NULL;
 status = SecKeychainCopyDefault(&keychain);
 if (!status && keychain != NULL) {
   if (op == addItem) {
     status = SecKeychainAddGenericPassword(keychain,slen,service,alen,account,plen,password,NULL);
   } else {
     status = SecKeychainFindGenericPassword(keychain,slen,service,alen,account,
     op == readItem ? len : NULL,op == readItem ? out : NULL,&item);
   }
   if (op == saveItem && status == errSecItemNotFound) {
     status = SecKeychainAddGenericPassword(keychain,slen,service,alen,account,plen,password,NULL);
   } else if (!status && (op == saveItem || op == replaceItem)) {
     status = SecKeychainItemModifyAttributesAndData(item,NULL,plen,password);
   } else if (!status && op == deleteItem) {
     status = SecKeychainItemDelete(item);
   }
 } else if (!status) status = errSecNoDefaultKeychain;
 if (item) CFRelease(item);
 if (keychain) CFRelease(keychain);
 if (!interactive && previous) SecKeychainSetUserInteractionAllowed(previous);
 return status;
}
static void freePassword(void *p) { SecKeychainItemFreeContent(NULL,p); }
#pragma clang diagnostic pop
*/
import "C"

import (
	"fmt"
	"sync"
	"unsafe"
)

const Supported = true

// Serialize changes to the process-wide interaction setting.
var mu sync.Mutex

func operate(op C.int, i Item, secret string, interactive bool) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	service := i.service()
	s, a := C.CString(service), C.CString(i.Username)
	defer C.free(unsafe.Pointer(s))
	defer C.free(unsafe.Pointer(a))
	var out unsafe.Pointer
	var n C.UInt32
	var allow C.Boolean
	if interactive {
		allow = 1
	}
	status := C.operate(op, allow, s, C.UInt32(len(service)), a, C.UInt32(len(i.Username)), unsafe.Pointer(unsafe.StringData(secret)), C.UInt32(len(secret)), &out, &n)
	if out != nil {
		defer C.freePassword(out)
	}
	switch status {
	case C.errSecSuccess:
		if op != C.readItem {
			return "", nil
		}
		if n == 0 || n > 65536 || out == nil {
			return "", fmt.Errorf("invalid Keychain password size")
		}
		return C.GoStringN((*C.char)(out), C.int(n)), nil
	case C.errSecDuplicateItem:
		return "", ErrExists
	case C.errSecItemNotFound:
		return "", ErrMissing
	case C.errSecInteractionNotAllowed, C.errSecAuthFailed, C.errSecUserCanceled:
		return "", ErrAccess
	default:
		return "", fmt.Errorf("Keychain operation failed (OSStatus %d)", status)
	}
}

func (Native) Read(i Item, interactive bool) (string, error) {
	return operate(C.readItem, i, "", interactive)
}
func (Native) Add(i Item, password string, interactive bool) error {
	_, err := operate(C.addItem, i, password, interactive)
	return err
}
func (Native) Save(i Item, password string, interactive bool) error {
	_, err := operate(C.saveItem, i, password, interactive)
	return err
}
func (Native) Delete(i Item, interactive bool) error {
	_, err := operate(C.deleteItem, i, "", interactive)
	return err
}

func (Native) Replace(i Item, password string, interactive bool) error {
	_, err := operate(C.replaceItem, i, password, interactive)
	return err
}
