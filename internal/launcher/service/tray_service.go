package service

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	buildassets "github.com/mantoujun12/AstrBot-Go/build"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

const trayPanelWindowName = "tray-panel"

// TrayService owns the native tray icon/menu and the tray panel window.
type TrayService struct {
	process   *process.ProcessManager
	instances *InstanceService
	windows   *WindowService

	mu               sync.Mutex
	menuMu           sync.Mutex
	tray             *application.SystemTray
	panel            application.Window
	panelVisible     bool
	panelReady       bool
	pendingShow      bool
	panelHeight      float64
	instancesData    []instance.InstanceStatus
	style            config.TrayStyle
	panelStyleActive bool
	menuAttached     bool
	locale           i18n.Locale
	icons            map[int][]byte
}

func NewTrayService(pm *process.ProcessManager, instances *InstanceService, windows *WindowService) *TrayService {
	return &TrayService{
		process:     pm,
		instances:   instances,
		windows:     windows,
		panelHeight: 360,
		locale:      i18n.Current(),
		icons:       make(map[int][]byte),
	}
}

func (s *TrayService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	app := application.Get()
	if app == nil {
		return nil
	}
	s.mu.Lock()
	s.style = s.loadStyleLocked()
	s.locale = i18n.Current()
	tray := app.SystemTray.New()
	s.tray = tray
	s.mu.Unlock()

	tray.OnClick(func() { s.showMain() })
	tray.OnRightClick(func() { s.handleRightClick() })
	if app.Event != nil {
		app.Event.On(PreferencesChangedEventName, func(*application.CustomEvent) {
			s.refreshLocalization()
		})
	}
	s.SyncFromInstances(s.loadInstances())
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			s.SyncFromInstances(s.loadInstances())
		}
	}()
	return nil
}

func (s *TrayService) loadStyleLocked() config.TrayStyle {
	if cfg, err := config.LoadConfig(); err == nil && cfg.TrayStyle == config.TrayStyleNativeMenu {
		return config.TrayStyleNativeMenu
	}
	return config.TrayStylePanel
}

func (s *TrayService) effectivePanelStyle(style config.TrayStyle) bool {
	return runtime.GOOS != "linux" && style == config.TrayStylePanel
}

func (s *TrayService) loadInstances() []instance.InstanceStatus {
	manifest, err := config.LoadManifest()
	if err != nil {
		return []instance.InstanceStatus{}
	}
	return instance.ListInstances(s.process, &manifest)
}

func (s *TrayService) SyncFromInstances(instances []instance.InstanceStatus) {
	locale := i18n.Current()
	s.mu.Lock()
	s.instancesData = append([]instance.InstanceStatus(nil), instances...)
	style := s.loadStyleLocked()
	s.style = style
	s.locale = locale
	previousPanelStyle := s.panelStyleActive
	panelStyle := s.effectivePanelStyle(style)
	s.panelStyleActive = panelStyle
	tray := s.tray
	s.mu.Unlock()
	if tray == nil {
		return
	}

	s.menuMu.Lock()
	if panelStyle {
		if s.menuAttached {
			tray.SetMenu(nil)
			s.menuAttached = false
		}
	} else {
		s.rebuildMenu(tray, instances, locale)
		s.menuAttached = true
	}
	s.menuMu.Unlock()

	if previousPanelStyle && !panelStyle {
		if s.HidePanelOnly() {
			events.Emit("tray-panel-hidden", nil)
		}
	}

	running := 0
	for _, item := range instances {
		if item.State == "running" {
			running++
		}
	}
	tray.SetIcon(s.iconFor(running))
	total := len(instances)
	tray.SetTooltip("AstrBot Go · " + locale.TrayStatus(running, total))
}

func (s *TrayService) refreshLocalization() {
	locale := i18n.Current()
	s.mu.Lock()
	previous := s.locale
	tray := s.tray
	s.mu.Unlock()
	if tray == nil || locale == previous {
		return
	}
	s.SyncTray()
}

