package main

import (
	"strings"
	"testing"
	"time"
)

func TestRandomLimits(t *testing.T) {
	ch := channel{fixed: 3456, low: 1750, high: 1752, random: true, seed: 19}
	seen := map[int]bool{}
	for i := range uint64(1000) {
		v := ch.at(i)
		if v < ch.low || v > ch.high || v != ch.at(i) {
			t.Fatalf("second %d: unexpected limit %d", i, v)
		}
		seen[v] = true
	}
	if len(seen) != 3 {
		t.Fatal("both endpoints must be reachable")
	}
	ch.high = ch.low
	if ch.at(1) != ch.low {
		t.Fatal("equal bounds")
	}
	ch.random = false
	if ch.at(10) != ch.fixed {
		t.Fatal("fixed limit changed")
	}
	ch.fixed = 0
	if ch.at(5) != 0 {
		t.Fatal("unlimited direction was throttled")
	}
}

func TestApplySettings(t *testing.T) {
	cfg := settings{
		device: adapter{index: 23, luid: ^uint64(0)},
		channels: [2]channel{
			{low: 1, high: maxRate, random: true, seed: ^uint64(0)},
			{low: 10, high: 300, seed: 1234},
		},
		light: true, lang: 4,
	}
	args := strings.Fields(cfg.args())
	got, ok := parseApply(args)
	if !ok || got != cfg {
		t.Fatalf("settings changed on elevation: %+v", got)
	}
	if !strings.HasSuffix(got.filter(), " and inbound") {
		t.Fatal(got.filter())
	}
	got.channels[0].random, got.channels[1].random = false, true
	if !strings.HasSuffix(got.filter(), " and outbound") {
		t.Fatal(got.filter())
	}
	got.channels[0].random = true
	if strings.Contains(got.filter(), "bound") {
		t.Fatal(got.filter())
	}
	for pos, v := range map[int]string{0: "--other", 1: "0", 2: "-1", 3: "no", 4: "13", 5: "1000001", 6: "0", 7: "-2", 8: "yes", 9: "not-a-number", 11: "301", 12: "1000001"} {
		bad := strings.Fields(cfg.args())
		bad[pos] = v
		if _, ok := parseApply(bad); ok {
			t.Fatalf("accepted argument %d = %q", pos, v)
		}
	}
	if _, ok := parseApply(args[:len(args)-1]); ok {
		t.Fatal("accepted partial settings")
	}
}

func TestScheduledPacketAcrossSeconds(t *testing.T) {
	ch := channel{low: 1, high: 8, random: true, seed: 41}
	start := time.Now()
	schedule := link{limit: ch, start: start}
	for _, size := range []int{1, 100, 1500, 65575} {
		for _, offset := range []time.Duration{0, 100 * time.Millisecond, 999 * time.Millisecond, 3 * time.Second} {
			from := start.Add(offset)
			due := schedule.deadline(from, size)
			// Integrate the displayed limits over the scheduled interval.
			var served time.Duration
			for now := from; now.Before(due); {
				sec := now.Sub(start) / time.Second
				until := start.Add((sec + 1) * time.Second)
				if until.After(due) {
					until = due
				}
				served += until.Sub(now) * time.Duration(ch.at(uint64(sec)))
				now = until
			}
			if diff := time.Duration(size)*8*time.Millisecond - served; diff < 0 || diff >= time.Duration(ch.high) {
				t.Fatalf("%d bytes at %v: mismatch %d", size, offset, diff)
			}
		}
	}
	// Exercise the actual queue. It must pace using the same schedule as
	// the preview, even when a packet spans multiple one-second slots.
	var l link
	l.init(ch, start)
	l.next = start.Add(100 * time.Millisecond)
	before := l.next
	l.enqueue([10]uint64{}, make([]byte, 1500), false)
	if len(l.queue) != 1 {
		t.Fatal("missing scheduled packet")
	}
	p := <-l.queue
	if !p.due.Equal(schedule.deadline(before, 1500)) || !p.due.Equal(l.next) {
		t.Fatal("queued packet ignored the rate schedule")
	}
	l.release(p.data)
}

func TestRandomEditor(t *testing.T) {
	testWindow(t)
	app.set(0, 7625)
	app.action(randomDown)
	app.adjust(0, 9000)
	if app.rate(2) != 9000 {
		t.Fatal("upper limit not moved")
	}
	app.adjust(2, 500)
	if app.rate(0) != 500 {
		t.Fatal("lower limit not moved")
	}
	app.adjust(0, 0)
	if app.rate(0) != 1 {
		t.Fatal("random limit reached unlimited")
	}
	app.set(0, 0)
	if _, i, e := app.readChannel(0); i != 0 || e != (report{id: "minimum"}) {
		t.Fatal("accepted zero minimum")
	}
	app.set(0, 1000)
	if _, i, e := app.readChannel(0); i != 2 || e != (report{id: "order"}) {
		t.Fatal("accepted reversed range")
	}
	app.set(2, 1234)
	app.action(randomDown)
	app.languageMenu(true, 0)
	app.languageMenu(false, 4)
	if app.rate(0) != 7625 {
		t.Fatal("lost fixed limit")
	}
	app.action(randomDown)
	if app.rate(0) != 1000 || app.rate(2) != 1234 {
		t.Fatal("lost random range")
	}
	for _, d := range []int{0, 1} {
		if !app.channels[d].random {
			app.action(randomDown + d)
		}
	}
	app.job = &session{}
	for i := range 4 {
		for _, b := range []box{rail(i), editBox(i), stepBox(i, 0), stepBox(i, 1), controls[randomDown+i%2]} {
			if app.hit(b.x+b.w/2, b.y+b.h/2) != 0 {
				t.Fatal("editable while running")
			}
		}
	}
}
