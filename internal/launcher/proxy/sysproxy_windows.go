//go:build windows

package proxy

import (
	"encoding/binary"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// localNoProxyEntries are the destinations a Windows "<local>" override
// stands for.
var localNoProxyEntries = [4]string{"localhost", "127.0.0.1", "::1", ".local"}

// proxyAssignment distinguishes the Windows ProxyServer key meanings.
type proxyAssignment int

const (
	proxyAssignmentAll proxyAssignment = iota
	proxyAssignmentHTTP
	proxyAssignmentHTTPS
)

var (
	modadvapi32             = windows.NewLazySystemDLL("advapi32.dll")
	procRegGetValueW        = modadvapi32.NewProc("RegGetValueW")
	regTypeDWORD     uint32 = 4 // RRF_RT_REG_DWORD
	regTypeSZ        uint32 = 2 // RRF_RT_REG_SZ
)

const ieSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// sysproxyRead reads the per-user Windows system proxy (the IE settings
// registry values), mirroring the previous backend's behaviour: disabled,
// missing, or unusable settings read as no proxy.
func sysproxyRead() *Settings {
	enabled, ok := regGetDWORD(ieSettingsKey, "ProxyEnable")
	if !ok || enabled == 0 {
		return nil
	}
	rawServer, ok := regGetString(ieSettingsKey, "ProxyServer")
	if !ok {
		return nil
	}
	settings := parseWindowsProxyServer(rawServer)

	noProxy := ""
	if override, ok := regGetString(ieSettingsKey, "ProxyOverride"); ok {
		noProxy = joinNoProxyEntries(strings.Split(override, ";"))
	}
	settings.NoProxy = normalizeOptional(noProxy)

	if !settings.HasProxy() {
		return nil
	}
	return &settings
}

// regGetDWORD reads a REG_DWORD value from HKCU.
func regGetDWORD(key, value string) (uint32, bool) {
	keyUTF16, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return 0, false
	}
	valueUTF16, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return 0, false
	}
	var data uint32
	size := uint32(unsafe.Sizeof(data))
	ret, _, _ := procRegGetValueW.Call(
		uintptr(windows.HKEY_CURRENT_USER),
		uintptr(unsafe.Pointer(keyUTF16)),
		uintptr(unsafe.Pointer(valueUTF16)),
		uintptr(regTypeDWORD),
		0,
		uintptr(unsafe.Pointer(&data)),
		uintptr(unsafe.Pointer(&size)),
	)
	if ret != 0 {
		return 0, false
	}
	return data, true
}

// regGetString reads a REG_SZ value from HKCU.
func regGetString(key, value string) (string, bool) {
	keyUTF16, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return "", false
	}
	valueUTF16, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return "", false
	}

	var size uint32
	ret, _, _ := procRegGetValueW.Call(
		uintptr(windows.HKEY_CURRENT_USER),
		uintptr(unsafe.Pointer(keyUTF16)),
		uintptr(unsafe.Pointer(valueUTF16)),
		uintptr(regTypeSZ),
		0,
		0,
		uintptr(unsafe.Pointer(&size)),
	)
	const errorFileNotFound = 2
	if ret != 0 || size == 0 {
		return "", false
	}
	if ret == uintptr(errorFileNotFound) {
		return "", false
	}

	buffer := make([]byte, size+2)
	size2 := size
	ret, _, _ = procRegGetValueW.Call(
		uintptr(windows.HKEY_CURRENT_USER),
		uintptr(unsafe.Pointer(keyUTF16)),
		uintptr(unsafe.Pointer(valueUTF16)),
		uintptr(regTypeSZ),
		0,
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(unsafe.Pointer(&size2)),
	)
	if ret != 0 {
		return "", false
	}

	// The registry returns UTF-16 code units with a trailing NUL.
	units := make([]uint16, size2/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(buffer[i*2:])
	}
	for i, unit := range units {
		if unit == 0 {
			units = units[:i]
			break
		}
	}
	return string(utf16.Decode(units)), true
}

