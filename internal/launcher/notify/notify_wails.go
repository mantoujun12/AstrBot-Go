//go:build linux || darwin

package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/redact"
)

var (
	nativeOnce     sync.Once
	nativeService  atomic.Pointer[notifications.NotificationService]
	nativeInitErr  error
	nativeSequence atomic.Uint64
	nativeAuthMu   sync.Mutex
)

func nativeNotifications() (*notifications.NotificationService, error) {
	nativeOnce.Do(func() {
		if application.Get() == nil {
			nativeInitErr = errors.New("application is not running")
			return
		}
		service := notifications.New()
		service.OnNotificationResponse(func(result notifications.NotificationResult) {
			if result.Error != nil {
				slog.Debug("Notification response error: " + redact.Text(result.Error.Error()))
				return
			}
			if isDefaultNotificationAction(result.Response.ActionIdentifier) {
				HandleClick()
			}
		})
		if err := service.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
			nativeInitErr = err
			slog.Warn("Desktop notification service unavailable: " + redact.Text(err.Error()))
			return
		}
		nativeService.Store(service)
	})
	service := nativeService.Load()
	if service == nil {
		if nativeInitErr != nil {
			return nil, nativeInitErr
		}
		return nil, errors.New("desktop notification service is unavailable")
	}
	return service, nil
}

func dispatchNative(title, body string) error {
	service, err := nativeNotifications()
	if err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		if err := ensureNativeAuthorization(service); err != nil {
			return err
		}
	}
	id := fmt.Sprintf("astrbot-go-%d-%d", os.Getpid(), nativeSequence.Add(1))
	return service.SendNotification(notifications.NotificationOptions{
		ID:    id,
		Title: title,
		Body:  body,
	})
}

func ensureNativeAuthorization(service *notifications.NotificationService) error {
	nativeAuthMu.Lock()
	defer nativeAuthMu.Unlock()
	authorized, err := service.CheckNotificationAuthorization()
	if err != nil {
		return err
	}
	if authorized {
		return nil
	}
	granted, err := service.RequestNotificationAuthorization()
	if err != nil {
		return err
	}
	if !granted {
		return errors.New("macOS notification permission was not granted")
	}
	return nil
}

// Shutdown releases the platform notification service on application exit.
func Shutdown() {
	if service := nativeService.Load(); service != nil {
		_ = service.ServiceShutdown()
		nativeService.Store(nil)
	}
}
