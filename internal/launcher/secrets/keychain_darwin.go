//go:build darwin && !ios

package secrets

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The macOS backend stores generic passwords in the user's default keychain.
// The service, account, target domain, and raw UTF-8 value conventions match
// the `keyring` crate (v3.6.3) used by the previous Rust backend: service is
// the fixed bundle identifier, account is the entry key, the target defaults
// to the User keychain, and the secret bytes are stored verbatim as UTF-8.
// Existing secrets written by Tauri builds therefore stay readable.
func init() {
	RegisterBackend(macKeychainBackend{})
}

const (
	secPreferencesDomainUser = 0
	errSecSuccess            = 0
	errSecItemNotFound       = -25300
)

var (
	keychainAPIOnce sync.Once
	keychainAPIErr  error

	secKeychainCopyDomainDefault           func(domain int32, keychain *unsafe.Pointer) int32
	secKeychainFindGenericPassword         func(keychain unsafe.Pointer, serviceLength uint32, serviceName unsafe.Pointer, accountLength uint32, accountName unsafe.Pointer, passwordLength *uint32, passwordData *unsafe.Pointer, itemRef *unsafe.Pointer) int32
	secKeychainAddGenericPassword          func(keychain unsafe.Pointer, serviceLength uint32, serviceName unsafe.Pointer, accountLength uint32, accountName unsafe.Pointer, passwordLength uint32, passwordData unsafe.Pointer, itemRef *unsafe.Pointer) int32
	secKeychainItemModifyAttributesAndData func(itemRef unsafe.Pointer, attrList unsafe.Pointer, length uint32, data unsafe.Pointer) int32
	secKeychainItemDelete                  func(itemRef unsafe.Pointer) int32
	secKeychainItemFreeContent             func(attrList unsafe.Pointer, data unsafe.Pointer) int32
	coreFoundationRelease                  func(cf unsafe.Pointer)
)

func loadKeychainAPI() error {
	keychainAPIOnce.Do(func() {
		security, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			keychainAPIErr = fmt.Errorf("load Security.framework: %w", err)
			return
		}
		coreFoundation, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			keychainAPIErr = fmt.Errorf("load CoreFoundation.framework: %w", err)
			return
		}
		if err := registerKeychainSymbol(security, "SecKeychainCopyDomainDefault", &secKeychainCopyDomainDefault); err != nil {
			keychainAPIErr = err
			return
		}
		if err := registerKeychainSymbol(security, "SecKeychainFindGenericPassword", &secKeychainFindGenericPassword); err != nil {
			keychainAPIErr = err
			return
		}
		if err := registerKeychainSymbol(security, "SecKeychainAddGenericPassword", &secKeychainAddGenericPassword); err != nil {
			keychainAPIErr = err
			return
		}
		if err := registerKeychainSymbol(security, "SecKeychainItemModifyAttributesAndData", &secKeychainItemModifyAttributesAndData); err != nil {
			keychainAPIErr = err
			return
		}
		if err := registerKeychainSymbol(security, "SecKeychainItemDelete", &secKeychainItemDelete); err != nil {
			keychainAPIErr = err
			return
		}
		if err := registerKeychainSymbol(security, "SecKeychainItemFreeContent", &secKeychainItemFreeContent); err != nil {
			keychainAPIErr = err
			return
		}
		if err := registerKeychainSymbol(coreFoundation, "CFRelease", &coreFoundationRelease); err != nil {
			keychainAPIErr = err
			return
		}
	})
	return keychainAPIErr
}

func registerKeychainSymbol(handle uintptr, name string, target any) error {
	symbol, err := purego.Dlsym(handle, name)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", name, err)
	}
	if symbol == 0 {
		return fmt.Errorf("resolve %s: symbol not found", name)
	}
	purego.RegisterFunc(target, symbol)
	return nil
}

type macKeychainBackend struct{}

func keychainStatusDescription(status int32) string {
	switch status {
	case -25291:
		return "keychain is not available"
	case -25292:
		return "keychain is read-only"
	case -25293:
		return "keychain authentication failed"
	case -25294:
		return "keychain does not exist"
	case -25295:
		return "keychain is invalid"
	case -25299:
		return "keychain item already exists"
	case -25300:
		return "keychain item not found"
	case -25308:
		return "keychain interaction is not allowed"
	case -128:
		return "keychain access was cancelled"
	default:
		return "unknown keychain error"
	}
}

func keychainStatusError(operation string, status int32) error {
	return fmt.Errorf("%s failed: %s (OSStatus %d)", operation, keychainStatusDescription(status), status)
}

func keychainAccount(key string) ([]byte, error) {
	if key == "" {
		return nil, errors.New("keychain account name must not be empty")
	}
	if strings.IndexByte(key, 0) >= 0 {
		return nil, errors.New("keychain account name must not contain NUL bytes")
	}
	return []byte(key), nil
}

func keychainDataPointer(value []byte) unsafe.Pointer {
	if len(value) == 0 {
		return unsafe.Pointer(new(byte))
	}
	return unsafe.Pointer(&value[0])
}

func decodeKeychainValue(raw []byte) (string, error) {
	if !utf8.Valid(raw) {
		return "", errors.New("keychain secret is not valid UTF-8")
	}
	return string(raw), nil
}

