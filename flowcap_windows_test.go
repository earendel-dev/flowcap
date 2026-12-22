package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLimitsAndLocales(t *testing.T) {
	for k, row := range words {
		for i, v := range row {
			if v == "" {
				t.Errorf("missing %s for %s", k, codes[i])
			}
		}
	}
	for lang := range locales {
		a := controller{lang: lang}
		for _, n := range []int{0, 1, 123, 500, 1000, 34567, 999999, 1000000} {
			got, err := parseRate(a.rateString(n))
			if err != nil || got != n {
				t.Fatalf("%s: %d became %d (%v)", codes[lang], n, got, err)
			}
		}
	}
	for _, s := range []string{"", "-1", "0.0001", "1.2.3", "1000.001", "NaN", "1e6"} {
		if _, e := parseRate(s); e == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestInterfaceAndDirection(t *testing.T) {
	for _, tc := range []struct {
		down, up int
		suffix   string
	}{
		{1, 0, " and inbound"}, {0, 1, " and outbound"}, {1, 1, ""},
	} {
		cfg := settings{device: adapter{index: 42}, channels: [2]channel{{fixed: tc.down}, {fixed: tc.up}}}
		if got := cfg.filter(); got != "ifIdx == 42 and !loopback and (ip or ipv6)"+tc.suffix {
			t.Fatal(got)
		}
	}
}

func TestQueueBudgetAndDrain(t *testing.T) {
	var l link
	l.init(channel{fixed: maxRate}, time.Now())
	data := make([]byte, 65575)
	for i := 0; i < packetSlots; i++ {
		// Isolate the byte limit from the normal time limit.
		l.next = time.Time{}
		l.enqueue([10]uint64{uint64(i)}, data, false)
	}
	expected := payloadBudget / len(data)
	if len(l.queue) != expected || l.used.Load() > payloadBudget {
		t.Fatalf("queued %d packets, %d bytes", len(l.queue), l.used.Load())
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	close(stop)
	go func() {
		defer close(done)
		n := 0
		l.send(stop, func(p *packet) error {
			if p.addr[0] != uint64(n) {
				t.Errorf("out of order at %d", n)
			}
			n++
			return nil
		}, func(err error) { t.Error(err) })
		if n != expected+1 {
			t.Errorf("sent %d packets", n)
		}
	}()
	l.enqueue([10]uint64{uint64(expected)}, data, true)
	close(l.queue)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("drain stalled")
	}
	if l.used.Load() != 0 {
		t.Fatal("byte credit not released")
	}
}

func TestPacingAndStop(t *testing.T) {
	var l link
	l.init(channel{fixed: 1}, time.Now())
	before := time.Now()
	l.enqueue([10]uint64{}, make([]byte, 1500), false)
	l.enqueue([10]uint64{}, make([]byte, 1500), false)
	if l.next.Sub(before) < 12*time.Second || len(l.queue) != 1 {
		t.Fatal("unexpected deadline or backlog")
	}
	stop := make(chan struct{})
	close(l.queue)
	done := make(chan struct{})
	go func() {
		defer close(done)
		l.send(stop, func(p *packet) error { return nil }, func(err error) { t.Error(err) })
	}()
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stop waited for the full deadline")
	}
	if l.used.Load() != 0 {
		t.Fatal("buffer still charged")
	}
}

func TestRejectUnexpectedDriverFiles(t *testing.T) {
	dir := t.TempDir()
	if r := verifyFiles(dir); r.id != "library" {
		t.Fatal(r)
	}
	path := filepath.Join(dir, "WinDivert.dll")
	for _, size := range []int{1, 47616, 47617} {
		if e := os.WriteFile(path, make([]byte, size), 0600); e != nil {
			t.Fatal(e)
		}
		if r := verifyFiles(dir); r.id != "hash" {
			t.Fatal(r)
		}
	}
	if e := os.Remove(path); e != nil {
		t.Fatal(e)
	}
}
