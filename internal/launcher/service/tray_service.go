package service

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

const trayPanelWindowName = "tray-panel"

type trayLabels struct {
	show, settings, chat, quit, noInstances, instancesFmt, statusFmt string
	state                                                            func(string) string
	start, restart, openWebui, busy                                  string
}

func currentTrayLabels() trayLabels {
	lang := config.LanguageSystem
	if cfg, err := config.LoadConfig(); err == nil {
		lang = cfg.LanguagePreference
	}
	zh := lang == config.LanguageZhCN
	if zh {
		return trayLabels{
			show: "显示窗口", settings: "打开设置", chat: "打开聊天", quit: "退出",
			noInstances: "暂无实例", instancesFmt: "实例（%d）", statusFmt: "%d 个运行中 · 共 %d 个实例",
			state: func(s string) string {
				switch s {
				case "running":
					return "运行中"
				case "starting":
					return "启动中"
				case "stopping":
					return "停止中"
				default:
					return "已停止"
				}
			},
			start: "启动", restart: "重启", openWebui: "打开 WebUI", busy: "处理中",
		}
	}
	return trayLabels{
		show: "Show Window", settings: "Open Settings", chat: "Open Chat", quit: "Quit",
		noInstances: "No instances", instancesFmt: "Instances (%d)", statusFmt: "%d running · %d total",
		state: func(s string) string {
			switch s {
			case "running":
				return "Running"
			case "starting":
				return "Starting"
			case "stopping":
				return "Stopping"
			default:
				return "Stopped"
			}
		},
		start: "Start", restart: "Restart", openWebui: "Open WebUI", busy: "Busy",
	}
}

// TrayService owns the native tray icon/menu and the tray panel window.
type TrayService struct {
	process   *process.ProcessManager
	instances *InstanceService
	windows   *WindowService

	mu            sync.Mutex
	tray          *application.SystemTray
	panel         application.Window
	panelVisible  bool
	panelReady    bool
	pendingShow   bool
	panelHeight   float64
	instancesData []instance.InstanceStatus
	style         config.TrayStyle
	icons         map[int][]byte
}

