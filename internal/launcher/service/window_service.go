package service

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/lifecycle"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/windowstate"
)

const (
	mainWindowName = "main"
	chatWindowName = "chat"

	autostartFlag              = "--autostart"
	defaultWindowFallbackDelay = 5 * time.Second
	windowStateSaveDelay       = 300 * time.Millisecond

	defaultMainWidth  = 1280
	defaultMainHeight = 720
	defaultMainMinW   = 640
	defaultMainMinH   = 480

	chatDefaultWidth  = 1280
	chatDefaultHeight = 720
	chatMinWidth      = 480
	chatMinHeight     = 560
)

// MainWindowOptions carries the launcher's main-window construction options.
type MainWindowOptions struct {
	Title          string
	Width          int
	Height         int
	MinWidth       int
	MinHeight      int
	Frameless      bool
	BackgroundType application.BackgroundType
	Windows        application.WindowsWindow
	URL            string
}

// WindowServiceOptions configures the window lifecycle service.
type WindowServiceOptions struct {
	Store         *windowstate.Store
	Cleanup       func()
	MainWindow    MainWindowOptions
	Args          []string
	FallbackDelay time.Duration
}

// WindowService exposes main/chat window lifecycle operations and quit.
type WindowService struct {
	process *process.ProcessManager
	store   *windowstate.Store
	cleanup func()

	mainOptions   MainWindowOptions
	args          []string
	fallbackDelay time.Duration

	targetMu sync.Mutex
	target   string

	startupMu      sync.Mutex
	startupHidden  bool
	frontendReady  bool
	startupHandled bool
	showRequested  bool
	fallbackTimer  *time.Timer

	quitting     atomic.Bool
	shutdownOnce sync.Once
	quitOnce     sync.Once

	geometryMu      sync.Mutex
	pendingGeometry map[string]windowstate.State
	saveTimers      map[string]*time.Timer
}

// NewWindowService creates the window lifecycle service.
func NewWindowService(manager *process.ProcessManager, options ...WindowServiceOptions) *WindowService {
	opts := WindowServiceOptions{
		Store: windowstate.NewStore(),
		MainWindow: MainWindowOptions{
			Title:          "AstrBot Go",
			Width:          defaultMainWidth,
			Height:         defaultMainHeight,
			MinWidth:       defaultMainMinW,
			MinHeight:      defaultMainMinH,
			Frameless:      true,
			BackgroundType: application.BackgroundTypeTranslucent,
			Windows: application.WindowsWindow{
				BackdropType:               application.Auto,
				WebView2CompositionHosting: true,
				NonClientRegionSupport:     true,
			},
			URL: "/",
		},
		FallbackDelay: defaultWindowFallbackDelay,
	}
	if len(options) > 0 {
		opts = options[0]
		if opts.Store == nil {
			opts.Store = windowstate.NewStore()
		}
		if opts.FallbackDelay == 0 {
			opts.FallbackDelay = defaultWindowFallbackDelay
		}
	}
	if opts.Args == nil {
		opts.Args = os.Args[1:]
	}
	opts.MainWindow = normalizeMainWindowOptions(opts.MainWindow)
	return &WindowService{
		process:         manager,
		store:           opts.Store,
		cleanup:         opts.Cleanup,
		mainOptions:     opts.MainWindow,
		args:            opts.Args,
		fallbackDelay:   opts.FallbackDelay,
		pendingGeometry: map[string]windowstate.State{},
		saveTimers:      map[string]*time.Timer{},
	}
}

func normalizeMainWindowOptions(main MainWindowOptions) MainWindowOptions {
	if main.Title == "" {
		main.Title = "AstrBot Go"
	}
	if main.Width <= 0 {
		main.Width = defaultMainWidth
	}
	if main.Height <= 0 {
		main.Height = defaultMainHeight
	}
	if main.MinWidth <= 0 {
		main.MinWidth = defaultMainMinW
	}
	if main.MinHeight <= 0 {
		main.MinHeight = defaultMainMinH
	}
	if main.URL == "" {
		main.URL = "/"
	}
	return main
}

