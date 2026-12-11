//go:build !windows && (!linux || !gtk3 || server)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func cursorPosition() (application.Point, bool) { return application.Point{}, false }

func ownModal(owner, child application.Window) {
	if owner != nil && child != nil {
		owner.AttachModal(child)
	}
}
