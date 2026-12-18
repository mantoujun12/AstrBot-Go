package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	wailsevents "github.com/wailsapp/wails/v3/pkg/events"

	buildassets "github.com/mantoujun12/AstrBot-Go/build"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/config"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/events"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/i18n"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/instance"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
)

const (
	trayPanelWindowName = "tray-panel"
	// trayPanelWidth includes the transparent frame padding around the card.
	trayPanelWidth         = 372
	trayPanelMinHeight     = 160
	trayPanelMaxHeight     = 600
	trayPanelDefaultHeight = 320
	trayPanelGap           = 8
	trayPanelMargin        = 8
	trayPanelReopenGuard   = 300 * time.Millisecond
)

// Test seams for the tray panel height record.
var (
	loadTrayConfig        = config.LoadConfig
	saveTrayPanelHeightFn = persistTrayPanelHeightConfig
)

func persistTrayPanelHeightConfig(height float64) error {
	return config.WithConfigMut(func(cfg *config.AppConfig) error {
		value := height
		cfg.TrayPanelHeight = &value
		return nil
	})
}

func normalizeTrayPanelHeight(height float64) (int, bool) {
	if math.IsNaN(height) || math.IsInf(height, 0) {
		return 0, false
	}
	clamped := math.Min(math.Max(height, trayPanelMinHeight), trayPanelMaxHeight)
	return int(math.Round(clamped)), true
}

func trayPanelHeightOrDefault(height float64) int {
	rounded, ok := normalizeTrayPanelHeight(height)
	if !ok {
		return trayPanelDefaultHeight
	}
	return rounded
}

type trayPanelEdge int

const (
	trayPanelEdgeTop trayPanelEdge = iota
	trayPanelEdgeBottom
	trayPanelEdgeLeft
	trayPanelEdgeRight
)

// traySessionAnchor freezes the panel placement captured when the panel opens,
// so a later height report cannot follow a tray icon or work area that moved
// during the same visible session.
type traySessionAnchor struct {
	edge   trayPanelEdge
	x      int
	y      int
	width  int
	height int
	work   application.Rect
}

func trayPanelEdgeDistances(bounds, work application.Rect) [4]int {
	return [4]int{
		trayPanelEdgeTop:    bounds.Y - work.Y,
		trayPanelEdgeBottom: work.Y + work.Height - (bounds.Y + bounds.Height),
		trayPanelEdgeLeft:   bounds.X - work.X,
		trayPanelEdgeRight:  work.X + work.Width - (bounds.X + bounds.Width),
	}
}

func nearestTrayPanelEdge(bounds, work, screen application.Rect) trayPanelEdge {
	distances := trayPanelEdgeDistances(bounds, work)
	insets := trayPanelEdgeDistances(work, screen)
	edge := trayPanelEdgeTop
	for i := trayPanelEdgeBottom; i <= trayPanelEdgeRight; i++ {
		// Prefer edges with reserved space, even if an overflow icon is inside the work area.
		reserved, bestReserved := insets[i] > 0, insets[edge] > 0
		if (reserved && !bestReserved) || (reserved == bestReserved && distances[i] < distances[edge]) {
			edge = i
		}
	}
	return edge
}

func newTraySessionAnchor(x, y, width, height int, work application.Rect) traySessionAnchor {
	bounds := application.Rect{X: x, Y: y, Width: width, Height: height}
	return newTraySessionAnchorWithEdge(nearestTrayPanelEdge(bounds, work, work), x, y, width, height, work)
}

func newTraySessionAnchorWithEdge(edge trayPanelEdge, x, y, width, height int, work application.Rect) traySessionAnchor {
	return traySessionAnchor{
		edge:   edge,
		x:      x,
		y:      y,
		width:  width,
		height: height,
		work:   work,
	}
}

