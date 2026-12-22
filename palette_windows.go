package main

type palette struct {
	bg, layer, surface, edge, grid, ink, secondary, muted, accent, soft, onAccent, alert, bad, thumb, upload color
}

var night = palette{
	0x0f1115, 0x171a20, 0x21252e, 0x2d333e, 0x343a45, 0xf5f7fb, 0xc1c8d4, 0x99a3b3,
	0x5be4bb, 0x173a34, 0x08251e, 0xffc173, 0xff8791, 0xf2fffb, 0x85bfff,
}
var day = palette{
	0xf6f8fa, 0xffffff, 0xeaf0f3, 0xd7dfe4, 0xc7d2da, 0x14202b, 0x3a4a58, 0x556777,
	0x007a61, 0xd7f4eb, 0xffffff, 0x92530b, 0xb42d46, 0xffffff, 0x2167b5,
}

func (c *canvas) panel(r box, bend int, edge, bg color) {
	c.box(r, bend, edge)
	r.x++
	r.y++
	r.w -= 2
	r.h -= 2
	c.box(r, max(0, bend-1), bg)
}
