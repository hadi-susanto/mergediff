//go:build !(linux && cgo && !gtk3 && !purego && !android && !server)

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// releaseOnClose does nothing here: the window leak it works around is in
// Wails' Linux GTK4 backend (see release_linux.go).
func releaseOnClose(*application.WebviewWindow) {}