func clampTrayPanelPosition(x, y, width, height int, work application.Rect) (int, int) {
	if work.Width <= 0 || work.Height <= 0 {
		return x, y
	}
	margin := trayPanelMargin
	minX := work.X + margin
	maxX := work.X + work.Width - width - margin
	if maxX < minX {
		maxX = minX
	}
	if x < minX {
		x = minX
	}
	if x > maxX {
		x = maxX
	}
	minY := work.Y + margin
	maxY := work.Y + work.Height - height - margin
	if maxY < minY {
		maxY = minY
	}
	if y < minY {
		y = minY
	}
	if y > maxY {
		y = maxY
	}
	return x, y
}

func placeTrayPanelAtClick(click application.Point, work application.Rect, edge trayPanelEdge, height int) (int, int) {
	x := click.X - trayPanelWidth/2
	y := work.Y + work.Height - height - trayPanelGap
	switch edge {
	case trayPanelEdgeTop:
		y = work.Y + trayPanelGap
	case trayPanelEdgeLeft:
		x = work.X + trayPanelGap
		y = click.Y - height/2
	case trayPanelEdgeRight:
		x = work.X + work.Width - trayPanelWidth - trayPanelGap
		y = click.Y - height/2
	}
	return clampTrayPanelPosition(x, y, trayPanelWidth, height, work)
}

func placeTrayPanelAtIcon(icon application.Rect, work application.Rect, edge trayPanelEdge, height int) (int, int) {
	x := icon.X + icon.Width/2 - trayPanelWidth/2
	y := icon.Y - height - trayPanelGap
	switch edge {
	case trayPanelEdgeTop:
		y = icon.Y + icon.Height + trayPanelGap
	case trayPanelEdgeLeft:
		x = icon.X + icon.Width + trayPanelGap
		y = icon.Y + icon.Height/2 - height/2
	case trayPanelEdgeRight:
		x = icon.X - trayPanelWidth - trayPanelGap
		y = icon.Y + icon.Height/2 - height/2
	}
	return clampTrayPanelPosition(x, y, trayPanelWidth, height, work)
}

func (a traySessionAnchor) positionForHeight(height int) (int, int) {
	x := a.x
	y := a.y
	switch a.edge {
	case trayPanelEdgeBottom:
		y = a.y + a.height - height
	case trayPanelEdgeLeft, trayPanelEdgeRight:
		y = a.y + (a.height-height)/2
	}
	return clampTrayPanelPosition(x, y, a.width, height, a.work)
}

func positionTraySession(panel application.Window, height int, clickPoint *application.Point, clickRect *application.Rect) *traySessionAnchor {
	if panel == nil {
		return nil
	}
	screen, err := panel.GetScreen()
	if err != nil || screen == nil {
		return nil
	}
	work := screen.WorkArea
	var x, y int
	var edge trayPanelEdge
	switch {
	case clickRect != nil:
		edge = nearestTrayPanelEdge(*clickRect, work, screen.Bounds)
		x, y = placeTrayPanelAtIcon(*clickRect, work, edge, height)
	case clickPoint != nil:
		pointBounds := application.Rect{X: clickPoint.X, Y: clickPoint.Y}
		edge = nearestTrayPanelEdge(pointBounds, work, screen.Bounds)
		x, y = placeTrayPanelAtClick(*clickPoint, work, edge, height)
	default:
		x, y = panel.Position()
		anchor := newTraySessionAnchor(x, y, trayPanelWidth, height, work)
		return &anchor
	}
	panel.SetPosition(x, y)
	anchor := newTraySessionAnchorWithEdge(edge, x, y, trayPanelWidth, height, work)
	return &anchor
}

// TrayService owns the native tray icon/menu and the tray panel window.
type TrayService struct {
	process   *process.ProcessManager
	instances *InstanceService
	windows   *WindowService

	rightClickActive  atomic.Bool
	mu                sync.Mutex
	menuMu            sync.Mutex
	tray              *application.SystemTray
	panel             application.Window
	panelVisible      bool
	panelReady        bool
	pendingShow       bool
	panelHeight       int
	panelHeightLoaded bool
	sessionAnchor     *traySessionAnchor
	clickPoint        *application.Point
	clickRect         *application.Rect
	lastBlurHide      time.Time
	style             config.TrayStyle
	panelStyleActive  bool
	menuAttached      bool
	locale            i18n.Locale
	icons             map[int][]byte
}

