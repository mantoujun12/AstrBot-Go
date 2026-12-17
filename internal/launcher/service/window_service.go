package service

import (
	"runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

const (
	mainWindowName = "main"
	chatWindowName = "chat"
)

// WindowService exposes main/chat window lifecycle operations and quit.
type WindowService struct {
	process  *process.ProcessManager
	targetMu sync.Mutex
	target   string
}

// NewWindowService creates the window lifecycle service.
func NewWindowService(manager *process.ProcessManager) *WindowService {
	return &WindowService{process: manager}
}

// ShowMainWindow reveals and focuses the main launcher window.
func (s *WindowService) ShowMainWindow() error {
	app := application.Get()
	if app == nil {
		return apperr.Other("Application is not running")
	}
	window, ok := app.Window.GetByName(mainWindowName)
	if !ok {
		return apperr.Other("Main window does not exist")
	}
	window.Show()
	window.UnMinimise()
	window.Focus()
	return nil
}

// QuitApp stops managed instances and exits the application.
func (s *WindowService) QuitApp() {
	if s.process != nil {
		s.process.Shutdown()
	}
	if app := application.Get(); app != nil {
		app.Quit()
	}
}

// OpenChatWindow creates or focuses the standalone chat window.
func (s *WindowService) OpenChatWindow(instanceID *string) error {
	var target string
	if instanceID != nil && strings.TrimSpace(*instanceID) != "" {
		id := *instanceID
		manifest, err := config.LoadManifest()
		if err != nil {
			return err
		}
		if _, ok := manifest.Instances[id]; !ok {
			return apperr.InstanceNotFound(id)
		}
		target = id
	}
	if target != "" {
		s.targetMu.Lock()
		s.target = target
		s.targetMu.Unlock()
	}
	app := application.Get()
	if app == nil {
		return apperr.Other("Application is not running")
	}
	window, ok := app.Window.GetByName(chatWindowName)
	if !ok {
		frameless := runtime.GOOS != "darwin"
		window = app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:            chatWindowName,
			Title:           "AstrBot Chat",
			Width:           1280,
			Height:          720,
			MinWidth:        480,
			MinHeight:       560,
			URL:             "/#/chat",
			Frameless:       frameless,
			InitialPosition: application.WindowCentered,
			Windows: application.WindowsWindow{
				WebView2CompositionHosting: runtime.GOOS == "windows",
				NonClientRegionSupport:     runtime.GOOS == "windows",
			},
		})
	} else {
		window.Show()
		window.UnMinimise()
		window.Focus()
	}
	if target != "" {
		window.EmitEvent("chat-target-changed", target)
	}
	return nil
}

// ChatWindowTarget returns the last targeted chat instance id or "".
func (s *WindowService) ChatWindowTarget() string {
	s.targetMu.Lock()
	defer s.targetMu.Unlock()
	return s.target
}

// SetWindowTheme applies the native window title-bar theme where supported.
func (s *WindowService) SetWindowTheme(dark bool) error {
	app := application.Get()
	if app == nil {
		return nil
	}
	window, ok := app.Window.GetByName("main")
	if !ok || window == nil {
		return nil
	}
	return applyNativeWindowTheme(window, dark)
}
