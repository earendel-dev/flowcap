package main

// Each horizontal segment is one second of the actual limit schedule.
// Each direction has its own vertical scale, from zero to its upper limit.
func (c *canvas) graph(y int, ch channel, p palette) {
	const x, step, horizon = 264, 16, 15
	top, bottom := float64(y+48), float64(y+86)
	for j := 0; j <= horizon; j += 3 {
		xx := float64(x + j*step)
		c.line(xx, top, xx, bottom, 1, p.edge)
	}
	for j := 0; j <= 2; j++ {
		h := top + float64(j)*(bottom-top)/2
		c.line(x, h, x+horizon*step, h, 1, p.edge)
	}
	_, hi := ch.bounds()
	at := func(j int) float64 {
		v := ch.at(app.second + uint64(j))
		return bottom - 3 - float64(v)/float64(max(1, hi))*(bottom-top-8)
	}
	h := at(0)
	ink := p.accent
	if hi == 0 {
		h = (top + bottom) / 2
		ink = p.muted
	}
	for j := 0; j < horizon; j++ {
		xx := float64(x + j*step)
		next := h
		if hi > 0 {
			next = at(j + 1)
			for k := 0; k < 12; k++ {
				band := (bottom - h) / 12
				c.rounded(xx, h+band*float64(k), step, band+0.5, 0, mix(p.layer, ink, .20-float64(k)*.015))
			}
		}
		c.path(1.9, ink, xx, h, xx+step, h, xx+step, next)
		if j == 0 {
			c.dot(x, h, 7, mix(p.layer, ink, .22))
			c.dot(x, h, 4.5, ink)
			c.dot(x, h, 2, p.layer)
		}
		h = next
	}
	label := "preview"
	if app.running {
		label = "now"
	}
	c.text(x, y+99, 108, app.tr(label), 12, 500, p.muted, left)
	c.text(x+116, y+99, 124, app.tr("future"), 12, 500, p.muted, right)
}

func (c *canvas) direction(d int, p palette) {
	y := cardY(d)
	c.panel(box{24, y, 504, 223}, 15, p.edge, p.layer)
	title, sign := "download", 1.
	if d == 1 {
		title, sign = "upload", -1
		p.accent = p.upload
		p.soft = mix(p.layer, p.accent, .17)
	}
	h := float64(y + 25)
	c.path(2.1, p.accent, 52, h-8*sign, 52, h+7*sign)
	c.path(2.1, p.accent, 46, h+sign, 52, h+7*sign, 58, h+sign)
	c.text(68, y+25, 175, app.tr(title), 17, 600, p.ink, left)
	id := randomDown + d
	edge, text := p.muted, p.secondary
	if app.hover == id || app.focus == id {
		c.box(controls[id], 8, p.surface)
		edge, text = p.accent, p.ink
	}
	if app.job != nil {
		text = p.muted
	}
	ch, _, err := app.readChannel(d)
	b := box{264, y + 16, 18, 18}
	if ch.random {
		c.box(b, 5, p.accent)
		c.path(2, p.onAccent, 268.5, h, 272, h+3.5, 278, h-3.5)
	} else {
		c.panel(b, 5, edge, p.layer)
	}
	c.text(292, y+25, 215, app.tr("random"), 15, 600, text, left)
	value := "—"
	if err == nil {
		v := ch.at(app.second)
		value = app.rateString(v)
		if v == 0 {
			value = "∞"
		}
		c.graph(y, ch, p)
	}
	n := c.text(43, y+64, 143, value, 38, 600, p.ink, left)
	if value != "∞" && err == nil {
		c.text(51+n, y+71, 62, app.tr("unit"), 15, 600, p.accent, left)
	}
	if ch.random {
		hh := float64(y + 98)
		c.ring(51, hh, 6.3, 6.3, 1.3, p.muted)
		c.path(1.2, p.muted, 51, hh-4, 51, hh, 54, hh+2)
		c.text(65, y+98, 180, app.tr("every"), 13, 500, p.muted, left)
	} else {
		c.text(44, y+98, 200, app.tr("fixed"), 13, 500, p.muted, left)
	}
	c.rateRow(d, p)
	if ch.random {
		c.rateRow(d+2, p)
		return
	}
	for j, v := range presets {
		b := presetBox(d, j)
		id := presetBase + d*len(presets) + j
		bg, border, ink := p.layer, p.edge, p.secondary
		if err == nil && v == ch.fixed {
			bg, border, ink = p.soft, mix(p.soft, p.accent, .55), p.accent
		}
		if app.hover == id || app.focus == id {
			border, ink = p.accent, p.accent
		}
		c.panel(b, 8, border, bg)
		label := app.rateString(v)
		if v == 0 {
			label = "∞"
		}
		c.text(b.x, b.y+b.h/2, b.w, label, 14, 600, ink, center)
	}
}
