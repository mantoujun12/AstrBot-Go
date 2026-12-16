//go:build windows

package instance

import (
	"strings"

	"golang.org/x/sys/windows"
)

func availableDiskBytes(path string) (uint64, error) {
	if !strings.HasSuffix(path, `\`) && !strings.HasSuffix(path, "/") {
		path += `\`
	}
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var available, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &available, &total, &totalFree); err != nil {
		return 0, err
	}
	return available, nil
}