// normalizeNoProxyEntry rewrites one Windows ProxyOverride entry into the
// no-proxy convention used by the HTTP stack.
func normalizeNoProxyEntry(entry string) []string {
	trimmed := strings.TrimSpace(entry)
	if trimmed == "" {
		return nil
	}

	if strings.EqualFold(trimmed, "<local>") {
		return localNoProxyEntries[:]
	}

	normalized := trimmed
	if suffix, found := strings.CutPrefix(trimmed, "*."); found {
		normalized = "." + suffix
	}
	if normalized == "" {
		return nil
	}
	return []string{normalized}
}

// joinNoProxyEntries normalizes and dedupes Windows override entries.
func joinNoProxyEntries(entries []string) string {
	normalized := make([]string, 0, len(entries))
	for _, entry := range entries {
		for _, value := range normalizeNoProxyEntry(entry) {
			duplicate := false
			for _, existing := range normalized {
				if strings.EqualFold(existing, value) {
					duplicate = true
					break
				}
			}
			if !duplicate {
				normalized = append(normalized, value)
			}
		}
	}
	return strings.Join(normalized, ",")
}

// parseProxyURLSlot turns one ProxyServer assignment into settings, with
// the default scheme when the raw value has none.
func parseProxyURLSlot(assignment proxyAssignment, raw, defaultScheme string) (Settings, bool) {
	proxyURL, scheme, ok := NormalizeProxyURLWithScheme(raw, defaultScheme)
	if !ok {
		return Settings{}, false
	}

	kind, valid := SchemeKindFromScheme(scheme)
	if !valid {
		return Settings{}, false
	}
	if kind == SchemeSocksFamily {
		return NewSettings(SourceSystem, proxyURL, "", "", ""), true
	}

	switch assignment {
	case proxyAssignmentAll:
		return NewSettings(SourceSystem, "", proxyURL, proxyURL, ""), true
	case proxyAssignmentHTTP:
		return NewSettings(SourceSystem, "", proxyURL, "", ""), true
	default:
		return NewSettings(SourceSystem, "", "", proxyURL, ""), true
	}
}

// parseWindowsProxyServer parses a ProxyServer value, which is either one
// bare proxy address or "key=value;key=value" segments.
func parseWindowsProxyServer(raw string) Settings {
	settings := NewSettings(SourceSystem, "", "", "", "")

	if !strings.Contains(raw, "=") {
		proxyURL, scheme, ok := NormalizeProxyURLWithScheme(raw, "http")
		if !ok {
			return settings
		}
		if kind, valid := SchemeKindFromScheme(scheme); valid && kind == SchemeSocksFamily {
			settings.AllProxy = proxyURL
		} else if valid {
			settings.HTTPProxy = proxyURL
			settings.HTTPSProxy = proxyURL
		}
		return settings
	}

	for _, segment := range strings.Split(raw, ";") {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		key, value, found := strings.Cut(segment, "=")
		if !found {
			continue
		}

		switch strings.ToLower(strings.TrimSpace(key)) {
		case "http":
			if parsed, ok := parseProxyURLSlot(proxyAssignmentHTTP, value, "http"); ok {
				settings.HTTPProxy = parsed.HTTPProxy
			}
		case "https":
			if parsed, ok := parseProxyURLSlot(proxyAssignmentHTTPS, value, "http"); ok {
				settings.HTTPSProxy = parsed.HTTPSProxy
			}
		case "socks":
			if parsed, ok := parseProxyURLSlot(proxyAssignmentAll, value, "socks5"); ok {
				settings.AllProxy = parsed.AllProxy
			}
		case "socks4", "socks4a", "socks5", "socks5h":
			if parsed, ok := parseProxyURLSlot(proxyAssignmentAll, value, strings.TrimSpace(key)); ok {
				settings.AllProxy = parsed.AllProxy
			}
		}
	}
	return settings
}

// keep syscall imported for Win32 error constants used by callers.
var _ = syscall.ERROR_FILE_NOT_FOUND
