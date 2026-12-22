//go:generate go run ./internal/genicon
package main

import (
	"math"

	"runtime"
	"syscall"

	"unsafe"
)

type windowClass struct {
	style                              uint32
	proc                               uintptr
	extra, window                      int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type paintInfo struct {
	dc              uintptr
	erase           int32
	area            rect
	restore, update int32
	reserved        [32]byte
}
type tracking struct {
	length, flags uint32
	window        uintptr
	time          uint32
}

var window uintptr
var app = controller{}
var screen *canvas
var pointer, hand uintptr

func logicalXY(l uintptr) (int, int) {
	if screen == nil {
		return int(int16(l)), int(int16(l >> 16))
	}
	// Compare the same rounded edge used by MoveWindow. Inverting a
	// half-pixel by division alone can round the wrong way at some DPIs.
	logical := func(n int16) int {
		i := int(math.Floor(float64(n) / screen.scale))
		if screen.px(i+1) <= int(n) {
			return i + 1
		}
		return i
	}
	return logical(int16(l)), logical(int16(l >> 16))
}
func drawWindow(h uintptr) {
	var paint paintInfo
	dc := ui("BeginPaint", h, uintptr(unsafe.Pointer(&paint)))
	defer ui("EndPaint", h, uintptr(unsafe.Pointer(&paint)))
	if screen == nil || dc == 0 {
		return
	}
	screen.draw()
	gd("BitBlt", dc, 0, 0, uintptr(screen.w), uintptr(screen.h), screen.dc, 0, 0, 0x00cc0020)
}
func canvasSize(dpi int) (int, int) {
	factor := float64(dpi) / 96
	var desktop rect
	if ui("SystemParametersInfoW", 48, 0, uintptr(unsafe.Pointer(&desktop)), 0) != 0 {
		factor = min(factor, float64(desktop.r-desktop.l-10)/width, float64(desktop.b-desktop.t-12)/height)
	}
	factor = max(.72, factor)
	return int(math.Round(width * factor)), int(math.Round(height * factor))
}
func resize(h, l uintptr, dpi int) {
	var r rect
	ui("GetWindowRect", h, uintptr(unsafe.Pointer(&r)))
	w, hh := canvasSize(dpi)
	if screen != nil {
		screen.close()
	}
	screen = makeCanvas(w, hh)
	ui("SetWindowPos", h, 0, uintptr(r.l), uintptr(r.t), uintptr(w), uintptr(hh), 0x14)
	app.redraw()
}

func proc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x84: // WM_NCHITTEST
		var p = xy{int32(int16(l)), int32(int16(l >> 16))}
		ui("ScreenToClient", h, uintptr(unsafe.Pointer(&p)))
		x, y := logicalXY(uintptr(uint16(p.x)) | uintptr(uint16(p.y))<<16)
		if y < 58 && app.hit(x, y) == 0 {
			return 2
		}
		return 1
	case 0x20:
		if uint16(l) == 1 {
			cursor := pointer
			if isEdit(app.hover) {
				cursor = ui("LoadCursorW", 0, 32513)
			} else if app.hover != 0 {
				cursor = hand
			}
			ui("SetCursor", cursor)
			return 1
		}
	case 0x133, 0x138:
		gd("SetTextColor", w, app.p.ink.bgr())
		gd("SetBkColor", w, app.p.layer.bgr())
		return app.brush
	case 0xf:
		drawWindow(h)
		return 0
	case 0x14:
		return 1
	case 0x2e0:
		resize(h, l, int(uint16(w)))
		app.layoutEdits()
		return 0
	case 0x200:
		x, y := logicalXY(l)
		app.drag(x)
		id := app.hit(x, y)
		if id != app.hover {
			app.hover = id
			tr := tracking{flags: 2, window: h}
			tr.length = uint32(unsafe.Sizeof(tr))
			ui("TrackMouseEvent", uintptr(unsafe.Pointer(&tr)))
			app.redraw()
		}

		return 0
	case 0x2a3:
		app.hover = 0
		app.redraw()
		return 0
	case 0x201:
		x, y := logicalXY(l)
		id := app.hit(x, y)
		if isEdit(id) {
			app.focusEdit(id - editA)
			return 0
		}
		app.focus = id
		ui("SetFocus", h)
		app.pressed = id
		if id != 0 {
			ui("SetCapture", h)
			if isSlider(id) {
				i := (id - sliderA) / 3
				app.grab = startGrab(x, y, i, app.rate(i))
			}
			app.drag(x)
		}
		app.redraw()
		return 0
	case 0x202:
		x, y := logicalXY(l)
		id := app.pressed
		if id == 0 {
			return 0
		}
		app.drag(x)
		app.pressed = 0
		if ui("GetCapture") == h {
			ui("ReleaseCapture")
		}
		if id != 0 && app.hit(x, y) == id {
			app.action(id)
		}
		app.redraw()
		return 0
	case 0x215:
		app.pressed = 0
		app.redraw()
		return 0
	case 0x100:
		app.key(int(w), l&(1<<30) != 0)
		app.redraw()
		return 0
	case 0x111:
		switch uint16(w >> 16) {
		case 0x100: // EN_SETFOCUS
			app.focus = 0
			app.hover = 0
			app.redraw()
		case 0x300: // EN_CHANGE
			if r, ok := app.problem.(report); ok && (r.id == "precision" || r.id == "range" || r.id == "zero" || r.id == "minimum" || r.id == "order") {
				app.problem = nil
			}
			app.redraw()
		case 0x200: // EN_KILLFOCUS
			app.redraw()
		}
		return 0
	case 0x113:
		app.tick()
		return 0
	case 0x10:
		if app.job != nil {
			app.closePending = true
			app.halt()
			app.redraw()
		} else {
			ui("DestroyWindow", h)
		}
		return 0
	case 2:
		ui("PostQuitMessage", 0)
		return 0
	}
	return ui("DefWindowProcW", h, m, w, l)
}
func createWindow() bool {
	if p := user.NewProc("SetProcessDpiAwarenessContext"); p.Find() == nil {
		p.Call(^uintptr(3))
	}
	dpi := 96
	if p := user.NewProc("GetDpiForSystem"); p.Find() == nil {
		r, _, _ := p.Call()
		if r != 0 {
			dpi = int(r)
		}
	}
	w, h := canvasSize(dpi)
	pointer = ui("LoadCursorW", 0, 32512)
	hand = ui("LoadCursorW", 0, 32649)
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	icon := ui("LoadIconW", instance, 1)
	cl := windowClass{proc: syscall.NewCallback(proc), instance: instance, icon: icon, cursor: pointer, name: str("FlowCap Window")}
	if ui("RegisterClassW", uintptr(unsafe.Pointer(&cl))) == 0 {
		return false
	}
	var desktop rect
	ui("SystemParametersInfoW", 48, 0, uintptr(unsafe.Pointer(&desktop)), 0)
	x, y := (int(desktop.l+desktop.r)-w)/2, (int(desktop.t+desktop.b)-h)/2
	screen = makeCanvas(w, h)
	window = ui("CreateWindowExW", 0x40000, uintptr(unsafe.Pointer(cl.name)), uintptr(unsafe.Pointer(str("FlowCap"))), 0x820a0000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instance, 0)
	runtime.KeepAlive(cl)
	if window == 0 {
		screen.close()
		return false
	}
	corner := uint32(2)
	if p := systemLib("dwmapi.dll").NewProc("DwmSetWindowAttribute"); p.Find() == nil {
		p.Call(window, 33, uintptr(unsafe.Pointer(&corner)), 4)
	}
	return true
}