// ServiceStartup creates the hidden main window, wires startup reveal policy,
// and starts background instance restoration without blocking app startup.
func (s *WindowService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	app := application.Get()
	if app == nil {
		return apperr.Other("Application is not running")
	}
	s.loadStartupPolicy()
	if existing, ok := app.Window.GetByName(mainWindowName); !ok || existing == nil {
		s.createMainWindow(app)
	}
	if runtime.GOOS == "darwin" && app.Event != nil {
		app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
			if err := s.ShowMainWindow(); err != nil {
				slog.Warn("Failed to show the main window on reopen: " + err.Error())
			}
		})
	}
	s.startFallbackTimer()
	if ctx == nil {
		ctx = context.Background()
	}
	lifecycle.RestoreInstances(ctx, s.process)
	return nil
}

// ServiceShutdown persists window geometry, stops helper timers, and runs the
// process cleanup exactly once.
func (s *WindowService) ServiceShutdown() error {
	s.quitting.Store(true)
	s.startupMu.Lock()
	if s.fallbackTimer != nil {
		s.fallbackTimer.Stop()
		s.fallbackTimer = nil
	}
	s.startupMu.Unlock()
	s.stopStateTimers()
	s.shutdownOnce.Do(func() {
		s.saveAllWindowStates()
		if s.cleanup != nil {
			s.cleanup()
		} else if s.process != nil {
			s.process.Shutdown()
		}
	})
	return nil
}

func (s *WindowService) loadStartupPolicy() {
	hidden := false
	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Warn("Failed to load config for startup window policy: " + err.Error())
	} else if cfg.AutostartMinimizeToTray && containsArg(s.args, autostartFlag) {
		hidden = true
	}
	s.startupMu.Lock()
	s.startupHidden = hidden
	s.startupMu.Unlock()
}

func containsArg(args []string, target string) bool {
	for _, arg := range args {
		if arg == target {
			return true
		}
	}
	return false
}

func (s *WindowService) startFallbackTimer() {
	if s.fallbackDelay < 0 {
		return
	}
	delay := s.fallbackDelay
	if delay == 0 {
		delay = defaultWindowFallbackDelay
	}
	s.startupMu.Lock()
	if s.fallbackTimer != nil {
		s.fallbackTimer.Stop()
	}
	s.fallbackTimer = time.AfterFunc(delay, s.fallbackReveal)
	s.startupMu.Unlock()
}

func (s *WindowService) fallbackReveal() {
	s.startupMu.Lock()
	handled := s.startupHandled || s.frontendReady
	hidden := s.startupHidden && !s.showRequested
	s.startupMu.Unlock()
	if handled || hidden || s.quitting.Load() {
		return
	}
	slog.Warn(fmt.Sprintf("Frontend did not signal readiness within %s; showing the main window", s.fallbackDelay))
	app := application.Get()
	if app == nil {
		return
	}
	window, ok := app.Window.GetByName(mainWindowName)
	if !ok || window == nil {
		window = s.createMainWindow(app)
	}
	s.showWindowWithGeometry(mainWindowName, window)
	s.startupMu.Lock()
	s.startupHandled = true
	s.frontendReady = true
	s.startupMu.Unlock()
}

// NotifyMainWindowReady is called by the frontend after its first paint. It
// reveals the main window unless the launch was an autostart hidden launch.
func (s *WindowService) NotifyMainWindowReady() error {
	s.startupMu.Lock()
	s.frontendReady = true
	s.startupHandled = true
	hidden := s.startupHidden && !s.showRequested
	s.startupMu.Unlock()
	if hidden || s.quitting.Load() {
		return nil
	}
	app := application.Get()
	if app == nil {
		return apperr.Other("Application is not running")
	}
	window, ok := app.Window.GetByName(mainWindowName)
	if !ok || window == nil {
		window = s.createMainWindow(app)
	}
	s.showWindowWithGeometry(mainWindowName, window)
	return nil
}

