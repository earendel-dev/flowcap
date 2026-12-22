package main

import (
	"math"
	"runtime"
	"strings"
	"unicode"

	"syscall"

	"unsafe"
)

var (
	user   = systemLib("user32.dll")
	gdi    = systemLib("gdi32.dll")
	kernel = syscall.NewLazyDLL("kernel32.dll")
)

func str(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

var uiProcs = map[string]*syscall.LazyProc{}
var gdProcs = map[string]*syscall.LazyProc{}

// The graphics functions run on one locked thread.
//
//go:uintptrescapes
func ui(k string, a ...uintptr) uintptr {
	p := uiProcs[k]
	if p == nil {
		p = user.NewProc(k)
		uiProcs[k] = p
	}
	r, _, _ := p.Call(a...)
	return r
}

//go:uintptrescapes
func gd(k string, a ...uintptr) uintptr {
	p := gdProcs[k]
	if p == nil {
		p = gdi.NewProc(k)
		gdProcs[k] = p
	}
	r, _, _ := p.Call(a...)
	return r
}

type rect struct{ l, t, r, b int32 }
type xy struct{ x, y int32 }
type box struct{ x, y, w, h int }

func (b box) contains(x, y int) bool { return x >= b.x && y >= b.y && x < b.x+b.w && y < b.y+b.h }

type color uint32

func (c color) bgr() uintptr { return uintptr(c>>16 | (c & 0xff00) | (c&255)<<16) }
func mix(a, b color, p float64) color {
	if p >= 1 {
		return b
	}
	if p <= 0 {
		return a
	}
	n := uint32(p*256 + .5)
	m := 256 - n
	rb := (uint32(a)&0xff00ff)*m + (uint32(b)&0xff00ff)*n
	green := (uint32(a)&0xff00)*m + (uint32(b)&0xff00)*n
	return color(((rb >> 8) & 0xff00ff) | ((green >> 8) & 0xff00))
}

type fontKey struct {
	size, weight int
	name         string
}
type canvas struct {
	dc, bm, prev uintptr
	w, h         int
	scale        float64
	buf          []color
	fonts        map[fontKey]uintptr
}

func makeCanvas(w, h int) *canvas {
	c := &canvas{w: w, h: h, scale: float64(w) / width, fonts: make(map[fontKey]uintptr)}
	c.dc = gd("CreateCompatibleDC", 0)
	info := [11]uint32{40, uint32(w), uint32(-h), 1 | (32 << 16)}
	var base unsafe.Pointer
	c.bm = gd("CreateDIBSection", c.dc, uintptr(unsafe.Pointer(&info[0])), 0, uintptr(unsafe.Pointer(&base)), 0, 0)
	if base == nil || c.dc == 0 {
		panic("DIB")
	}
	c.prev = gd("SelectObject", c.dc, c.bm)
	c.buf = unsafe.Slice((*color)(base), w*h)
	gd("SetBkMode", c.dc, 1)
	return c
}
func (c *canvas) close() {
	gd("SelectObject", c.dc, c.prev)
	gd("DeleteObject", c.bm)
	gd("DeleteDC", c.dc)
	for _, f := range c.fonts {
		gd("DeleteObject", f)
	}
	c.buf = nil
}
func (c *canvas) px(n int) int { return int(math.Round(c.scale * float64(n))) }
func (c *canvas) fill(k color) {
	for i := range c.buf {
		c.buf[i] = k
	}
}
func (c *canvas) box(b box, r int, k color) {
	c.rounded(float64(b.x), float64(b.y), float64(b.w), float64(b.h), float64(r), k)
}
func (c *canvas) rounded(x, y, w, h, r float64, k color) {
	s := c.scale
	x *= s
	y *= s
	w *= s
	h *= s
	r = min(r*s, w/2, h/2)
	if w <= 0 || h <= 0 {
		return
	}
	x1, x2 := max(0, int(x)), min(c.w, int(math.Ceil(x+w)))
	for j := max(0, int(y)); j < min(c.h, int(math.Ceil(y+h))); j++ {
		yy := float64(j) + .5
		dy := max(0.0, math.Abs(yy-(y+h*.5))-(h*.5-r))
		left, right := x, x+w
		if dy > 0 {
			d := r - math.Sqrt(max(0.0, r*r-dy*dy))
			left += d
			right -= d
		}
		v := min(1., yy-y+.5, y+h-yy+.5)
		row := c.buf[j*c.w : (j+1)*c.w]
		for i := max(x1, int(left)); i < min(x2, int(math.Ceil(right))); i++ {
			a := min(v, float64(i)+1-left, right-float64(i))
			if a >= 1 {
				row[i] = k
			} else {
				row[i] = mix(row[i], k, a)
			}
		}
	}
}
func (c *canvas) dot(x, y, r float64, k color) { c.line(x, y, x, y, r*2, k) }
func (c *canvas) line(x0, y0, x1, y1, t float64, k color) {
	s := c.scale
	x0 *= s
	x1 *= s
	y0 *= s
	y1 *= s
	r := t*s/2 + .5
	dx, dy := x1-x0, y1-y0
	den := dx*dx + dy*dy
	limit := r * r
	for y := max(0, int(min(y0, y1)-r)); y < min(c.h, int(math.Ceil(max(y0, y1)+r))); y++ {
		for x := max(0, int(min(x0, x1)-r)); x < min(c.w, int(math.Ceil(max(x0, x1)+r))); x++ {
			a, b := float64(x)+.5-x0, float64(y)+.5-y0
			if den > 0 {
				u := min(1., max(0., (a*dx+b*dy)/den))
				a -= u * dx
				b -= u * dy
			}
			d := a*a + b*b
			if d >= limit {
				continue
			}
			i := y*c.w + x
			c.buf[i] = mix(c.buf[i], k, r-math.Sqrt(d))
		}
	}
}
func (c *canvas) path(t float64, k color, pts ...float64) {
	for i := 2; i < len(pts); i += 2 {
		c.line(pts[i-2], pts[i-1], pts[i], pts[i+1], t, k)
	}
}
func (c *canvas) ring(x, y, rx, ry, t float64, k color) {
	a, b := x+rx, y
	for i := 1; i <= 36; i++ {
		p := math.Pi * 2 * float64(i) / 36
		u, v := x+rx*math.Cos(p), y+ry*math.Sin(p)
		c.line(a, b, u, v, t, k)
		a, b = u, v
	}
}
func (c *canvas) font(s string, size, weight int) fontKey {
	name := "Segoe UI"
	if weight >= 600 && weight < 700 {
		name = "Segoe UI Semibold"
	}
	switch {
	case strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Thai, r) }) >= 0:
		name = "Leelawadee UI"
	case strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Hangul, r) }) >= 0:
		name = "Malgun Gothic"
	case strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) }) >= 0 || s == "日本語":
		name = "Yu Gothic UI"
	case strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0:
		name = "Microsoft YaHei UI"
		if app.lang == 5 || strings.Contains(s, "台灣") {
			name = "Microsoft JhengHei UI"
		} else if app.lang == 7 {
			name = "Yu Gothic UI"
		}
	}
	return fontKey{c.px(size), weight, name}
}
func (c *canvas) selectFont(key fontKey) {
	h := c.fonts[key]
	if h == 0 {
		h = gd("CreateFontW", uintptr(-key.size), 0, 0, 0, uintptr(key.weight), 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(str(key.name))))
		c.fonts[key] = h
	}
	gd("SelectObject", c.dc, h)
}

