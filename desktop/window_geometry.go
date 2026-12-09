package main

import (
	"context"
	"math"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// WebView2 may apply accessibility text scaling in addition to monitor DPI.
// Translate CSS dimensions into the logical window coordinates Wails uses.
func contentScale(pixelRatio, monitorScale float64) float64 {
	if monitorScale <= 0 ||
		pixelRatio <= 0 || math.IsNaN(pixelRatio) || math.IsInf(pixelRatio, 0) {
		return 1
	}
	return pixelRatio / monitorScale
}

// Set the client width before the page lays out its controls.
func (s *Service) PrepareWindow(ctx context.Context, pixelRatio float64) {
	w := callerWindow(ctx)
	if runtime.GOOS != "windows" || w == nil {
		return
	}
	name := w.Name()
	modal := name == "editor" || name == "settings"
	if !modal && name != missedLabel && !strings.HasPrefix(name, popupPrefix) {
		return
	}
	application.InvokeSync(func() {
		screen, err := w.GetScreen()
		if err != nil || screen == nil {
			return
		}
		area := screen.WorkArea
		scale := contentScale(pixelRatio, float64(screen.ScaleFactor))
		frameWidth, frameHeight := windowFrameSize(w)
		scaled := func(css, frame, limit int) int {
			return int(math.Round(min(float64(css)*scale+float64(frame), float64(max(1, limit)))))
		}
		if modal {
			_, height := w.Size()
			width := scaled(modalWidth, frameWidth, area.Width-32)
			w.SetSize(width, height)
			w.Center()
			return
		}
		width := scaled(popupWidth, frameWidth, area.Width)
		height := scaled(popupHeight, frameHeight, area.Height)
		w.SetMinSize(scaled(340, frameWidth, width), scaled(220, frameHeight, height))
		index := 0
		for _, other := range s.app.Window.GetAll() {
			if other.ID() < w.ID() && (other.Name() == missedLabel || strings.HasPrefix(other.Name(), popupPrefix)) {
				index++
			}
		}
		x, y := popupOrigin(s.settingsSnapshot().PopupCorner, index, area.Width, area.Height, width, height)
		w.SetBounds(application.Rect{X: area.X + x, Y: area.Y + y, Width: width, Height: height})
	})
}

func initialSize(workWidth, workHeight int) (int, int) {
	g := appInfo.Window
	scale := max(1, min(1.5, float64(workWidth)/1920, float64(workHeight)/1040))
	return max(g.MinWidth, min(workWidth-24, int(math.Round(float64(g.Width)*scale)))),
		max(g.MinHeight, min(workHeight-24, int(math.Round(float64(g.Height)*scale))))
}

func popupOrigin(corner string, index, width, height, cardWidth, cardHeight int) (int, int) {
	availableX, availableY := max(0, width-cardWidth), max(0, height-cardHeight)
	step := index % 6 * stackStep
	x, y := availableX/2, availableY/2
	switch {
	case strings.HasSuffix(corner, "left"):
		x = popupMargin + step
	case strings.HasSuffix(corner, "right"):
		x = availableX - popupMargin - step
	}
	switch {
	case strings.HasPrefix(corner, "top") || corner == "center-top":
		y = popupMargin + step
	case strings.HasPrefix(corner, "bottom") || corner == "center-bottom":
		y = availableY - popupMargin - step
	case corner == "center":
		x, y = x+step, y+step
	}
	return min(availableX, max(0, x)), min(availableY, max(0, y))
}

func (s *Service) FitWindow(ctx context.Context, height, pixelRatio float64) {
	w := callerWindow(ctx)
	if w == nil || height <= 0 || math.IsNaN(height) || math.IsInf(height, 0) {
		return
	}
	application.InvokeSync(func() {
		screen, err := w.GetScreen()
		if err != nil || screen == nil {
			screen = s.pointerScreen()
		}
		if screen == nil {
			return
		}
		area, bounds := screen.WorkArea, w.Bounds()
		width, previous := w.Size()
		_, frameHeight := windowFrameSize(w)
		scale := 1.0
		if runtime.GOOS == "windows" {
			scale = contentScale(pixelRatio, float64(screen.ScaleFactor))
		}
		target := int(math.Ceil(min(height*scale, float64(area.Height))))
		if w.Name() == missedLabel {
			frameAllowance := 0
			if frameHeight == 0 {
				frameAllowance = popupFrameHeight
			}
			maxHeight := int(float64(area.Height)*popupMaxShare) - frameAllowance
			target = min(max(220, target)+frameHeight, max(1, maxHeight))
			corner := s.settingsSnapshot().PopupCorner
			switch {
			case strings.Contains(corner, "bottom"):
				bounds.Y += previous - target
			case !strings.Contains(corner, "top"):
				bounds.Y += (previous - target) / 2
			}
			w.SetSize(width, target)
			y := max(area.Y, min(bounds.Y, area.Y+area.Height-target-frameAllowance))
			w.SetPosition(bounds.X, y)
		} else if w.Name() == "editor" || w.Name() == "settings" {
			target = min(max(120, target)+frameHeight, max(1, area.Height-48))
			if target != previous {
				w.SetSize(width, target)
				w.Center()
			}
			s.reveal(w)
		}
	})
}
