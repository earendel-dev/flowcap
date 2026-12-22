package main

import (
	"math"
	"testing"
	"unsafe"
)

func TestHitRegionsAcrossDPI(t *testing.T) {
	previous := screen
	defer func() { screen = previous }()
	for _, dpi := range []int{96, 120, 144, 168, 192, 216, 240, 288} {
		c := &canvas{scale: float64(dpi) / 96}
		screen = c
		var a controller
		check := func(id int, b box) {
			t.Helper()
			for _, x := range []int{c.px(b.x), c.px(b.x + b.w/2), c.px(b.x+b.w) - 1} {
				for _, y := range []int{c.px(b.y), c.px(b.y + b.h/2), c.px(b.y+b.h) - 1} {
					lx, ly := logicalXY(uintptr(x) | uintptr(y)<<16)
					if hit := a.hit(lx, ly); hit != id {
						t.Fatalf("dpi=%d (%d,%d) maps to (%d,%d): got %d want %d", dpi, x, y, lx, ly, hit, id)
					}
				}
			}
		}
		for id, b := range controls {
			check(id, b)
		}
		for i := range 2 {
			box := rateBox(i)
			for x := box.x; x < box.x+box.w; x++ {
				for y := box.y; y < box.y+box.h; y++ {
					got := a.hit(x, y)
					if got != minusA+3*i && got != editA+i && got != plusA+3*i {
						t.Fatalf("gap in row %d at %d,%d", i, x, y)
					}
				}
			}
		}
		a.job = &session{}
		for _, id := range []int{sliderA, sliderB, choose, editA, editB, minusA, plusA, minusB, plusB} {
			check(0, controls[id])
		}
		check(apply, controls[apply])
		a.stopping = true
		check(0, controls[apply])
		a.menu = true
		for i := range locales {
			check(langBase+i, languageBox(i))
		}
		check(backButton, box{17, 12, 38, 36})
		check(closeButton, controls[closeButton])
	}
}

func TestThumbClicksAndDrag(t *testing.T) {
	for i := range 4 {
		for _, v := range []int{0, 1, 123, 500, 1000, 2000, 9999, 10000, 100000, 999999, 1000000} {
			center := int(math.Round(position(v)))
			for offset := -9; offset <= 9; offset++ {
				x := center + offset
				g := startGrab(x, row(i), i, v)
				if g.value(x) != v || g.value(x+1) != v {
					t.Fatalf("click changed %d at offset %d", v, offset)
				}
				if g.value(x+20) != slide(position(v)+20) {
					t.Fatalf("drag offset lost at %d", v)
				}
				if g.value(-100) != 0 || g.value(700) != 1000000 {
					t.Fatal("drag beyond rail")
				}
			}
		}
		for _, v := range scalePoints {
			x := int(position(v))
			for dx := -14; dx <= 14; dx++ {
				g := startGrab(x+dx, row(i)+21, i, 123)
				if g.value(x+dx) != v {
					t.Fatalf("preset %d failed", v)
				}
			}
		}
	}
	last := -1
	for x := railStart * 10; x <= railEnd*10; x++ {
		n := slide(float64(x) / 10)
		if n < last || n > 1000000 {
			t.Fatalf("speed went backwards at %d", x)
		}
		last = n
	}
}

func TestKeyboardAction(t *testing.T) {
	var a controller
	for _, key := range []int{13, 32} {
		for _, id := range []int{sun, moon, minusA, plusA, minusB, plusB, minusC, plusC, minusD, plusD, randomDown, randomUp, choose, langButton, apply} {
			a.focus = id
			if a.keyAction(key) != id {
				t.Fatalf("key %d ignored control %d", key, id)
			}
		}
		for _, id := range []int{sliderA, sliderB, sliderC, sliderD, mini, closeButton} {
			a.focus = id
			if a.keyAction(key) != 0 {
				t.Fatalf("unexpected action for %d", id)
			}
		}
	}
	a.focus = apply
	a.pressed = apply
	if a.keyAction(13) != 0 {
		t.Fatal("double activation")
	}
}

