package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type controller struct {
	grab                            grab
	p                               palette
	device                          adapter
	edits                           [4]uintptr
	channels                        [2]channel
	second                          uint64
	nextPreview                     time.Time
	brush, font                     uintptr
	hover, focus, pressed           int
	job                             *session
	closePending, running, stopping bool
	problem                         error
	lang                            int
	menu                            bool
}

func (a *controller) redraw() {
	if window != 0 {
		ui("InvalidateRect", window, 0, 0)
	}
}

func (a *controller) theme(p palette) {
	a.p = p
	if a.brush != 0 {
		gd("DeleteObject", a.brush)
	}
	a.brush = gd("CreateSolidBrush", p.layer.bgr())
	for _, ed := range a.edits {
		if ed != 0 {
			ui("InvalidateRect", ed, 0, 1)
		}
	}
	a.redraw()
}

func (a *controller) layoutEdits() {
	if a.edits[0] == 0 {
		return
	}
	s := screen.px
	old := a.font
	a.font = gd("CreateFontW", uintptr(-s(16)), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(str("Segoe UI"))))
	for i, ed := range a.edits {
		ui("SendMessageW", ed, 0x30, a.font, 0)
		b := editBox(i)
		ui("MoveWindow", ed, uintptr(s(b.x)), uintptr(s(row(i)-10)), uintptr(s(b.x+b.w)-s(b.x)), uintptr(s(row(i)+12)-s(row(i)-10)), 1)
	}
	if old != 0 {
		gd("DeleteObject", old)
	}
}

func (a *controller) initEdits() {
	a.theme(night)
	for i := range a.edits {
		ed := ui("CreateWindowExW", 0, uintptr(unsafe.Pointer(str("EDIT"))), 0, 0x40010081, 0, 0, 0, 0, window, uintptr(100+i), 0, 0)
		if ed == 0 {
			panic("EDIT")
		}
		a.edits[i] = ed
		ui("SendMessageW", ed, 0xC5, 18, 0)
	}
	a.layoutEdits()
	a.channels = defaults()
	for d := range a.channels {
		a.showChannel(d)
	}
}

func (a *controller) showEdits() {
	for i, ed := range a.edits {
		show := uintptr(0)
		if !a.menu && (i < 2 || a.channels[i%2].random) {
			show = 5
		}
		ui("ShowWindow", ed, show)
	}
}

func (a *controller) showChannel(d int) {
	ch := a.channels[d]
	lo, _ := ch.bounds()
	a.set(d, lo)
	a.set(d+2, ch.high)
	a.showEdits()
}

func (a *controller) readChannel(d int) (channel, int, error) {
	ch := a.channels[d]
	v, err := a.read(d)
	if err != nil {
		return ch, d, err
	}
	if !ch.random {
		ch.fixed = v
		return ch, d, nil
	}
	if v == 0 {
		return ch, d, report{id: "minimum"}
	}
	ch.low = v
	ch.high, err = a.read(d + 2)
	if err != nil {
		return ch, d + 2, err
	}
	if ch.high < ch.low {
		return ch, d + 2, report{id: "order"}
	}
	return ch, d, nil
}

// Sliders and steppers move the other bound when crossing it. Typed
// endpoints are validated together, so either one can be edited first.
func (a *controller) adjust(i, v int) {
	if a.channels[i%2].random {
		v = max(1, v)
		if i < 2 && v > a.rate(i+2) {
			a.set(i+2, v)
		} else if i >= 2 && v < a.rate(i-2) {
			a.set(i-2, v)
		}
	}
	a.set(i, v)
}