// ShowMainWindow reveals and focuses the main launcher window. It represents
// an explicit user gesture, so it overrides an autostart hidden startup policy.
func (s *WindowService) ShowMainWindow() error {
	app := application.Get()
	if app == nil {
		return apperr.Other("Application is not running")
	}
	if s.quitting.Load() {
		return nil
	}
	s.startupMu.Lock()
	s.showRequested = true
	s.startupHandled = true
	s.startupMu.Unlock()
	window, ok := app.Window.GetByName(mainWindowName)
	if !ok || window == nil {
		window = s.createMainWindow(app)
	}
	s.showWindowWithGeometry(mainWindowName, window)
	return nil
}

// QuitApp stops managed instances and exits the application.
func (s *WindowService) QuitApp() {
	s.quitOnce.Do(func() {
		_ = s.ServiceShutdown()
		if app := application.Get(); app != nil {
			app.Quit()
		}
	})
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
	if !ok || window == nil {
		window = s.createChatWindow(app)
		s.showWindowWithGeometry(chatWindowName, window)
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

// SetWindowTheme applies the native window theme to the invoking window when
// Wails supplies it, falling back to the main window for direct calls.
func (s *WindowService) SetWindowTheme(ctx context.Context, dark bool) error {
	var window application.Window
	if ctx != nil {
		if candidate, ok := ctx.Value(application.WindowKey).(application.Window); ok {
			window = candidate
		}
	}
	if window == nil {
		app := application.Get()
		if app == nil {
			return nil
		}
		if main, ok := app.Window.GetByName(mainWindowName); ok {
			window = main
		}
	}
	if window == nil {
		return nil
	}
	return applyNativeWindowTheme(window, dark)
}

func (s *WindowService) createMainWindow(app *application.App) application.Window {
	main := s.mainOptions
	opts := application.WebviewWindowOptions{
		Name:           mainWindowName,
		Title:          main.Title,
		Width:          main.Width,
		Height:         main.Height,
		MinWidth:       main.MinWidth,
		MinHeight:      main.MinHeight,
		Frameless:      main.Frameless,
		BackgroundType: main.BackgroundType,
		Windows:        main.Windows,
		URL:            main.URL,
		// The window stays hidden until the frontend signals first paint or an
		// explicit user action reveals it; autostart launches stay hidden.
		Hidden: true,
	}
	if state, ok := s.loadWindowState(mainWindowName); ok {
		validated, _ := s.validateWindowState(mainWindowName, state, appScreens(app))
		opts.Width, opts.Height = validated.Width, validated.Height
		s.setPendingGeometry(mainWindowName, state)
	}
	window := app.Window.NewWithOptions(opts)
	s.attachWindowHooks(mainWindowName, window)
	return window
}

func (s *WindowService) createChatWindow(app *application.App) application.Window {
	opts := application.WebviewWindowOptions{
		Name:            chatWindowName,
		Title:           "AstrBot Chat",
		Width:           chatDefaultWidth,
		Height:          chatDefaultHeight,
		MinWidth:        chatMinWidth,
		MinHeight:       chatMinHeight,
		URL:             "/#/chat",
		Frameless:       runtime.GOOS != "darwin",
		InitialPosition: application.WindowCentered,
		Hidden:          true,
		Windows: application.WindowsWindow{
			WebView2CompositionHosting: runtime.GOOS == "windows",
			NonClientRegionSupport:     runtime.GOOS == "windows",
		},
	}
	if state, ok := s.loadWindowState(chatWindowName); ok {
		validated, _ := s.validateWindowState(chatWindowName, state, appScreens(app))
		opts.Width, opts.Height = validated.Width, validated.Height
		s.setPendingGeometry(chatWindowName, state)
	}
	window := app.Window.NewWithOptions(opts)
	s.attachWindowHooks(chatWindowName, window)
	return window
}

func (s *WindowService) showWindowWithGeometry(label string, window application.Window) {
	if window == nil {
		return
	}
	applied := s.applyPendingGeometry(label, window)
	window.Show()
	window.UnMinimise()
	window.Focus()
	if !applied {
		// Show() may have created the native window; retry the deferred geometry.
		s.applyPendingGeometry(label, window)
	}
}

func (s *WindowService) setPendingGeometry(label string, state windowstate.State) {
	s.geometryMu.Lock()
	s.pendingGeometry[label] = state
	s.geometryMu.Unlock()
}

func (s *WindowService) applyPendingGeometry(label string, window application.Window) bool {
	if window == nil {
		return true
	}
	s.geometryMu.Lock()
	state, pending := s.pendingGeometry[label]
	if pending {
		delete(s.pendingGeometry, label)
	}
	s.geometryMu.Unlock()
	if !pending {
		return true
	}
	if window.NativeWindow() == nil {
		s.geometryMu.Lock()
		s.pendingGeometry[label] = state
		s.geometryMu.Unlock()
		return false
	}
	app := application.Get()
	validated, positionValid := s.validateWindowState(label, state, appScreens(app))
	if positionValid {
		window.SetBounds(application.Rect{
			X:      validated.X,
			Y:      validated.Y,
			Width:  validated.Width,
			Height: validated.Height,
		})
	} else {
		window.SetSize(validated.Width, validated.Height)
	}
	if validated.Fullscreen {
		window.Fullscreen()
	} else if validated.Maximized {
		window.Maximise()
	}
	return true
}

func (s *WindowService) attachWindowHooks(label string, window application.Window) {
	if window == nil {
		return
	}
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if label == mainWindowName {
			s.handleMainWindowClosing(window, event)
			return
		}
		if !s.quitting.Load() {
			s.saveWindowState(label, window)
		}
	})
	geometryEvents := []events.WindowEventType{
		events.Common.WindowDidMove,
		events.Common.WindowDidResize,
		events.Common.WindowMaximise,
		events.Common.WindowUnMaximise,
		events.Common.WindowFullscreen,
		events.Common.WindowUnFullscreen,
		events.Common.WindowRestore,
	}
	for _, eventType := range geometryEvents {
		window.OnWindowEvent(eventType, func(*application.WindowEvent) {
			if s.quitting.Load() {
				return
			}
			s.scheduleWindowStateSave(label, window)
		})
	}
	window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		if s.quitting.Load() {
			return
		}
		// Covers show paths outside WindowService (for example a tray action
		// showing the main window directly).
		s.applyPendingGeometry(label, window)
	})
}

