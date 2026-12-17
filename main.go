// Command astrbot-go is the Wails v3 desktop launcher for AstrBot.
package main

import (
	"embed"
	"log"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/lifecycle"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/logbus"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/notify"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/service"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/windowstate"
)

func init() {
	// Registered custom events appear as typed APIs in the generated
	// frontend bindings.
	application.RegisterEvent[service.PreferencesChangedEvent](service.PreferencesChangedEventName)
}

// The production frontend build is embedded into the binary and served by the
// Wails asset server. Development builds ignore the embedded files and proxy
// to the Vite dev server announced through FRONTEND_DEVSERVER_URL, which
// `wails3 dev` starts and configures.
//
//go:embed all:dist
var assets embed.FS

const (
	// appIdentifier doubles as the single-instance lock key and keeps the
	// identifier of the previous Tauri builds.
	appIdentifier = "com.github.mantoujun12.astrbot-go"
	mainWindow    = "main"
)

func mainWindowOptions() service.MainWindowOptions {
	return service.MainWindowOptions{
		Title: "AstrBot Go",
		// Window geometry defaults from the previous Wails/Tauri window settings.
		Width:     1280,
		Height:    720,
		MinWidth:  640,
		MinHeight: 480,
		// The web content draws its own title bar.
		Frameless:      true,
		BackgroundType: application.BackgroundTypeTranslucent,
		Windows: application.WindowsWindow{
			// Auto selects the best translucent backdrop for the running
			// Windows build and degrades on older releases.
			BackdropType: application.Auto,
			// Composition hosting lets Wails map the custom caption buttons
			// to native HTMAXBUTTON hit testing, so Windows shows its native
			// Snap Layouts flyout on hover instead of Win+Z's numbered menu.
			WebView2CompositionHosting: true,
			NonClientRegionSupport:     true,
		},
		URL: "/",
	}
}

func main() {
	// A swap helper spawned by the Wails updater must exit before the normal
	// application startup touches logs, processes, or the data directory.
	wailsupdater.HandleHelperMode()
	logger := slog.New(logbus.NewSlogHandler(application.DefaultLogger(slog.LevelInfo).Handler()))
	slog.SetDefault(logger)
	if err := logbus.ResetSession(); err != nil {
		slog.Warn("Failed to clear persisted logs at startup: " + err.Error())
	}

	processManager := process.NewManager()
	processManager.SetLauncher(lifecycle.LaunchInstance)
	processManager.StartMonitor()
	instanceService := service.NewInstanceService(processManager)
	backupService := service.NewBackupService(processManager)
	cleanup := func() {
		lifecycle.PersistActiveInstances(processManager)
		processManager.Shutdown()
	}
	windowService := service.NewWindowService(processManager, service.WindowServiceOptions{
		Store:      windowstate.NewStore(),
		Cleanup:    cleanup,
		MainWindow: mainWindowOptions(),
	})
	notify.SetClickToFocus(func() {
		if err := windowService.ShowMainWindow(); err != nil {
			slog.Warn("Failed to show the main window from a notification: " + err.Error())
		}
	})
	chatService := service.NewChatService(processManager)
	trayService := service.NewTrayService(processManager, instanceService, windowService)
	appService := service.NewAppService(processManager, trayService)
	var app *application.App
	app = application.New(application.Options{
		OnShutdown: func() {
			notify.Shutdown()
			_ = windowService.ServiceShutdown()
		},
		Name:        "AstrBot Go",
		Description: "Desktop launcher for AstrBot",
		Logger:      logger,
		// Bound-method failures surface as the {code, payload} envelope the
		// frontend error translator already understands.
		MarshalError: apperr.Marshal,
		Services: []application.Service{
			application.NewService(&service.ConfigService{}),
			application.NewService(&service.ComponentService{}),
			application.NewService(&service.TaskService{}),
			application.NewService(&service.LogService{}),
			application.NewService(appService),
			application.NewService(trayService),
			application.NewService(backupService),
			application.NewService(instanceService),
			application.NewService(service.NewSchedulerService(instanceService, backupService)),
			application.NewService(service.NewDataDirService(processManager)),
			application.NewService(service.NewVersionService(processManager)),
			application.NewService(windowService),
			application.NewService(chatService),
			application.NewService(service.NewUpdaterService()),
			application.NewService(&service.NetworkService{}),
			application.NewService(&service.GitHubService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
			// Served asset paths never carry diagnostics, so logging each
			// request would only drown the launcher log.
			DisableLogging: true,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appIdentifier,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				// Matches the previous single-instance behaviour: activating
				// a second launch presents the existing main window.
				if err := windowService.ShowMainWindow(); err != nil {
					slog.Warn("Failed to show the main window for a second launch: " + err.Error())
				}
			},
		},
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
