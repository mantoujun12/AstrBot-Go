//go:build windows

package secrets

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Windows backend stores Generic credentials in the Credential
// Manager. The target-name and blob conventions match the `keyring` crate
// used by the previous Rust backend (keyring v3.6.3): the target name is
// `<key>.<service>`, the blob is the UTF-16LE encoding of the secret
// without a trailing NUL, and the credential persists enterprise-wide.
// Existing secrets written by Tauri builds therefore stay readable.
func init() {
	RegisterBackend(credentialManagerBackend{})
}

const (
	credTypeGeneric       = 1
	credPersistEnterprise = 3
	// errorNotFound is Win32 ERROR_NOT_FOUND: the credential does not
	// exist.
	errorNotFound = 1168
)

var (
	modadvapi32     = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW  = modadvapi32.NewProc("CredWriteW")
	procCredReadW   = modadvapi32.NewProc("CredReadW")
	procCredDeleteW = modadvapi32.NewProc("CredDeleteW")
	procCredFree    = modadvapi32.NewProc("CredFree")
)

// credential mirrors CREDENTIALW from wincred.h.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlob     *byte
	CredentialBlobSize uint32
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type credentialManagerBackend struct{}

// targetName computes the Credential Manager target name for a key.
func (credentialManagerBackend) targetName(key string) string {
	return key + "." + ServiceName
}

// encodeCredentialBlob encodes a secret as UTF-16LE without a trailing NUL,
// matching the previous Rust backend (keyring v3.6.3). UTF-16 encoding must
// use surrogate pairs for non-BMP characters instead of truncating runes.
func encodeCredentialBlob(value string) []byte {
	units := utf16.Encode([]rune(value))
	blob := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(blob[i*2:], unit)
	}
	return blob
}

// decodeCredentialBlob decodes a UTF-16LE credential blob. Empty or
// odd-length blobs are rejected as malformed.
func decodeCredentialBlob(blob []byte) (string, bool) {
	if len(blob) == 0 || len(blob)%2 != 0 {
		return "", false
	}
	units := make([]uint16, len(blob)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(blob[i*2:])
	}
	return string(utf16.Decode(units)), true
}

func (credentialManagerBackend) Set(key, value string) error {
	target, err := windows.UTF16PtrFromString(credentialManagerBackend{}.targetName(key))
	if err != nil {
		return fmt.Errorf("invalid credential key: %w", err)
	}
	username, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return fmt.Errorf("invalid credential key: %w", err)
	}

	// Store the secret as UTF-16LE without a trailing NUL, exactly like the
	// previous backend, so both builds read the same bytes.
	blob := encodeCredentialBlob(value)
	var blobPtr *byte
	if len(blob) > 0 {
		blobPtr = &blob[0]
	}

	record := credential{
		Type:               credTypeGeneric,
		TargetName:         target,
		UserName:           username,
		CredentialBlob:     blobPtr,
		CredentialBlobSize: uint32(len(blob)),
		Persist:            credPersistEnterprise,
	}

	ret, _, err := procCredWriteW.Call(
		uintptr(unsafe.Pointer(&record)),
		0,
	)
	if ret == 0 {
		return fmt.Errorf("CredWriteW failed: %w", err)
	}
	return nil
}

func (credentialManagerBackend) Get(key string) (string, bool, error) {
	target, err := windows.UTF16PtrFromString(credentialManagerBackend{}.targetName(key))
	if err != nil {
		return "", false, fmt.Errorf("invalid credential key: %w", err)
	}

	var record *credential
	ret, _, err := procCredReadW.Call(
		uintptr(unsafe.Pointer(target)),
		credTypeGeneric,
		0,
		uintptr(unsafe.Pointer(&record)),
	)
	if ret == 0 {
		if errno, ok := err.(syscall.Errno); ok && errno == errorNotFound {
			return "", false, nil
		}
		return "", false, fmt.Errorf("CredReadW failed: %w", err)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(record)))

	size := int(record.CredentialBlobSize)
	if size == 0 || record.CredentialBlob == nil {
		// An empty blob holds no secret.
		return "", false, nil
	}
	blob := unsafe.Slice(record.CredentialBlob, size)
	value, ok := decodeCredentialBlob(blob)
	if !ok {
		// A malformed blob holds no usable secret.
		return "", false, nil
	}
	return value, true, nil
}

func (credentialManagerBackend) Delete(key string) error {
	target, err := windows.UTF16PtrFromString(credentialManagerBackend{}.targetName(key))
	if err != nil {
		return fmt.Errorf("invalid credential key: %w", err)
	}

	ret, _, err := procCredDeleteW.Call(
		uintptr(unsafe.Pointer(target)),
		credTypeGeneric,
		0,
	)
	if ret == 0 {
		// Deleting a missing entry is not an error, matching the previous
		// backend's behaviour.
		if errno, ok := err.(syscall.Errno); ok && errno == errorNotFound {
			return nil
		}
		return fmt.Errorf("CredDeleteW failed: %w", err)
	}
	return nil
}
