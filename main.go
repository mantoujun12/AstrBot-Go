// Command astrbot-go is the Wails v3 desktop launcher for AstrBot.
package main

import (
	"embed"
	"log"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/apperr"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/lifecycle"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/logbus"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/process"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/service"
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

func main() {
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
	windowService := service.NewWindowService(processManager)
	chatService := service.NewChatService(processManager)
	trayService := service.NewTrayService(processManager, instanceService, windowService)
	appService := service.NewAppService(processManager)
	appService.SetSnapshotListener(trayService.SyncFromInstances)
	var app *application.App
	app = application.New(application.Options{
		OnShutdown: func() {
			processManager.Shutdown()
			instanceService.ShutdownWebuiProxy()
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
				if window, ok := app.Window.GetByName(mainWindow); ok {
					window.Show()
					window.UnMinimise()
					window.Focus()
				}
			},
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:  mainWindow,
		Title: "AstrBot Go",
		// Window geometry from the previous Wails/Tauri window settings.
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
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