func (s *WindowService) handleMainWindowClosing(window application.Window, event *application.WindowEvent) {
	if s.quitting.Load() {
		return
	}
	closeToTray := true
	cfg, err := config.LoadConfig()
	if err != nil {
		slog.Warn("Failed to load config for close behavior, defaulting to tray: " + err.Error())
	} else {
		closeToTray = cfg.CloseToTray
	}
	if closeToTray {
		if event != nil {
			event.Cancel()
		}
		s.saveWindowState(mainWindowName, window)
		window.Hide()
		return
	}
	s.saveWindowState(mainWindowName, window)
	if runtime.GOOS == "darwin" {
		// macOS keeps the process alive after closing the main window; the
		// dock icon or single-instance activation recreates it on demand.
		return
	}
	if event != nil {
		event.Cancel()
	}
	s.QuitApp()
}

func (s *WindowService) scheduleWindowStateSave(label string, window application.Window) {
	s.geometryMu.Lock()
	if timer := s.saveTimers[label]; timer != nil {
		timer.Stop()
	}
	s.saveTimers[label] = time.AfterFunc(windowStateSaveDelay, func() {
		s.geometryMu.Lock()
		delete(s.saveTimers, label)
		s.geometryMu.Unlock()
		if s.quitting.Load() {
			return
		}
		app := application.Get()
		if app == nil {
			return
		}
		current, ok := app.Window.GetByName(label)
		if !ok || current == nil || current.ID() != window.ID() {
			return
		}
		s.saveWindowState(label, current)
	})
	s.geometryMu.Unlock()
}

func (s *WindowService) stopStateTimers() {
	s.geometryMu.Lock()
	for label, timer := range s.saveTimers {
		if timer != nil {
			timer.Stop()
		}
		delete(s.saveTimers, label)
	}
	s.geometryMu.Unlock()
}

func (s *WindowService) saveAllWindowStates() {
	app := application.Get()
	if app == nil {
		return
	}
	for _, label := range []string{mainWindowName, chatWindowName} {
		if window, ok := app.Window.GetByName(label); ok && window != nil {
			s.saveWindowState(label, window)
		}
	}
}

