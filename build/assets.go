// Package buildassets embeds packaging assets shared with the running
// application so runtime behavior stays in sync with the packaged icon.
package buildassets

import _ "embed"

// AppIconPNG is the current application icon from build/appicon.png.
//
//go:embed appicon.png
var AppIconPNG []byte