func formatTrayDuration(locale i18n.Locale, startedAtMs *int64) string {
	if startedAtMs == nil {
		return ""
	}
	elapsed := time.Now().UnixMilli() - *startedAtMs
	if elapsed < 0 {
		elapsed = 0
	}
	minutes := elapsed / 60_000
	if minutes < 1 {
		return locale.TrayDurationLessMinute()
	}
	hours := minutes / 60
	if hours == 0 {
		return locale.TrayDurationMinutes(int(minutes))
	}
	if minutes%60 == 0 {
		return locale.TrayDurationHours(int(hours))
	}
	return locale.TrayDurationHoursMinutes(int(hours), int(minutes%60))
}

func trayInstanceTitle(locale i18n.Locale, item instance.InstanceStatus) string {
	title := fmt.Sprintf("%s · %s · :%d", item.Name, locale.InstanceState(item.State), item.Port)
	if duration := formatTrayDuration(locale, item.StartedAtMs); duration != "" {
		title += " · " + duration
	}
	return title
}

func (s *TrayService) rebuildMenu(tray *application.SystemTray, instances []instance.InstanceStatus, locale i18n.Locale) {
	menu := application.NewMenu()
	show := menu.Add(locale.TrayShow())
	show.OnClick(func(*application.Context) { s.showMain() })
	settings := menu.Add(locale.TraySettings())
	settings.OnClick(func(*application.Context) { s.openMainAction(map[string]any{"kind": "settings"}) })
	chat := menu.Add(locale.TrayChat())
	chat.OnClick(func(*application.Context) { s.openChat("") })
	menu.AddSeparator()
	instancesMenu := menu.AddSubmenu(locale.TrayInstances(len(instances)))
	if len(instances) == 0 {
		none := instancesMenu.Add(locale.TrayNoInstances())
		none.SetEnabled(false)
	} else {
		for _, item := range instances {
			sub := instancesMenu.AddSubmenu(trayInstanceTitle(locale, item))
			id := item.ID
			chatItem := sub.Add(locale.TrayChat())
			chatItem.OnClick(func(*application.Context) { s.openChat(id) })
			switch item.State {
			case "running":
				openItem := sub.Add(locale.TrayOpenWebUI())
				openItem.OnClick(func(*application.Context) { s.openMainAction(map[string]any{"kind": "instance", "instanceId": id}) })
				restartItem := sub.Add(locale.TrayRestart())
				restartItem.OnClick(func(*application.Context) { go s.runAction(id, true) })
			case "stopped":
				startItem := sub.Add(locale.TrayStart())
				startItem.OnClick(func(*application.Context) { go s.runAction(id, false) })
			default:
				busy := sub.Add(locale.InstanceState(item.State))
				busy.SetEnabled(false)
			}
		}
	}
	menu.AddSeparator()
	quit := menu.Add(locale.TrayQuit())
	quit.OnClick(func(*application.Context) { s.quit() })
	tray.SetMenu(menu)
}

func (s *TrayService) showMain() {
	if visible := s.HidePanelOnly(); visible {
		events.Emit("tray-panel-hidden", nil)
	}
	if s.windows != nil {
		_ = s.windows.ShowMainWindow()
	}
}

func (s *TrayService) quit() {
	if s.windows != nil {
		s.windows.QuitApp()
	}
}

func (s *TrayService) openMainAction(action map[string]any) {
	app := application.Get()
	if app != nil {
		if window, ok := app.Window.GetByName("main"); ok {
			window.EmitEvent("tray-panel-action", action)
			window.Show()
			window.Focus()
		}
	}
	if panelVisible := s.HidePanelOnly(); panelVisible {
		events.Emit("tray-panel-hidden", nil)
	}
}

func (s *TrayService) openChat(instanceID string) {
	if s.windows != nil {
		var target *string
		if instanceID != "" {
			id := instanceID
			target = &id
		}
		_ = s.windows.OpenChatWindow(target)
	}
	s.HidePanelOnly()
}

func (s *TrayService) runAction(instanceID string, restart bool) {
	var err error
	if restart {
		_, err = s.instances.RestartInstance(instanceID)
	} else {
		_, err = s.instances.StartInstance(instanceID)
	}
	if err != nil {
		slog.Warn("Tray menu instance action failed: " + err.Error())
	}
}

