package main

import "math"

func (c *canvas) head(p palette) {
	if !app.menu {
		c.rounded(24, 15, 31, 31, 9, p.accent)
		c.path(2.8, p.onAccent, 34, 23, 34, 38)
		c.path(2.8, p.onAccent, 29.5, 33.5, 34, 38, 38.5, 33.5)
		c.path(2.8, p.onAccent, 45, 38, 45, 23)
		c.path(2.8, p.onAccent, 40.5, 27.5, 45, 23, 49.5, 27.5)
		n := c.text(65, 30, 155, "flowcap", 21, 700, p.ink, left)
		c.text(65+n+9, 32, 60, version, 13, 600, p.muted, left)
		if app.hover == langButton || app.focus == langButton {
			c.box(controls[langButton], 8, p.surface)
		}
		c.ring(290, 30, 8, 8, 1.25, p.secondary)
		c.ring(290, 30, 3.6, 8, 1.1, p.secondary)
		c.line(282, 30, 298, 30, 1.1, p.secondary)
		c.text(302, 30, 29, codes[app.lang], 13, 600, p.ink, center)
		c.path(1.45, p.secondary, 335, 28, 339, 32, 343, 28)
		c.panel(box{368, 13, 74, 34}, 10, p.edge, p.layer)
		x := 406
		a, b, cut := p.muted, p.ink, p.grid
		if p == day {
			x = 371
			a, b, cut = p.ink, p.muted, p.layer
		}
		c.box(box{x, 16, 33, 28}, 7, p.grid)
		if app.hover == sun || app.focus == sun {
			a = p.accent
		}
		if app.hover == moon || app.focus == moon {
			b = p.accent
		}
		c.ring(387, 30, 4, 4, 1.6, a)
		for j := range 8 {
			t := math.Pi * .25 * float64(j)
			cs, sn := math.Cos(t), math.Sin(t)
			c.line(387+cs*6.4, 30+sn*6.4, 387+cs*8.6, 30+sn*8.6, 1.6, a)
		}
		c.dot(422, 30, 8, b)
		c.dot(425.5, 26.5, 7.4, cut)
	} else {
		if app.hover == backButton {
			c.box(box{17, 12, 38, 36}, 9, p.surface)
		}
		c.path(1.9, p.ink, 37, 23, 30, 30, 37, 37)
		c.line(30, 30, 46, 30, 1.9, p.ink)
		c.text(66, 30, 380, app.tr("lang"), 20, 600, p.ink, left)
	}
	if app.hover == mini {
		c.box(controls[mini], 9, p.surface)
	}
	if app.hover == closeButton {
		c.box(controls[closeButton], 9, mix(p.bg, p.bad, .25))
	}
	c.line(474, 31, 486, 31, 1.5, p.secondary)
	c.line(514, 24, 526, 36, 1.5, p.secondary)
	c.line(526, 24, 514, 36, 1.5, p.secondary)
}

func (c *canvas) rateRow(i int, p palette) {
	y := row(i)
	h := float64(y)
	random := app.channels[i%2].random
	label := "speed"
	if random {
		label = "low"
		if i >= 2 {
			label = "high"
		}
	}
	ink := p.accent
	if app.job != nil {
		ink = p.muted
	}
	c.text(44, y, 62, app.tr(label), 14, 600, p.secondary, left)
	x := position(app.rate(i))
	c.line(railStart, h, railEnd, h, 5, p.grid)
	c.line(railStart, h, x, h, 5, ink)
	for _, v := range scalePoints[1:5] {
		c.dot(position(v), h, 1.45, p.muted)
	}
	if app.hover == sliderA+3*i || app.pressed == sliderA+3*i || app.focus == sliderA+3*i {
		c.ring(x, h, 11, 11, 2, p.soft)
	}
	c.dot(x, h, 9, ink)
	c.dot(x, h, 5, p.thumb)
	if !random || i >= 2 {
		for _, v := range scalePoints {
			cx := int(math.Round(position(v)))
			if random && v == 0 {
				v = 1
			}
			c.text(cx-20, y+21, 40, app.rateString(v), 11, 400, p.muted, center)
		}
	}
	edge := p.edge
	if app.edits[i] != 0 && ui("GetFocus") == app.edits[i] && app.job == nil {
		edge = p.accent
	}
	c.panel(rateBox(i), 9, edge, p.layer)
	for j := range 2 {
		k := p.secondary
		id := minusA + 3*i + j
		b := stepBox(i, j)
		if app.hover == id || app.focus == id {
			k = p.accent
			fill := p.surface
			if app.pressed == id {
				fill = p.soft
			}
			c.box(box{b.x + 2, b.y + 2, b.w - 4, b.h - 4}, 7, fill)
		}
		if app.job != nil {
			k = p.muted
		}
		xx := float64(b.x) + float64(b.w)/2
		c.line(xx-5, h, xx+5, h, 1.7, k)
		if j == 1 {
			c.line(xx, h-5, xx, h+5, 1.7, k)
		}
	}
}

func (c *canvas) draw() {
	p := app.p
	c.fill(p.bg)
	c.head(p)
	if app.menu {
		c.languageGrid(p)
		return
	}
	edge := p.edge
	if app.hover == choose || app.focus == choose {
		edge = p.accent
	}
	c.panel(controls[choose], 10, edge, p.layer)
	c.panel(box{41, 83, 20, 14}, 3, p.secondary, p.layer)
	c.line(51, 97, 51, 101, 1.5, p.secondary)
	c.line(46, 101, 56, 101, 1.5, p.secondary)
	c.path(1.25, p.accent, 44, 91, 48, 91, 50, 87, 53, 94, 55, 91, 58, 91)
	name := app.device.name
	if name == "" {
		name = app.tr("choose")
	}
	c.text(74, 92, 376, name, 16, 600, p.ink, left)
	if app.job == nil {
		c.path(1.7, p.secondary, 502, 90, 507, 95, 512, 90)
	}
	c.direction(0, p)
	c.direction(1, p)
	status, dot := app.tr("idle"), p.muted
	caption, bg := app.tr("start"), p.accent
	if app.job == nil && app.device.index == 0 {
		caption = app.tr("choose")
	}
	if app.job != nil {
		status, dot = app.tr("starting"), p.alert
		if app.running {
			status, dot = app.tr("active"), p.accent
		}
		caption = app.tr("stop")
		bg = p.surface
		if app.stopping {
			status, dot = app.tr("stopping"), p.alert
			caption = status
		}
	} else if app.problem != nil {
		status, dot = app.problemText(), p.bad
	}
	c.dot(29, 611, 4.5, dot)
	span := 504 - 18
	if app.problem == nil && (!app.channels[0].random || !app.channels[1].random) {
		c.text(321, 611, 207, app.tr("unlimited"), 14, 400, p.muted, right)
		span = 290
	}
	c.text(42, 611, span, status, 15, 600, dot, left)
	if app.hover == apply {
		bg = mix(bg, p.ink, .09)
	}
	if app.pressed == apply {
		bg = mix(bg, p.bg, .18)
	}
	ink := p.onAccent
	if app.job != nil {
		ink = p.bad
		if app.stopping {
			ink = p.muted
		}
	}
	b := controls[apply]
	c.box(b, 11, bg)
	if app.focus == apply {
		c.panel(box{b.x + 3, b.y + 3, b.w - 6, b.h - 6}, 9, ink, bg)
	}
	c.text(b.x, b.y+b.h/2, b.w, caption, 17, 600, ink, center)
}