func (s *WindowService) saveWindowState(label string, window application.Window) {
	if s.store == nil || window == nil {
		return
	}
	s.geometryMu.Lock()
	_, pending := s.pendingGeometry[label]
	s.geometryMu.Unlock()
	if pending {
		// The restored geometry has not been applied yet, so the hidden window
		// still holds its creation defaults; keep the persisted state intact.
		return
	}
	state, ok := s.captureWindowState(label, window)
	if !ok {
		return
	}
	if err := s.store.Save(label, state); err != nil {
		slog.Warn("Failed to save window state for " + label + ": " + err.Error())
	}
}

func (s *WindowService) captureWindowState(label string, window application.Window) (windowstate.State, bool) {
	if window == nil {
		return windowstate.State{}, false
	}
	minimized := window.IsMinimised()
	maximized := window.IsMaximised()
	fullscreen := window.IsFullscreen()
	existing, hasExisting := s.loadWindowState(label)
	state := existing
	if !hasExisting {
		constraints := s.constraintsFor(label)
		state.Width = constraints.DefaultWidth
		state.Height = constraints.DefaultHeight
	}
	if !minimized && !maximized && !fullscreen {
		width, height := window.Size()
		x, y := window.Position()
		if width <= 0 || height <= 0 {
			return windowstate.State{}, false
		}
		state.Width, state.Height = width, height
		state.X, state.Y = x, y
		state.Maximized = false
		state.Fullscreen = false
		return state, true
	}
	if minimized {
		if !hasExisting {
			width, height := window.Size()
			x, y := window.Position()
			if width <= 0 || height <= 0 {
				return windowstate.State{}, false
			}
			state.Width, state.Height = width, height
			state.X, state.Y = x, y
		}
		return state, true
	}
	if !hasExisting || state.Width <= 0 || state.Height <= 0 {
		constraints := s.constraintsFor(label)
		state.Width, state.Height = constraints.DefaultWidth, constraints.DefaultHeight
		x, y := window.Position()
		state.X, state.Y = x, y
	}
	state.Maximized = maximized
	state.Fullscreen = fullscreen
	return state, true
}

func (s *WindowService) constraintsFor(label string) windowstate.Constraints {
	if label == chatWindowName {
		return windowstate.Constraints{
			MinWidth:      chatMinWidth,
			MinHeight:     chatMinHeight,
			DefaultWidth:  chatDefaultWidth,
			DefaultHeight: chatDefaultHeight,
		}
	}
	return windowstate.Constraints{
		MinWidth:      s.mainOptions.MinWidth,
		MinHeight:     s.mainOptions.MinHeight,
		DefaultWidth:  s.mainOptions.Width,
		DefaultHeight: s.mainOptions.Height,
	}
}

func (s *WindowService) validateWindowState(label string, state windowstate.State, screens []*application.Screen) (windowstate.State, bool) {
	return windowstate.Validate(state, s.constraintsFor(label), screenBounds(screens))
}

func (s *WindowService) loadWindowState(label string) (windowstate.State, bool) {
	if s.store == nil {
		return windowstate.State{}, false
	}
	states, err := s.store.Load()
	if err != nil {
		slog.Warn("Failed to load window state: " + err.Error())
		return windowstate.State{}, false
	}
	state, ok := states[label]
	return state, ok
}

func appScreens(app *application.App) []*application.Screen {
	if app == nil || app.Screen == nil {
		return nil
	}
	return app.Screen.GetAll()
}

func screenBounds(screens []*application.Screen) []windowstate.Bounds {
	bounds := make([]windowstate.Bounds, 0, len(screens))
	for _, screen := range screens {
		if screen == nil {
			continue
		}
		rect := screen.Bounds
		if rect.Width <= 0 || rect.Height <= 0 {
			rect = screen.WorkArea
		}
		bounds = append(bounds, windowstate.Bounds{
			X:      rect.X,
			Y:      rect.Y,
			Width:  rect.Width,
			Height: rect.Height,
		})
	}
	return bounds
}