func (a *controller) set(i, v int) {
	ui("SetWindowTextW", a.edits[i], uintptr(unsafe.Pointer(str(a.rateString(v)))))
	a.problem = nil
	a.redraw()
}
func (a *controller) read(i int) (int, error) {
	var buf [20]uint16
	ui("GetWindowTextW", a.edits[i], uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return parseRate(syscall.UTF16ToString(buf[:]))
}
func (a *controller) rate(i int) int { v, _ := a.read(i); return v }

func (a *controller) focusEdit(i int) {
	a.focus = 0
	h := a.edits[i]
	ui("SetFocus", h)
	ui("SendMessageW", h, 0xb1, 0, ^uintptr(0))
}
func (a *controller) pick() {
	list, e := adapters()
	if e != nil {
		a.problem = e
		return
	}
	menu := ui("CreatePopupMenu")
	if menu == 0 {
		return
	}
	defer ui("DestroyMenu", menu)
	for i, n := range list {
		var flags uintptr
		if n == a.device {
			flags = 8
		}
		label := strings.ReplaceAll(fmt.Sprintf("%s    ·    #%d", n.name, n.index), "&", "&&")
		ui("AppendMenuW", menu, flags, uintptr(i+1), uintptr(unsafe.Pointer(str(label))))
	}
	b := controls[choose]
	pt := xy{int32(screen.px(b.x)), int32(screen.px(b.y + b.h))}
	ui("ClientToScreen", window, uintptr(unsafe.Pointer(&pt)))
	id := ui("TrackPopupMenu", menu, 0x180, uintptr(pt.x), uintptr(pt.y), 0, window, 0)
	runtime.KeepAlive(pt)
	if id > 0 && id <= uintptr(len(list)) {
		a.device = list[id-1]
		a.problem = nil
	}
	a.hover = 0
}

func (a *controller) action(id int) {
	if id >= langBase && id < langBase+locales {
		a.languageMenu(false, id-langBase)
		return
	}
	if isStep(id) {
		if a.job == nil {
			i := (id - minusA) / 3
			delta := -1 + 2*((id-minusA)%3)
			a.adjust(i, bump(a.rate(i), delta))
		}
		return
	}
	if id >= presetBase && id < langBase {
		d, n := (id-presetBase)/len(presets), (id-presetBase)%len(presets)
		if a.job == nil && !a.channels[d].random {
			a.set(d, presets[n])
		}
		return
	}
	switch id {
	case langButton:
		a.languageMenu(true, a.lang)
	case backButton:
		a.languageMenu(false, a.lang)
	case mini:
		ui("ShowWindow", window, 6)
	case closeButton:
		ui("PostMessageW", window, 16, 0, 0)
	case sun:
		a.theme(day)
	case moon:
		a.theme(night)
	case apply:
		if a.job != nil {
			a.halt()
		} else {
			a.begin()
		}
	case choose:
		if a.job == nil {
			a.pick()
		}
	case randomDown, randomUp:
		if a.job == nil {
			d := id - randomDown
			if ch, _, err := a.readChannel(d); err == nil {
				a.channels[d] = ch
			}
			a.channels[d].random = !a.channels[d].random
			a.showChannel(d)
		}
	}
}

func (a *controller) key(k int, repeat bool) {
	if a.menu {
		switch k {
		case 27:
			a.languageMenu(false, a.lang)
		case 13, 32:
			if !repeat {
				a.action(a.focus)
			}
		case 37, 38, 39, 40:
			d := map[int]int{37: -1, 38: -2, 39: 1, 40: 2}[k]
			a.focus = min(langBase+locales-1, max(langBase, a.focus+d))
		}
		return
	}
	switch k {
	case 27:
		a.halt()
	case 13, 32:
		if !repeat {
			if id := a.keyAction(k); id != 0 {
				a.action(id)
			}
		}
	case 37, 38, 39, 40:
		if a.job == nil && isSlider(a.focus) {
			d := 1
			if k == 37 || k == 40 {
				d = -1
			}
			i := (a.focus - sliderA) / 3
			a.adjust(i, bump(a.rate(i), d))
		}
	}
}

// Enter and Space operate on the focused control. A slider or a stepper
// must never turn on the filter as a side effect of keyboard input.
func (a *controller) keyAction(k int) int {
	if a.pressed != 0 || a.stopping {
		return 0
	}
	if isStep(a.focus) || (a.focus >= presetBase && a.focus < langBase) {
		return a.focus
	}
	switch a.focus {
	case langButton, choose, sun, moon, randomDown, randomUp, apply:
		return a.focus
	case 0:
		if k == 13 {
			return apply
		}
	}
	return 0
}

func (a *controller) tab() {
	defer a.redraw()
	step := 1
	if ui("GetKeyState", 16)&0x8000 != 0 {
		step = -1
	}
	if a.menu {
		a.focus = langBase + (a.focus-langBase+step+locales)%locales
		return
	}
	ids := []int{langButton, sun, moon}
	if a.job == nil {
		ids = append(ids, choose)
		for d, ch := range a.channels {
			ids = append(ids, randomDown+d, sliderA+3*d, -1-d)
			if ch.random {
				ids = append(ids, sliderC+3*d, -3-d)
			} else {
				for n := range presets {
					ids = append(ids, presetBase+d*len(presets)+n)
				}
			}
		}
	}
	ids = append(ids, apply)
	focus := a.focus
	for i, ed := range a.edits {
		if ui("GetFocus") == ed {
			focus = -1 - i
		}
	}
	idx := -1
	for i, k := range ids {
		if k == focus {
			idx = i
		}
	}
	if idx < 0 && step < 0 {
		idx = 0
	}
	id := ids[(idx+step+len(ids))%len(ids)]
	if id < 0 {
		a.focusEdit(-id - 1)
	} else {
		ui("SetFocus", window)
		a.focus = id
	}
}