func NewTrayService(pm *process.ProcessManager, instances *InstanceService, windows *WindowService) *TrayService {
	return &TrayService{
		process:     pm,
		instances:   instances,
		windows:     windows,
		panelHeight: 360,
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
	tray := app.SystemTray.New()
	s.tray = tray
	s.mu.Unlock()

	tray.OnClick(func() { s.togglePanelOrShow() })
	tray.OnRightClick(func() {
		if tray != nil {
			tray.ShowMenu()
		}
	})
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
	s.mu.Lock()
	s.instancesData = append([]instance.InstanceStatus(nil), instances...)
	style := s.loadStyleLocked()
	s.style = style
	tray := s.tray
	s.mu.Unlock()
	if tray == nil {
		return
	}
	s.rebuildMenu(tray, instances)
	running := 0
	for _, item := range instances {
		if item.State == "running" {
			running++
		}
	}
	tray.SetIcon(s.iconFor(running))
	labels := currentTrayLabels()
	total := len(instances)
	tray.SetTooltip(fmt.Sprintf("AstrBot Go · "+labels.statusFmt, running, total))
}

func (s *TrayService) rebuildMenu(tray *application.SystemTray, instances []instance.InstanceStatus) {
	labels := currentTrayLabels()
	menu := application.NewMenu()
	show := menu.Add(labels.show)
	show.OnClick(func(*application.Context) { s.showMain() })
	settings := menu.Add(labels.settings)
	settings.OnClick(func(*application.Context) { s.openMainAction(map[string]any{"kind": "settings"}) })
	chat := menu.Add(labels.chat)
	chat.OnClick(func(*application.Context) { s.openChat("") })
	menu.AddSeparator()
	instancesMenu := menu.AddSubmenu(fmt.Sprintf(labels.instancesFmt, len(instances)))
	if len(instances) == 0 {
		none := instancesMenu.Add(labels.noInstances)
		none.SetEnabled(false)
	} else {
		for _, item := range instances {
			title := fmt.Sprintf("%s · %s · :%d", item.Name, labels.state(item.State), item.Port)
			sub := instancesMenu.AddSubmenu(title)
			id := item.ID
			chatItem := sub.Add(labels.chat)
			chatItem.OnClick(func(*application.Context) { s.openChat(id) })
			switch item.State {
			case "running":
				openItem := sub.Add(labels.openWebui)
				openItem.OnClick(func(*application.Context) { s.openMainAction(map[string]any{"kind": "instance", "instanceId": id}) })
				restartItem := sub.Add(labels.restart)
				restartItem.OnClick(func(*application.Context) { go s.runAction(id, true) })
			case "stopped":
				startItem := sub.Add(labels.start)
				startItem.OnClick(func(*application.Context) { go s.runAction(id, false) })
			default:
				busy := sub.Add(labels.busy)
				busy.SetEnabled(false)
			}
		}
	}
	menu.AddSeparator()
	quit := menu.Add(labels.quit)
	quit.OnClick(func(*application.Context) { s.quit() })
	tray.SetMenu(menu)
}

func (s *TrayService) showMain() {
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

func (s *TrayService) togglePanelOrShow() {
	s.mu.Lock()
	style := s.style
	visible := s.panelVisible
	s.mu.Unlock()
	if !s.effectivePanelStyle(style) {
		s.showMain()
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
	s.mu.Lock()
	if data, ok := s.icons[running]; ok {
		s.mu.Unlock()
		return data
	}
	s.mu.Unlock()
	data := composeTrayIcon(running)
	s.mu.Lock()
	s.icons[running] = data
	s.mu.Unlock()
	return data
}

var tinyGlyphs = map[rune][5]string{
	'0': {"111", "101", "101", "101", "111"},
	'1': {"010", "110", "010", "010", "111"},
	'2': {"111", "001", "111", "100", "111"},
	'3': {"111", "001", "111", "001", "111"},
	'4': {"101", "101", "111", "001", "001"},
	'5': {"111", "100", "111", "001", "111"},
	'6': {"111", "100", "111", "101", "111"},
	'7': {"111", "001", "010", "010", "010"},
	'8': {"111", "101", "111", "101", "111"},
	'9': {"111", "101", "111", "001", "111"},
	'+': {"000", "010", "111", "010", "000"},
}

func composeTrayIcon(running int) []byte {
	const size = 32
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	base := color.RGBA{A: 255, R: 0x2f, G: 0x6f, B: 0xed}
	badge := color.RGBA{A: 255, R: 0x00, G: 0xa8, B: 0x50}
	white := color.RGBA{A: 255, R: 255, G: 255, B: 255}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := x-16, y-16
			if dx*dx+dy*dy <= 15*15 {
				img.SetRGBA(x, y, base)
			}
		}
	}
	if running > 0 {
		for y := 16; y < 32; y++ {
			for x := 16; x < 32; x++ {
				dx, dy := x-24, y-24
				if dx*dx+dy*dy <= 8*8 {
					img.SetRGBA(x, y, badge)
				}
			}
		}
		label := "9"
		if running > 9 {
			label = "+"
		} else {
			label = string(rune('0' + running))
		}
		glyph := tinyGlyphs[rune(label[0])]
		for row, line := range glyph {
			for col, bit := range line {
				if bit == '1' {
					px := 24 - 4 + col*2
					py := 24 - 4 + row*2
					img.SetRGBA(px, py, white)
					img.SetRGBA(px+1, py, white)
					img.SetRGBA(px, py+1, white)
					img.SetRGBA(px+1, py+1, white)
				}
			}
		}
	} else {
		for y := 9; y <= 23; y++ {
			for x := 9; x <= 23; x++ {
				img.SetRGBA(x, y, white)
			}
		}
		for y := 12; y <= 20; y++ {
			for x := 12; x <= 20; x++ {
				img.SetRGBA(x, y, base)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		slog.Warn("Failed to encode tray icon: " + err.Error())
		return nil
	}
	return buf.Bytes()
}
