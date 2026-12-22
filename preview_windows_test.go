package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
)

// Exercise the native EDIT windows as well as the parent-drawn controls.
// The test window never starts a network session.
func testWindow(t *testing.T) {
	t.Helper()
	runtime.LockOSThread()
	if !createWindow() {
		t.Fatal("createWindow")
	}
	app.initEdits()
	t.Cleanup(func() {
		ui("DestroyWindow", window)
		instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
		ui("UnregisterClassW", uintptr(unsafe.Pointer(str("FlowCap Window"))), instance)
		screen.close()
		gd("DeleteObject", app.brush)
		gd("DeleteObject", app.font)
		window, screen, app = 0, nil, controller{}
		runtime.UnlockOSThread()
	})
}

func testScale(w int) {
	screen.close()
	screen = makeCanvas(w, (w*height+width/2)/width)
	ui("SetWindowPos", window, 0, 0, 0, uintptr(w), uintptr(screen.h), 0x16)
	app.layoutEdits()
}

func savePreview(t *testing.T, name string) {
	t.Helper()
	dir := os.Getenv("FLOWCAP_PREVIEWS")
	if dir == "" {
		return
	}
	c := screen
	c.draw()
	for i, ed := range app.edits {
		if i >= 2 && !app.channels[i-2].random || app.menu {
			continue
		}
		var r rect
		ui("GetClientRect", ed, uintptr(unsafe.Pointer(&r)))
		tmp := makeCanvas(int(r.r), int(r.b))
		tmp.fill(app.p.layer)
		ui("SendMessageW", ed, 0x317, tmp.dc, 0xc)
		gd("BitBlt", c.dc, uintptr(c.px(editBox(i).x)), uintptr(c.px(row(i)-10)), uintptr(tmp.w), uintptr(tmp.h), tmp.dc, 0, 0, 0xcc0020)
		tmp.close()
	}
	gd("GdiFlush")
	img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	for i, v := range c.buf {
		j := 4 * i
		img.Pix[j], img.Pix[j+1], img.Pix[j+2], img.Pix[j+3] = byte(v>>16), byte(v>>8), byte(v), 255
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestPreview(t *testing.T) {
	if os.Getenv("FLOWCAP_PREVIEWS") == "" {
		t.Skip("set FLOWCAP_PREVIEWS for PNG files")
	}
	testWindow(t)
	// Native EDIT controls only paint for WM_PRINT with a visible parent.
	// Use an off-screen tool window without activation or a taskbar button.
	offscreen := -10000
	ui("SetWindowLongW", window, 0xffffffec, 0x80)
	ui("SetWindowPos", window, 0, uintptr(offscreen), uintptr(offscreen), 0, 0, 0x55)
	testScale(690)
	app.device = adapter{name: "Ethernet", index: 1}
	app.channels[0].seed, app.channels[1].seed = 4321, 1234
	savePreview(t, "fixed")
	app.languageMenu(false, 4)
	app.action(randomDown)
	savePreview(t, "mixed")
	app.action(randomUp)
	savePreview(t, "random")
	app.languageMenu(false, 0)
	savePreview(t, "limits")
	app.languageMenu(false, 4)
	app.theme(day)
	app.job = &session{}
	app.running = true
	savePreview(t, "active")
	app.job = nil
	app.running = false
	app.languageMenu(true, 4)
	savePreview(t, "languages")
	app.languageMenu(false, 0)
	app.set(0, 999998)
	app.set(2, 999999)
	app.set(1, 1)
	app.set(3, 1)
	testScale(552)
	savePreview(t, "extreme")
}