const (
	left   = 0
	center = 1
	right  = 2
)

// Text is vertically centered. Return the advance in logical pixels.
func (c *canvas) text(x, y, w int, s string, size, weight int, k color, align int) int {
	if s == "" || w <= 0 {
		return 0
	}
	u, _ := syscall.UTF16FromString(s)
	var sz xy
	for {
		c.selectFont(c.font(s, size, weight))
		gd("GetTextExtentPoint32W", c.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
		if int(sz.x) <= c.px(w) || size <= 11 {
			break
		}
		size--
	}

	gd("SetTextColor", c.dc, k.bgr())
	hh := max(c.px(24), int(sz.y)+2)
	yy := c.px(y) - hh/2
	r := rect{int32(c.px(x)), int32(yy), int32(c.px(x + w)), int32(yy + hh)}
	ui("DrawTextW", c.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&r)), uintptr(0x0800|0x8000|0x24|align))
	runtime.KeepAlive(u)
	return int(math.Ceil(float64(sz.x) / c.scale))
}

func systemLib(name string) *syscall.LazyDLL {
	var path [512]uint16
	n, _, _ := kernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	if n < 1 || n >= uintptr(len(path)) {
		panic("System32")
	}
	return syscall.NewLazyDLL(syscall.UTF16ToString(path[:]) + "\\" + name)
}