func copyUserKeychain() (unsafe.Pointer, error) {
	var keychain unsafe.Pointer
	status := secKeychainCopyDomainDefault(secPreferencesDomainUser, &keychain)
	if status != errSecSuccess {
		return nil, keychainStatusError("SecKeychainCopyDomainDefault", status)
	}
	if keychain == nil {
		return nil, errors.New("SecKeychainCopyDomainDefault returned no keychain")
	}
	return keychain, nil
}

func freeKeychainItemData(data unsafe.Pointer) {
	if data != nil {
		_ = secKeychainItemFreeContent(nil, data)
	}
}

func (macKeychainBackend) Get(key string) (string, bool, error) {
	account, err := keychainAccount(key)
	if err != nil {
		return "", false, err
	}
	if err := loadKeychainAPI(); err != nil {
		return "", false, err
	}
	keychain, err := copyUserKeychain()
	if err != nil {
		return "", false, err
	}
	defer coreFoundationRelease(keychain)

	service := []byte(ServiceName)
	var passwordLength uint32
	var passwordData unsafe.Pointer
	var item unsafe.Pointer
	status := secKeychainFindGenericPassword(
		keychain,
		uint32(len(service)), keychainDataPointer(service),
		uint32(len(account)), keychainDataPointer(account),
		&passwordLength, &passwordData, &item,
	)
	runtime.KeepAlive(service)
	runtime.KeepAlive(account)
	if status == errSecItemNotFound {
		return "", false, nil
	}
	if status != errSecSuccess {
		return "", false, keychainStatusError("SecKeychainFindGenericPassword", status)
	}
	if item != nil {
		defer coreFoundationRelease(item)
	}
	defer freeKeychainItemData(passwordData)
	if passwordLength == 0 {
		return "", true, nil
	}
	if passwordData == nil {
		return "", false, errors.New("keychain returned an empty password pointer")
	}
	value, err := decodeKeychainValue(unsafe.Slice((*byte)(passwordData), int(passwordLength)))
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (macKeychainBackend) Set(key, value string) error {
	account, err := keychainAccount(key)
	if err != nil {
		return err
	}
	if err := loadKeychainAPI(); err != nil {
		return err
	}
	keychain, err := copyUserKeychain()
	if err != nil {
		return err
	}
	defer coreFoundationRelease(keychain)

	service := []byte(ServiceName)
	valueBytes := []byte(value)

	var passwordLength uint32
	var existingData unsafe.Pointer
	var item unsafe.Pointer
	status := secKeychainFindGenericPassword(
		keychain,
		uint32(len(service)), keychainDataPointer(service),
		uint32(len(account)), keychainDataPointer(account),
		&passwordLength, &existingData, &item,
	)
	runtime.KeepAlive(service)
	runtime.KeepAlive(account)
	freeKeychainItemData(existingData)
	if status == errSecSuccess {
		if item == nil {
			return errors.New("SecKeychainFindGenericPassword returned no item")
		}
		defer coreFoundationRelease(item)
		status = secKeychainItemModifyAttributesAndData(item, nil, uint32(len(valueBytes)), keychainDataPointer(valueBytes))
		runtime.KeepAlive(valueBytes)
		if status != errSecSuccess {
			return keychainStatusError("SecKeychainItemModifyAttributesAndData", status)
		}
		return nil
	}
	if status != errSecItemNotFound {
		return keychainStatusError("SecKeychainFindGenericPassword", status)
	}
	status = secKeychainAddGenericPassword(
		keychain,
		uint32(len(service)), keychainDataPointer(service),
		uint32(len(account)), keychainDataPointer(account),
		uint32(len(valueBytes)), keychainDataPointer(valueBytes),
		nil,
	)
	runtime.KeepAlive(service)
	runtime.KeepAlive(account)
	runtime.KeepAlive(valueBytes)
	if status != errSecSuccess {
		return keychainStatusError("SecKeychainAddGenericPassword", status)
	}
	return nil
}

func (macKeychainBackend) Delete(key string) error {
	account, err := keychainAccount(key)
	if err != nil {
		return err
	}
	if err := loadKeychainAPI(); err != nil {
		return err
	}
	keychain, err := copyUserKeychain()
	if err != nil {
		return err
	}
	defer coreFoundationRelease(keychain)

	service := []byte(ServiceName)
	var passwordLength uint32
	var passwordData unsafe.Pointer
	var item unsafe.Pointer
	status := secKeychainFindGenericPassword(
		keychain,
		uint32(len(service)), keychainDataPointer(service),
		uint32(len(account)), keychainDataPointer(account),
		&passwordLength, &passwordData, &item,
	)
	runtime.KeepAlive(service)
	runtime.KeepAlive(account)
	freeKeychainItemData(passwordData)
	if status == errSecItemNotFound {
		return nil
	}
	if status != errSecSuccess {
		return keychainStatusError("SecKeychainFindGenericPassword", status)
	}
	if item == nil {
		return nil
	}
	defer coreFoundationRelease(item)
	status = secKeychainItemDelete(item)
	if status == errSecItemNotFound {
		return nil
	}
	if status != errSecSuccess {
		return keychainStatusError("SecKeychainItemDelete", status)
	}
	return nil
}