func (s *TrayService) handleRightClick() {
	s.mu.Lock()
	style := s.style
	tray := s.tray
	s.mu.Unlock()
	if s.effectivePanelStyle(style) {
		s.togglePanel()
		return
	}
	if tray != nil {
		tray.ShowMenu()
	}
}

func (s *TrayService) togglePanel() {
	s.mu.Lock()
	style := s.style
	visible := s.panelVisible
	s.mu.Unlock()
	if !s.effectivePanelStyle(style) {
		return
	}
	if visible {
		s.HidePanelOnly()
		return
	}
	s.showPanel()
}

func (s *TrayService) ensurePanelLocked() {
	if s.panel != nil {
		return
	}
	app := application.Get()
	if app == nil {
		return
	}
	height := int(s.panelHeight)
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            trayPanelWindowName,
		Title:           "AstrBot",
		Width:           360,
		Height:          height,
		MinWidth:        300,
		MinHeight:       180,
		MaxWidth:        420,
		MaxHeight:       900,
		Frameless:       true,
		AlwaysOnTop:     true,
		Hidden:          true,
		HideOnFocusLost: true,
		InitialPosition: application.WindowCentered,
		URL:             "/#/tray-panel",
	})
	s.panel = window
}

func (s *TrayService) showPanel() {
	s.mu.Lock()
	s.ensurePanelLocked()
	panel := s.panel
	tray := s.tray
	ready := s.panelReady
	if !ready {
		s.pendingShow = true
		s.mu.Unlock()
		return
	}
	height := int(s.panelHeight)
	s.mu.Unlock()
	if panel == nil {
		return
	}
	panel.SetSize(360, height)
	if tray != nil {
		if err := tray.PositionWindow(panel, 8); err != nil {
			slog.Warn("Failed to position tray panel: " + err.Error())
		}
	}
	panel.Show()
	panel.Focus()
	s.mu.Lock()
	s.panelVisible = true
	s.mu.Unlock()
}

func (s *TrayService) HidePanelOnly() bool {
	s.mu.Lock()
	panel := s.panel
	wasVisible := s.panelVisible
	s.panelVisible = false
	s.mu.Unlock()
	if panel != nil {
		panel.Hide()
	}
	return wasVisible
}

// SetTrayPanelHeight resizes the tray panel and repositions it beside the tray.
func (s *TrayService) SetTrayPanelHeight(height float64) {
	if height < 120 {
		height = 120
	}
	if height > 1200 {
		height = 1200
	}
	s.mu.Lock()
	s.panelHeight = height
	panel := s.panel
	visible := s.panelVisible
	tray := s.tray
	s.mu.Unlock()
	if panel != nil {
		panel.SetSize(360, int(height))
		if visible && tray != nil {
			_ = tray.PositionWindow(panel, 8)
		}
	}
}

// HideTrayPanel hides the tray panel without showing the main window.
func (s *TrayService) HideTrayPanel() {
	s.HidePanelOnly()
}

// NotifyTrayPanelReady marks the panel page ready and replays a queued toggle.
func (s *TrayService) NotifyTrayPanelReady() {
	s.mu.Lock()
	s.panelReady = true
	pending := s.pendingShow
	s.pendingShow = false
	s.mu.Unlock()
	if pending {
		s.showPanel()
	} else if panel := s.panel; panel != nil && s.panelVisible {
		events.Emit("tray-panel-shown", nil)
	}
}

// SendTrayPanelAction forwards a panel navigation action to the main window.
func (s *TrayService) SendTrayPanelAction(action map[string]any) {
	s.openMainAction(action)
}

// SyncTray refreshes tray icon/menu/tooltip from current config and instances.
func (s *TrayService) SyncTray() {
	s.SyncFromInstances(s.loadInstances())
}

func (s *TrayService) iconFor(running int) []byte {
	key := normalizeTrayRunning(running)
	s.mu.Lock()
	if data, ok := s.icons[key]; ok {
		s.mu.Unlock()
		return data
	}
	s.mu.Unlock()
	data, err := composeTrayIcon(buildassets.AppIconPNG, key)
	if err != nil {
		slog.Warn("Failed to compose tray icon: " + err.Error())
		data = buildassets.AppIconPNG
	}
	s.mu.Lock()
	s.icons[key] = data
	s.mu.Unlock()
	return data
}
