// Package events emits frontend-visible application events through the Wails
// runtime while tolerating calls made before the application is running.
package events

import "github.com/wailsapp/wails/v3/pkg/application"

// Emit publishes one custom event when a Wails application exists.
func Emit(name string, payload any) {
	app := application.Get()
	if app == nil {
		return
	}
	app.Event.Emit(name, payload)
}
