package main

import "math"

const (
	version = "1.0.0"
	width   = 552
	height  = 708
)

const (
	sun = 1 + iota
	moon
	mini
	closeButton
	choose
	randomDown
	randomUp
	sliderA
	minusA
	plusA
	sliderB
	minusB
	plusB
	sliderC
	minusC
	plusC
	sliderD
	minusD
	plusD
	apply
	langButton
	backButton
	editA
	editB
	editC
	editD
	presetBase
	langBase = presetBase + 2*len(presets)
)

const railStart, railEnd = 120, 340

// Rows 0 and 1 hold the fixed limits or minima. Rows 2 and 3 replace
// the preset buttons with the corresponding maxima in random mode.
func cardY(d int) int { return 128 + 235*d }
func row(i int) int   { return cardY(i%2) + 133 + 48*(i/2) }

var presets = [...]int{0, 500, 2000, 10000, 100000}

func presetBox(d, n int) box { return box{44 + 94*n, cardY(d) + 174, 88, 33} }

var controls = map[int]box{
	langButton: {272, 13, 83, 34},
	sun:        {368, 13, 37, 34}, moon: {405, 13, 37, 34},
	mini: {461, 10, 38, 40}, closeButton: {501, 10, 38, 40},
	choose:     {24, 69, 504, 46},
	randomDown: {255, cardY(0) + 8, 255, 34},
	randomUp:   {255, cardY(1) + 8, 255, 34},
	sliderA:    rail(0), sliderB: rail(1),
	minusA: stepBox(0, 0), minusB: stepBox(1, 0),
	plusA: stepBox(0, 1), plusB: stepBox(1, 1),
	editA: editBox(0), editB: editBox(1),
	apply: {24, 636, 504, 50},
}

func rail(i int) box    { return box{railStart - 16, row(i) - 16, railEnd - railStart + 33, 48} }
func rateBox(i int) box { return box{362, row(i) - 20, 146, 40} }
func stepBox(i, side int) box {
	b := rateBox(i)
	return box{b.x + side*(b.w-33), b.y, 33, b.h}
}
func editBox(i int) box {
	b := rateBox(i)
	return box{b.x + 33, b.y, b.w - 66, b.h}
}

func isSlider(id int) bool { return id >= sliderA && id <= sliderD && (id-sliderA)%3 == 0 }
func isEdit(id int) bool   { return id >= editA && id <= editD }
func isStep(id int) bool   { return id >= minusA && id <= plusD && !isSlider(id) }

// Equal travel for each decade starting at 100 kbit/s.
var scalePoints = [...]int{0, 100, 1000, 10000, 100000, 1000000}

const segment = (railEnd - railStart) / (len(scalePoints) - 1)

func position(k int) float64 {
	for i, b := range scalePoints[1:] {
		if k <= b {
			a := scalePoints[i]
			return float64(railStart) + (float64(i)+float64(k-a)/float64(b-a))*float64(segment)
		}
	}
	return railEnd
}
func slide(x float64) int {
	if x <= railStart {
		return 0
	}
	if x >= railEnd {
		return 1000000
	}
	t := (x - railStart) / float64(segment)
	if knot := math.Round(t); knot > 0 && knot < float64(len(scalePoints)-1) && math.Abs(t-knot)*float64(segment) <= 1.5 {
		return scalePoints[int(knot)]
	}
	i := int(t)
	step := max(1, scalePoints[i+1]/50)
	raw := float64(scalePoints[i]) + (t-float64(i))*float64(scalePoints[i+1]-scalePoints[i])
	return int(math.Round(raw/float64(step))) * step
}

// A press on the thumb preserves its exact value and the grab offset.
// Track clicks jump immediately. A release at the original point restores
// even a typed value that is between two representable slider positions.
type grab struct {
	x, initial int
	center     float64
	onThumb    bool
}

func startGrab(x, y, i, value int) grab {
	// The labels below the rail double as exact speed presets.
	if y-row(i) >= 12 {
		j := min(len(scalePoints)-1, max(0, (x-railStart+segment/2)/segment))
		return grab{x, scalePoints[j], position(scalePoints[j]), true}
	}
	c := position(value)
	return grab{x, value, c, math.Hypot(float64(x)-c, float64(y-row(i))) <= 11}
}

func (g grab) value(x int) int {
	if !g.onThumb {
		return slide(float64(x))
	}
	dx := x - g.x
	if dx >= -1 && dx <= 1 {
		return g.initial
	}
	return slide(g.center + float64(dx))
}

func (a *controller) hit(x, y int) int {
	if a.menu {
		for _, id := range []int{mini, closeButton} {
			if controls[id].contains(x, y) {
				return id
			}
		}
		if (box{17, 12, 38, 36}).contains(x, y) {
			return backButton
		}
		for i := range locales {
			if languageBox(i).contains(x, y) {
				return langBase + i
			}
		}
		return 0
	}
	for id, b := range controls {
		if a.job != nil && ((id >= choose && id < apply) || isEdit(id)) {
			continue
		}
		if id == apply && a.stopping {
			continue
		}
		if b.contains(x, y) {
			if id == sliderA || id == sliderB {
				i := (id - sliderA) / 3
				if a.channels[i].random && y >= row(i)+12 {
					continue // No preset labels under the minimum slider.
				}
			}
			return id
		}
	}
	if a.job == nil {
		for d, ch := range a.channels {
			if !ch.random {
				for n := range presets {
					if presetBox(d, n).contains(x, y) {
						return presetBase + d*len(presets) + n
					}
				}
				continue
			}
			i := d + 2
			switch {
			case rail(i).contains(x, y):
				return sliderA + 3*i
			case editBox(i).contains(x, y):
				return editA + i
			case stepBox(i, 0).contains(x, y):
				return minusA + 3*i
			case stepBox(i, 1).contains(x, y):
				return plusA + 3*i
			}
		}
	}
	return 0
}

func (a *controller) drag(x int) {
	if !a.menu && a.job == nil && isSlider(a.pressed) {
		i := (a.pressed - sliderA) / 3
		next := a.grab.value(x)
		if current, err := a.read(i); err != nil || current != next {
			a.adjust(i, next)
		}
	}
}
