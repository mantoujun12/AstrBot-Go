//go:build windows

package service

import (
	"os"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	syswindows "golang.org/x/sys/windows"
)

const (
	wailsTrayWindowClass = "WailsWebviewWindow"
	maxTrayIconID        = 32
)

var procFindWindowExW = syswindows.NewLazySystemDLL("user32.dll").NewProc("FindWindowExW")

// syscall.NewCallback slots are never released, so all tray window enumerations
// share one package-level callback routed through the guarded collector.
var (
	trayEnumMu        sync.Mutex
	trayEnumCollector func(w32.HWND)
)

var trayEnumCallback = syscall.NewCallback(handleEnumTrayWindow)

func handleEnumTrayWindow(window w32.HWND, _ uintptr) uintptr {
	if trayEnumCollector != nil {
		trayEnumCollector(window)
	}
	return 1
}

func currentTrayAnchor() (*application.Point, *application.Rect) {
	if rect := currentTrayIconRect(); rect != nil {
		return &application.Point{
			X: rect.X + rect.Width/2,
			Y: rect.Y + rect.Height/2,
		}, rect
	}
	return currentTrayCursorPoint(), nil
}

func currentTrayCursorPoint() *application.Point {
	x, y, ok := w32.GetCursorPos()
	if !ok {
		return nil
	}
	point := application.PhysicalToDipPoint(application.Point{X: x, Y: y})
	return &point
}

// Shell_NotifyIconGetRect may return physical or logical pixels. Accept the
// coordinate unit that contains the corresponding cursor position.
func currentTrayIconRect() *application.Rect {
	cursorX, cursorY, ok := w32.GetCursorPos()
	if !ok {
		return nil
	}
	cursorPhysical := application.Point{X: cursorX, Y: cursorY}
	cursorDIP := application.PhysicalToDipPoint(cursorPhysical)
	windows := ownTrayWindows()
	for _, window := range windows {
		for id := uint32(1); id <= maxTrayIconID; id++ {
			bounds, err := w32.GetSystrayBounds(window, id)
			if err != nil || bounds == nil {
				continue
			}
			rect := application.Rect{
				X:      int(bounds.Left),
				Y:      int(bounds.Top),
				Width:  int(bounds.Right - bounds.Left),
				Height: int(bounds.Bottom - bounds.Top),
			}
			if rect.Width <= 0 || rect.Height <= 0 {
				continue
			}
			if trayRectContains(cursorPhysical, rect) {
				dip := application.PhysicalToDipRect(rect)
				return &dip
			}
			if trayRectContains(cursorDIP, rect) {
				logical := rect
				return &logical
			}
		}
	}
	return nil
}

func trayRectContains(point application.Point, rect application.Rect) bool {
	return point.X >= rect.X && point.X < rect.X+rect.Width &&
		point.Y >= rect.Y && point.Y < rect.Y+rect.Height
}

// Wails does not expose its tray HWND or ID. Limit candidates to this process
// and validate the returned rectangle against the click before using it.
func ownTrayWindows() []w32.HWND {
	var result []w32.HWND
	seen := make(map[w32.HWND]bool)
	add := func(window w32.HWND) {
		if window == 0 || seen[window] {
			return
		}
		_, processID := w32.GetWindowThreadProcessId(window)
		if processID != os.Getpid() ||
			w32.GetClassName(window) != wailsTrayWindowClass ||
			w32.GetWindowText(window) != "" {
			return
		}
		seen[window] = true
		result = append(result, window)
	}

	className, _ := syswindows.UTF16PtrFromString(wailsTrayWindowClass)
	for childAfter := uintptr(0); ; {
		handle, _, _ := procFindWindowExW.Call(
			uintptr(w32.HWND_MESSAGE),
			childAfter,
			uintptr(unsafe.Pointer(className)),
			0,
		)
		if handle == 0 {
			break
		}
		add(w32.HWND(handle))
		childAfter = handle
	}
	for window := w32.GetWindow(w32.HWND_MESSAGE, w32.GW_HWNDFIRST); window != 0; window = w32.GetWindow(window, w32.GW_HWNDNEXT) {
		add(window)
	}
	// EnumWindows invokes the callback synchronously on this goroutine; holding
	// the lock for the whole enumeration keeps concurrent callers isolated.
	trayEnumMu.Lock()
	trayEnumCollector = add
	defer func() {
		trayEnumCollector = nil
		trayEnumMu.Unlock()
	}()
	w32.EnumWindows(trayEnumCallback, 0)
	return result
}