func NewTrayService(pm *process.ProcessManager, instances *InstanceService, windows *WindowService) *TrayService {
	return &TrayService{
		process:     pm,
		instances:   instances,
		windows:     windows,
		panelHeight: trayPanelDefaultHeight,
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
	s.restorePanelHeightLocked()
	s.panelHeightLoaded = true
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
	s.syncFromInstances(s.loadInstances())
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			s.syncFromInstances(s.loadInstances())
		}
	}()
	return nil
}

func (s *TrayService) restorePanelHeightLocked() {
	if s.panelHeightLoaded {
		return
	}
	cfg, err := loadTrayConfig()
	if err != nil || cfg.TrayPanelHeight == nil {
		return
	}
	s.panelHeight = trayPanelHeightOrDefault(*cfg.TrayPanelHeight)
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

func (s *TrayService) syncFromInstances(instances []instance.InstanceStatus) {
	locale := i18n.Current()
	s.mu.Lock()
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
			if runtime.GOOS == "windows" {
				// Wails dereferences a nil Windows tray menu while detaching it.
				// Keep an empty native menu until panel mode returns to the menu.
				tray.SetMenu(application.NewMenu())
			} else {
				tray.SetMenu(nil)
			}
			s.menuAttached = false
		}
	} else {
		s.rebuildMenu(tray, instances, locale)
		s.menuAttached = true
	}
	s.menuMu.Unlock()

	if previousPanelStyle && !panelStyle {
		if s.hidePanelOnly() {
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
	if visible := s.hidePanelOnly(); visible {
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
	if panelVisible := s.hidePanelOnly(); panelVisible {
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
	s.hidePanelOnly()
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
	// WebView2 creation pumps Windows messages, allowing a duplicate tray
	// notification to re-enter this callback before the service mutex is released.
	if !s.rightClickActive.CompareAndSwap(false, true) {
		return
	}
	defer s.rightClickActive.Store(false)

	s.mu.Lock()
	style := s.style
	tray := s.tray
	s.mu.Unlock()
	if s.effectivePanelStyle(style) {
		point, rect := currentTrayAnchor()
		s.mu.Lock()
		s.clickPoint = point
		s.clickRect = rect
		s.mu.Unlock()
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
	if !s.effectivePanelStyle(style) {
		s.mu.Unlock()
		return
	}
	if visible {
		s.mu.Unlock()
		s.hidePanelOnly()
		return
	}
	// A tray click blurs and hides the panel before the tray event arrives.
	// Ignore the toggle right after that blur so the click cannot reopen it.
	if !s.lastBlurHide.IsZero() && time.Since(s.lastBlurHide) < trayPanelReopenGuard {
		s.lastBlurHide = time.Time{}
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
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
	s.restorePanelHeightLocked()
	s.panelHeightLoaded = true
	height := s.panelHeight
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            trayPanelWindowName,
		Title:           "AstrBot",
		Width:           trayPanelWidth,
		Height:          height,
		MinWidth:        trayPanelWidth,
		MaxWidth:        trayPanelWidth,
		MinHeight:       trayPanelMinHeight,
		MaxHeight:       trayPanelMaxHeight,
		DisableResize:   true,
		Frameless:       true,
		AlwaysOnTop:     true,
		BackgroundType:  application.BackgroundTypeTransparent,
		Hidden:          true,
		HideOnFocusLost: true,
		InitialPosition: application.WindowCentered,
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
			HiddenOnTaskbar:                   true,
		},
		Mac: application.MacWindow{
			WindowClass: application.MacWindowClassPanel,
			PanelPreferences: application.MacPanelPreferences{
				FloatingPanel: true,
				UtilityWindow: true,
			},
		},
		URL: "/src/tray/tray-panel.html",
	})
	window.OnWindowEvent(wailsevents.Common.WindowLostFocus, func(*application.WindowEvent) {
		s.handlePanelBlur()
	})
	s.panel = window
}

func (s *TrayService) handlePanelBlur() {
	s.mu.Lock()
	if !s.panelVisible {
		s.mu.Unlock()
		return
	}
	panel := s.panel
	s.panelVisible = false
	s.sessionAnchor = nil
	s.clickPoint = nil
	s.clickRect = nil
	s.pendingShow = false
	s.lastBlurHide = time.Now()
	s.mu.Unlock()
	if panel != nil {
		panel.Hide()
	}
}

func (s *TrayService) showPanel() {
	s.mu.Lock()
	if !s.effectivePanelStyle(s.style) {
		s.mu.Unlock()
		return
	}
	s.ensurePanelLocked()
	panel := s.panel
	tray := s.tray
	ready := s.panelReady
	if panel == nil {
		s.mu.Unlock()
		return
	}
	if !ready {
		s.pendingShow = true
		s.mu.Unlock()
		return
	}
	height := s.panelHeight
	clickPoint := s.clickPoint
	clickRect := s.clickRect
	s.mu.Unlock()
	panel.SetSize(trayPanelWidth, height)
	if tray != nil {
		if err := tray.PositionWindow(panel, trayPanelGap); err != nil {
			slog.Warn("Failed to position tray panel: " + err.Error())
		}
	}
	anchor := positionTraySession(panel, height, clickPoint, clickRect)
	s.mu.Lock()
	s.panelVisible = true
	s.sessionAnchor = anchor
	s.mu.Unlock()
	panel.Show()
	panel.Focus()
	events.Emit("tray-panel-shown", nil)
}

func (s *TrayService) hidePanelOnly() bool {
	s.mu.Lock()
	panel := s.panel
	wasVisible := s.panelVisible
	s.panelVisible = false
	s.sessionAnchor = nil
	s.clickPoint = nil
	s.clickRect = nil
	s.pendingShow = false
	s.mu.Unlock()
	if panel != nil {
		panel.Hide()
	}
	return wasVisible
}

func persistTrayPanelHeight(height float64) {
	if err := saveTrayPanelHeightFn(height); err != nil {
		slog.Warn("Failed to persist the tray panel height: " + err.Error())
	}
}

// SetTrayPanelHeight resizes the tray panel and repositions it beside the tray.
func (s *TrayService) SetTrayPanelHeight(height float64) {
	rounded, ok := normalizeTrayPanelHeight(height)
	if !ok {
		return
	}
	s.mu.Lock()
	previous := s.panelHeight
	s.panelHeight = rounded
	panel := s.panel
	visible := s.panelVisible
	anchor := s.sessionAnchor
	s.mu.Unlock()
	if rounded != previous {
		persistTrayPanelHeight(float64(rounded))
	}
	if panel == nil || !visible {
		return
	}
	panel.SetSize(trayPanelWidth, rounded)
	if anchor != nil {
		x, y := anchor.positionForHeight(rounded)
		panel.SetPosition(x, y)
	}
}

// HideTrayPanel hides the tray panel without showing the main window.
func (s *TrayService) HideTrayPanel() {
	s.hidePanelOnly()
}

// NotifyTrayPanelReady marks the panel page ready and replays a queued toggle.
func (s *TrayService) NotifyTrayPanelReady() {
	s.mu.Lock()
	s.panelReady = true
	pending := s.pendingShow
	s.pendingShow = false
	panel := s.panel
	visible := s.panelVisible
	if pending {
		s.lastBlurHide = time.Time{}
	}
	s.mu.Unlock()
	if pending {
		s.showPanel()
	} else if panel != nil && visible {
		events.Emit("tray-panel-shown", nil)
	}
}

// SendTrayPanelAction forwards a panel navigation action to the main window.
func (s *TrayService) SendTrayPanelAction(action map[string]any) {
	s.openMainAction(action)
}

// SyncTray refreshes tray icon/menu/tooltip from current config and instances.
func (s *TrayService) SyncTray() {
	s.syncFromInstances(s.loadInstances())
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
