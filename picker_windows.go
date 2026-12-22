package main

import "unsafe"

func (a *controller) tr(id string) string { return words[id][a.lang] }

func languageBox(i int) box {
	return box{24 + (i%2)*257, 80 + (i/2)*86, 247, 70}
}

func (a *controller) languageMenu(show bool, lang int) {
	a.menu = show
	a.hover = 0
	ui("SetFocus", window)
	if show {
		a.focus = langBase + a.lang
	} else {
		a.focus = langButton
		changed := a.lang != lang
		a.lang = lang
		for i, ed := range a.edits {
			if v, err := a.read(i); changed && err == nil {
				ui("SetWindowTextW", ed, uintptr(unsafe.Pointer(str(a.rateString(v)))))
			}
		}
	}
	a.showEdits()
	a.redraw()
}

func (c *canvas) languageGrid(p palette) {
	for i, name := range names {
		b := languageBox(i)
		fill, ink, border := p.layer, p.ink, p.edge
		if i == app.lang {
			fill, ink, border = p.soft, p.accent, p.accent
		}
		if app.hover == langBase+i || app.focus == langBase+i {
			border = p.accent
		}
		c.panel(b, 9, border, fill)
		c.text(b.x+8, b.y+b.h/2, 35, codes[i], 12, 600, p.muted, center)
		c.text(b.x+49, b.y+b.h/2, 172, name, 15, 600, ink, left)
		if i == app.lang {
			x, y := float64(b.x+228), float64(b.y+b.h/2)
			c.path(2, p.accent, x-5, y, x-1, y+4, x+6, y-4)
		}
	}
}
