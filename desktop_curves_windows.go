//go:build windows && portpeek_gui

package main

import (
	"sync"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// GDI+ smooths the one-pixel outlines on cards and segmented controls. The
// calls use integer coordinates so Windows/ARM64 uses the same native ABI.
var (
	curveDLL          = windows.NewLazySystemDLL("gdiplus.dll")
	curveStartup      = curveDLL.NewProc("GdiplusStartup")
	curveGraphics     = curveDLL.NewProc("GdipCreateFromHDC")
	curveFreeGraphics = curveDLL.NewProc("GdipDeleteGraphics")
	curveSmoothing    = curveDLL.NewProc("GdipSetSmoothingMode")
	curvePath         = curveDLL.NewProc("GdipCreatePath")
	curveFreePath     = curveDLL.NewProc("GdipDeletePath")
	curveBeziers      = curveDLL.NewProc("GdipAddPathBeziersI")
	curveClose        = curveDLL.NewProc("GdipClosePathFigure")
	curveBrush        = curveDLL.NewProc("GdipCreateSolidFill")
	curveFreeBrush    = curveDLL.NewProc("GdipDeleteBrush")
	curveFill         = curveDLL.NewProc("GdipFillPath")
	startCurves       = sync.OnceValue(func() bool {
		if curveStartup.Find() != nil {
			return false
		}
		input := struct {
			Version            uint32
			Debug              uintptr
			NoThread, NoCodecs int32
		}{Version: 1}
		var token uintptr
		result, _, _ := curveStartup.Call(uintptr(unsafe.Pointer(&token)), uintptr(unsafe.Pointer(&input)), 0)
		return result == 0
	})
)

func smoothSurface(dc win.HDC, r win.RECT, radius int32, bg, border win.COLORREF) bool {
	if !startCurves() {
		return false
	}
	var graphics uintptr
	if status, _, _ := curveGraphics.Call(uintptr(dc), uintptr(unsafe.Pointer(&graphics))); status != 0 {
		return false
	}
	defer curveFreeGraphics.Call(graphics)
	curveSmoothing.Call(graphics, 4) // SmoothingModeAntiAlias
	fill := func(rect win.RECT, corner int32, color win.COLORREF) bool {
		l, t, right, b := rect.Left, rect.Top, rect.Right, rect.Bottom
		rr := max(0, min(corner, min(right-l, b-t)/2))
		if right <= l || b <= t {
			return true
		}
		// One cubic quarter-circle per corner, joined by straight cubic
		// segments. Only the two end points of a flat segment affect its shape.
		k := (rr*552 + 500) / 1000
		points := [25]win.POINT{
			{X: l + rr, Y: t},
			{X: l + rr, Y: t}, {X: right - rr, Y: t}, {X: right - rr, Y: t},
			{X: right - rr + k, Y: t}, {X: right, Y: t + rr - k}, {X: right, Y: t + rr},
			{X: right, Y: t + rr}, {X: right, Y: b - rr}, {X: right, Y: b - rr},
			{X: right, Y: b - rr + k}, {X: right - rr + k, Y: b}, {X: right - rr, Y: b},
			{X: right - rr, Y: b}, {X: l + rr, Y: b}, {X: l + rr, Y: b},
			{X: l + rr - k, Y: b}, {X: l, Y: b - rr + k}, {X: l, Y: b - rr},
			{X: l, Y: b - rr}, {X: l, Y: t + rr}, {X: l, Y: t + rr},
			{X: l, Y: t + rr - k}, {X: l + rr - k, Y: t}, {X: l + rr, Y: t},
		}
		var path, brush uintptr
		if status, _, _ := curvePath.Call(0, uintptr(unsafe.Pointer(&path))); status != 0 {
			return false
		}
		defer curveFreePath.Call(path)
		argb := uint32(0xff000000) | uint32(color&255)<<16 | uint32(color&0xff00) | uint32(color>>16)
		if status, _, _ := curveBrush.Call(uintptr(argb), uintptr(unsafe.Pointer(&brush))); status != 0 {
			return false
		}
		defer curveFreeBrush.Call(brush)
		if status, _, _ := curveBeziers.Call(path, uintptr(unsafe.Pointer(&points[0])), uintptr(len(points))); status != 0 {
			return false
		}
		if status, _, _ := curveClose.Call(path); status != 0 {
			return false
		}
		status, _, _ := curveFill.Call(graphics, brush, path)
		return status == 0
	}
	if !fill(r, radius, border) {
		return false
	}
	if bg == border {
		return true
	}
	r.Left++
	r.Top++
	r.Right--
	r.Bottom--
	return fill(r, radius-1, bg)
}
