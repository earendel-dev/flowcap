// Command genicon builds the multi-size icon and a minimal AMD64 Windows
// resource object. It has no external dependencies or network access.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"

	"math"
	"os"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func distance(x, y, x1, y1, x2, y2 float64) float64 {
	dx, dy := x2-x1, y2-y1
	t := min(1., max(0., ((x-x1)*dx+(y-y1)*dy)/(dx*dx+dy*dy)))
	u, v := x-x1-dx*t, y-y1-dy*t
	return u*u + v*v
}
func sample(x, y float64) color.NRGBA {
	a, b := max(0., math.Abs(x-16)-7), max(0., math.Abs(y-16)-7)
	if a*a+b*b > 81 {
		return color.NRGBA{}
	}
	for _, ln := range [][4]float64{{10, 8, 10, 23}, {5.5, 18.5, 10, 23}, {14.5, 18.5, 10, 23}, {22, 24, 22, 9}, {17.5, 13.5, 22, 9}, {26.5, 13.5, 22, 9}} {
		if distance(x, y, ln[0], ln[1], ln[2], ln[3]) < 2.25 {
			return color.NRGBA{10, 25, 43, 255}
		}
	}
	p := (x + y) / 64
	return color.NRGBA{uint8(132 - 87*p), uint8(246 - 37*p), uint8(198 - 13*p), 255}
}
func pngIcon(size int) []byte {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := 32. / float64(size)
	const aa = 6
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var rr, gg, bb, count int
			for dy := range aa {
				for dx := range aa {
					k := sample((float64(x)+(float64(dx)+.5)/aa)*scale, (float64(y)+(float64(dy)+.5)/aa)*scale)
					if k.A != 0 {
						rr += int(k.R)
						gg += int(k.G)
						bb += int(k.B)
						count++
					}
				}
			}
			if count > 0 {
				dst.SetNRGBA(x, y, color.NRGBA{uint8(rr / count), uint8(gg / count), uint8(bb / count), uint8(255 * count / (aa * aa))})
			}
		}
	}
	var buf bytes.Buffer
	check(png.Encode(&buf, dst))
	return buf.Bytes()
}

var le = binary.LittleEndian

func put16(data []byte, i, val int) { le.PutUint16(data[i:], uint16(val)) }
func put32(data []byte, i, val int) { le.PutUint32(data[i:], uint32(val)) }
func ico(sizes []int, imgs [][]byte, group bool) []byte {
	stride := 16
	if group {
		stride = 14
	}
	out := make([]byte, 6+stride*len(sizes))
	put16(out, 2, 1)
	put16(out, 4, len(sizes))
	for i, size := range sizes {
		pos := 6 + i*stride
		out[pos] = byte(size)
		out[pos+1] = byte(size)
		put16(out, pos+4, 1)
		put16(out, pos+6, 32)
		put32(out, pos+8, len(imgs[i]))
		if group {
			put16(out, pos+12, i+1)
		} else {
			put32(out, pos+12, len(out))
			out = append(out, imgs[i]...)
		}
	}
	return out
}

// The resource directory contains RT_ICON images and one RT_GROUP_ICON.
// Each data entry has an IMAGE_REL_AMD64_ADDR32NB relocation into .rsrc.
func object(imgs [][]byte, group []byte) []byte {
	count := len(imgs)
	offIcons := 32
	offGroups := offIcons + 16 + 8*count
	offLang := offGroups + 24
	rs := make([]byte, offLang+40*(count+1))
	dir := func(i, n int) { put16(rs, i+14, n) }
	entry := func(i, key, offset int) { put32(rs, i, key); put32(rs, i+4, offset|0x80000000) }
	dir(0, 2)
	entry(16, 3, offIcons)
	entry(24, 14, offGroups)
	dir(offIcons, count)
	dir(offGroups, 1)
	var reloc []byte
	for j, blob := range append(imgs, group) {
		lang := offLang + 40*j
		if j == count {
			entry(offGroups+16, 1, lang)
		} else {
			entry(offIcons+16+j*8, j+1, lang)
		}
		dir(lang, 1)
		put32(rs, lang+20, lang+24)
		put32(rs, lang+24, len(rs))
		put32(rs, lang+28, len(blob))
		rr := make([]byte, 10)
		put32(rr, 0, lang+24)
		put16(rr, 8, 3)
		reloc = append(reloc, rr...)
		rs = append(rs, blob...)
		for len(rs)%4 != 0 {
			rs = append(rs, 0)
		}
	}
	header := make([]byte, 60)
	put16(header, 0, 0x8664)
	put16(header, 2, 1)
	put32(header, 8, 60+len(rs)+len(reloc))
	put32(header, 12, 1)
	copy(header[20:], ".rsrc")
	put32(header, 36, len(rs))
	put32(header, 40, 60)
	put32(header, 44, 60+len(rs))
	put16(header, 52, count+1)
	put32(header, 56, 0x40000040)
	symbol := make([]byte, 22)
	copy(symbol, ".rsrc")
	put16(symbol, 12, 1)
	symbol[16] = 3
	put32(symbol, 18, 4)
	return bytes.Join([][]byte{header, rs, reloc, symbol}, nil)
}
func main() {
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}
	var imgs [][]byte
	for _, n := range sizes {
		imgs = append(imgs, pngIcon(n))
	}
	check(os.MkdirAll("assets", 0755))
	check(os.WriteFile("assets/flowcap.png", imgs[len(imgs)-1], 0644))
	check(os.WriteFile("assets/flowcap.ico", ico(sizes, imgs, false), 0644))
	check(os.WriteFile("icon_windows_amd64.syso", object(imgs, ico(sizes, imgs, true)), 0644))
}
