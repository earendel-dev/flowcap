package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
	"unsafe"
)

var shell = systemLib("shell32.dll")

func admin() bool { ok, _, _ := shell.NewProc("IsUserAnAdmin").Call(); return ok != 0 }

func (a *controller) begin() {
	if a.job != nil {
		return
	}
	if a.device.index == 0 {
		a.pick()
		return
	}
	if !a.device.online() {
		a.problem = report{id: "offline"}
		return
	}
	for d := range a.channels {
		ch, i, err := a.readChannel(d)
		if err != nil {
			a.problem = err
			a.focusEdit(i)
			return
		}
		a.channels[d] = ch
	}
	cfg := settings{device: a.device, channels: a.channels, light: a.p == day, lang: a.lang}
	_, down := cfg.channels[0].bounds()
	_, up := cfg.channels[1].bounds()
	if down == 0 && up == 0 {
		a.problem = report{id: "zero"}
		return
	}
	exe, e := os.Executable()
	if e != nil {
		a.problem = e
		return
	}
	dir := filepath.Dir(exe)
	if !admin() {
		// Preflight avoids a needless UAC prompt. The elevated process must
		// independently verify the files before it loads any driver code.
		if r := verifyFiles(dir); r.id != "" {
			a.problem = r
			return
		}
		args := cfg.args()
		r, _, _ := shell.NewProc("ShellExecuteW").Call(window, uintptr(unsafe.Pointer(str("runas"))), uintptr(unsafe.Pointer(str(exe))), uintptr(unsafe.Pointer(str(args))), 0, 1)
		if r > 32 {
			ui("PostMessageW", window, 16, 0, 0)
		} else {
			a.problem = report{id: "admin"}
		}
		return
	}
	a.problem = nil
	a.focus = 0
	a.hover = 0
	ui("SetFocus", window)
	for _, ed := range a.edits {
		ui("SendMessageW", ed, 0xcf, 1, 0)
	}
	a.job = start(dir, cfg)
}

func (a *controller) halt() {
	if a.job != nil && !a.stopping {
		a.stopping = true
		a.job.halt()
		a.redraw()
	}
}

func (a *controller) tick() {
	now := time.Now()
	if a.job == nil {
		if (a.channels[0].random || a.channels[1].random) && !now.Before(a.nextPreview) {
			a.nextPreview = now.Add(time.Second)
			for i := range a.channels {
				if a.channels[i].random {
					a.channels[i].seed++
				}
			}
			a.redraw()
		}
		return
	}
	select {
	case err := <-a.job.done:
		a.job = nil
		a.running, a.stopping = false, false
		for i := range a.channels {
			a.channels[i].seed += a.second
		}
		a.second = 0
		a.nextPreview = now.Add(time.Second)
		if a.closePending {
			ui("DestroyWindow", window)
			return
		}
		if err != nil {
			a.problem = err
		}
		for _, ed := range a.edits {
			ui("SendMessageW", ed, 0xcf, 0, 0)
		}
		a.redraw()
	default:
		if started := a.job.started.Load(); started != nil && !a.stopping {
			second := uint64(time.Since(*started) / time.Second)
			if !a.running || a.second != second && (a.channels[0].random || a.channels[1].random) {
				a.running, a.second = true, second
				a.redraw()
			}
		}
	}
}

func (s settings) args() string {
	args := fmt.Sprintf("--apply %d %d %t %d", s.device.index, s.device.luid, s.light, s.lang)
	for _, ch := range s.channels {
		args += fmt.Sprintf(" %d %d %d %t %d", ch.fixed, ch.low, ch.high, ch.random, ch.seed)
	}
	return args
}

// Only validated numbers and booleans cross the elevation boundary.
func parseApply(args []string) (settings, bool) {
	var s settings
	if len(args) != 15 || args[0] != "--apply" {
		return s, false
	}
	index, e1 := strconv.ParseUint(args[1], 10, 32)
	luid, e2 := strconv.ParseUint(args[2], 10, 64)
	lang, e3 := strconv.Atoi(args[4])
	if e1 != nil || e2 != nil || e3 != nil || index == 0 || luid == 0 || lang < 0 || lang >= locales || (args[3] != "true" && args[3] != "false") {
		return s, false
	}
	s.device = adapter{index: int(index), luid: luid}
	s.lang, s.light = lang, args[3] == "true"
	for d := range s.channels {
		a := args[5+5*d:]
		fixed, e1 := strconv.Atoi(a[0])
		low, e2 := strconv.Atoi(a[1])
		high, e3 := strconv.Atoi(a[2])
		seed, e4 := strconv.ParseUint(a[4], 10, 64)
		ch := channel{fixed: fixed, low: low, high: high, random: a[3] == "true", seed: seed}
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || (a[3] != "true" && a[3] != "false") || !ch.valid() {
			return settings{}, false
		}
		s.channels[d] = ch
	}
	return s, true
}

func (a *controller) setup(args []string) {
	cfg, ok := parseApply(args)
	resume := ok && admin()
	if resume {
		a.lang = cfg.lang
		a.channels = cfg.channels
		for d := range a.channels {
			a.showChannel(d)
		}
		if cfg.light {
			a.theme(day)
		}
	}
	list, e := adapters()
	if e != nil {
		a.problem = e
		return
	}
	if len(list) == 1 {
		a.device = list[0]
	}
	if !resume {
		return
	}
	for _, n := range list {
		if n.index == cfg.device.index && n.luid == cfg.device.luid {
			a.device = n
			a.begin()
			return
		}
	}
	a.device = adapter{}
	a.problem = report{id: "offline"}
}

type message struct {
	hwnd    uintptr
	id      uint32
	w, l    uintptr
	time    uint32
	pt      xy
	private uint32
}

func main() {
	runtime.LockOSThread()
	// Resolve implicit DLL dependencies from System32. The verified WinDivert
	// library is loaded separately by its absolute path.
	if ok, _, _ := kernel.NewProc("SetDefaultDllDirectories").Call(0x800); ok == 0 {
		ui("MessageBoxW", 0, uintptr(unsafe.Pointer(str(words["system"][0]))), uintptr(unsafe.Pointer(str("FlowCap"))), 0x10)
		return
	}
	if !createWindow() {
		return
	}
	app.initEdits()
	defer func() { screen.close(); gd("DeleteObject", app.brush); gd("DeleteObject", app.font) }()
	app.setup(os.Args[1:])
	ui("SetTimer", window, 1, 100, 0)
	ui("ShowWindow", window, 5)
	var msg message
	for int32(ui("GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0)) > 0 {
		if msg.id == 0x100 {
			if msg.w == 9 {
				app.tab()
				continue
			}
			if msg.hwnd != window {
				switch msg.w {
				case 13, 27:
					app.focus = 0
					app.key(int(msg.w), msg.l&(1<<30) != 0)
					app.redraw()
					continue
				case 65:
					if ui("GetKeyState", 17)&0x8000 != 0 {
						ui("SendMessageW", msg.hwnd, 0xb1, 0, ^uintptr(0))
						continue
					}
				}
			}
		}
		ui("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		ui("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
}