func TestRoundedPixelBoundaries(t *testing.T) {
	previous := screen
	defer func() { screen = previous }()
	screen = &canvas{}
	// Includes nonstandard effective scales when the work area limits height.
	for w := 397; w <= width*4; w++ {
		screen.scale = float64(w) / width
		for edge := 1; edge < height; edge++ {
			p := screen.px(edge)
			left, right := logicalXY(uintptr(p-1) | uintptr(p)<<16)
			if left >= edge || right < edge {
				t.Fatalf("width=%d edge=%d at pixel %d maps to %d and %d", w, edge, p, left, right)
			}
		}
	}
}

func TestNativeRangeClicks(t *testing.T) {
	testWindow(t)
	send := func(h, msg uintptr, x, y int) {
		ui("SendMessageW", h, msg, 0, uintptr(uint16(x))|uintptr(uint16(y))<<16)
	}
	click := func(x, y int) {
		send(window, 0x201, x, y)
		send(window, 0x202, x, y)
	}
	values := func() [4]int {
		return [4]int{app.rate(0), app.rate(1), app.rate(2), app.rate(3)}
	}
	for _, w := range []int{421, 522, 552, 598, 690, 732, 828, 966, 1104, 1242, 1380, 1656} {
		testScale(w)
		px := screen.px
		for d := range 2 {
			b := controls[randomDown+d]
			click(px(b.x), px(b.y))
			if !app.channels[d].random {
				t.Fatalf("width %d missed checkbox %d", w, d)
			}
		}
		app.set(0, 1234)
		app.set(1, 2345)
		app.set(2, 4567)
		app.set(3, 5678)
		want := values()
		for i, ed := range app.edits {
			var r rect
			ui("GetWindowRect", ed, uintptr(unsafe.Pointer(&r)))
			ui("MapWindowPoints", 0, window, uintptr(unsafe.Pointer(&r)), 2)
			b := editBox(i)
			if int(r.l) != px(b.x) || int(r.r) != px(b.x+b.w) || int(r.t) != px(row(i)-10) || int(r.b) != px(row(i)+12) {
				t.Fatalf("width %d row %d native rectangle %+v disagrees with edit box", w, i, r)
			}
			for _, x := range []int{int(r.l), int(r.r) - 1} {
				for _, y := range []int{px(b.y), px(b.y+b.h) - 1} {
					click(x, y)
				}
				for _, y := range []int{0, int(r.b-r.t) / 2, int(r.b-r.t) - 1} {
					send(ed, 0x201, x-int(r.l), y)
					send(ed, 0x202, x-int(r.l), y)
				}
			}
			y := px(row(i))
			// A press on one button and release on the next must cancel.
			send(window, 0x201, int(r.l)-1, y)
			send(window, 0x202, int(r.r), y)
			x := int(math.Round(position(want[i]) * screen.scale))
			for _, dx := range []int{-px(8), 0, px(8)} {
				click(x+dx, y)
			}
			if values() != want || app.pressed != 0 || app.problem != nil {
				t.Fatalf("width %d row %d field or thumb changed values %v to %v", w, i, want, values())
			}
			click(int(r.l)-1, y)
			if app.rate(i) != bump(want[i], -1) {
				t.Fatalf("width %d row %d missed minus", w, i)
			}
			app.set(i, want[i])
			click(int(r.r), y)
			if app.rate(i) != bump(want[i], 1) {
				t.Fatalf("width %d row %d missed plus", w, i)
			}
			app.set(i, want[i])
		}
		for _, pt := range [][2]int{{0, 0}, {width - 1, height - 1}, {10, 255}, {46, 200}, {277, 205}, {138, row(0) + 20}, {359, row(1)}, {385, 357}, {520, 605}, {277, 635}, {277, 686}} {
			x, y := px(pt[0]), px(pt[1])
			click(x, y)
			if app.focus != 0 || app.pressed != 0 || app.job != nil || app.problem != nil || values() != want {
				t.Fatalf("width %d blank click at %v triggered a control", w, pt)
			}
		}
		for d := range 2 {
			b := controls[randomDown+d]
			click(px(b.x+b.w)-1, px(b.y+b.h)-1)
			if app.channels[d].random {
				t.Fatalf("width %d failed to leave random mode", w)
			}
		}
		if app.rate(0) != 2000 || app.rate(1) != 500 {
			t.Fatal("lost fixed limits")
		}
	}
}
