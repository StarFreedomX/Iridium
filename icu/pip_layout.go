package icu

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
)

const (
	pipDefaultWidth  = 420.0
	pipMinWidth      = 240.0
	pipMaxScreenFrac = 0.82
	pipEdgeMargin    = 16.0
	pipMenuBarMargin = 36.0
)

var pipPresetWidths = []float64{360, 560, 840}

type savedPiPFrame struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
}

func pipAspect(dispW, dispH float64) float64 {
	if dispW <= 0 || dispH <= 0 {
		return 1.6
	}
	a := dispW / dispH
	if a < 0.5 {
		return 0.5
	}
	if a > 3.5 {
		return 3.5
	}
	return a
}

func pipWidthBounds(screenW, screenH, aspect float64) (minW, maxW float64) {
	a := pipAspect(aspect, 1)
	minW = pipMinWidth
	maxByW := math.Round(screenW * pipMaxScreenFrac)
	maxByH := math.Round((screenH - pipMenuBarMargin - pipEdgeMargin) * a)
	maxW = math.Min(maxByW, maxByH)
	if maxW < minW {
		maxW = minW
	}
	return minW, maxW
}

// pipInitialFrame returns the initial AppKit bottom-left (x, y, w, h) rectangle
// for the PiP window, restoring any saved preference while clamping to screen bounds.
func pipInitialFrame(screenX, screenY, screenW, screenH, aspect float64, saved *savedPiPFrame) (x, y, w, h float64) {
	a := pipAspect(aspect, 1)
	minW, maxW := pipWidthBounds(screenW, screenH, a)
	w = math.Min(maxW, math.Max(minW, pipDefaultWidth))
	if saved != nil && saved.W > 0 {
		w = math.Min(maxW, math.Max(minW, math.Round(saved.W)))
	}
	h = math.Round(w / a)
	x = screenX + math.Max(pipEdgeMargin, screenW-w-20)
	y = screenY + 48
	if saved != nil && saved.W > 0 {
		x = saved.X
		y = saved.Y
	}
	return pipClampPosition(x, y, w, h, screenX, screenY, screenW, screenH)
}

func pipClampPosition(x, y, w, h, screenX, screenY, screenW, screenH float64) (cx, cy, cw, ch float64) {
	minX := screenX + pipEdgeMargin
	maxX := screenX + screenW - w - pipEdgeMargin
	if maxX < minX {
		cx = screenX + math.Max(0, (screenW-w)/2)
	} else {
		cx = math.Min(maxX, math.Max(minX, math.Round(x)))
	}

	minY := screenY + pipEdgeMargin
	maxY := screenY + screenH - h - pipMenuBarMargin
	if maxY < minY {
		cy = screenY + math.Max(0, (screenH-h)/2)
	} else {
		cy = math.Min(maxY, math.Max(minY, math.Round(y)))
	}
	return cx, cy, w, h
}

// pipResizeAnchored resizes a PiP frame to reqW while keeping whichever screen
// corner the window sits closest to pinned in place (AppKit bottom-left coordinates).
func pipResizeAnchored(curX, curY, curW, curH, reqW, screenX, screenY, screenW, screenH, aspect float64) (x, y, w, h float64) {
	a := pipAspect(aspect, 1)
	minW, maxW := pipWidthBounds(screenW, screenH, a)
	w = math.Round(math.Min(maxW, math.Max(minW, reqW)))
	h = math.Round(w / a)

	anchorRight := (curX - screenX + curW/2) >= screenW/2
	anchorTop := (curY - screenY + curH/2) >= screenH/2

	x = curX
	if anchorRight {
		x = curX + curW - w
	}
	y = curY
	if anchorTop {
		y = curY + curH - h
	}
	return pipClampPosition(x, y, w, h, screenX, screenY, screenW, screenH)
}

// pipNextPresetWidth cycles through compact / medium / large PiP widths.
func pipNextPresetWidth(curW, screenW, screenH, aspect float64) float64 {
	minW, maxW := pipWidthBounds(screenW, screenH, aspect)
	var presets []float64
	for _, p := range pipPresetWidths {
		clamped := math.Min(maxW, math.Max(minW, p))
		if len(presets) == 0 || math.Abs(presets[len(presets)-1]-clamped) >= 24 {
			presets = append(presets, clamped)
		}
	}
	if len(presets) == 0 {
		return minW
	}
	for _, p := range presets {
		if p > curW+24 {
			return p
		}
	}
	return presets[0]
}

func pipZoomPercent(curW, dispLogicalW float64) int {
	if dispLogicalW <= 0 {
		dispLogicalW = defaultVirtualDisplayWidth
	}
	pct := int(math.Round(curW / dispLogicalW * 100))
	if pct < 5 {
		return 5
	}
	if pct > 200 {
		return 200
	}
	return pct
}

func pipFramePath(sessionDir string) string {
	return filepath.Join(filepath.Dir(sessionDir), "pip-frame.json")
}

func loadSavedPiPFrame(sessionDir string) *savedPiPFrame {
	data, err := os.ReadFile(pipFramePath(sessionDir))
	if err != nil {
		return nil
	}
	var f savedPiPFrame
	if json.Unmarshal(data, &f) != nil || f.W <= 0 {
		return nil
	}
	return &f
}

func savePiPFrame(sessionDir string, x, y, w float64) {
	if sessionDir == "" || w <= 0 {
		return
	}
	p := pipFramePath(sessionDir)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return
	}
	data, err := json.Marshal(savedPiPFrame{X: math.Round(x), Y: math.Round(y), W: math.Round(w)})
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Rename(tmp, p)
	}
}
