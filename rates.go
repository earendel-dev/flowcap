package main

import (
	"math/rand/v2"
	"strconv"
	"strings"
)

const maxRate = 1_000_000 // Decimal kbit/s

// Keep both modes so a switch (including an elevated restart) retains the
// last fixed limit and the last range independently for each direction.
type channel struct {
	fixed, low, high int
	random           bool
	seed             uint64
}

func defaults() [2]channel {
	return [2]channel{
		{fixed: 2000, low: 500, high: 2000, seed: rand.Uint64()},
		{fixed: 500, low: 100, high: 500, seed: rand.Uint64()},
	}
}

func (c channel) bounds() (int, int) {
	if c.random {
		return c.low, c.high
	}
	return c.fixed, c.fixed
}

func (c channel) valid() bool {
	return c.fixed >= 0 && c.fixed <= maxRate && c.low > 0 && c.low <= c.high && c.high <= maxRate
}

// The graph and packet scheduler can look up any second independently.
// A direction's seed is private to the session, with no shared RNG state.
func (c channel) at(second uint64) int {
	lo, hi := c.bounds()
	if lo == hi {
		return lo
	}
	r := rand.New(rand.NewPCG(c.seed+second, 0))
	return lo + r.IntN(hi-lo+1)
}

func parseRate(text string) (int, error) {
	s := strings.ReplaceAll(strings.TrimSpace(text), ",", ".")
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac != "" {
		whole = "0"
	}
	if len(frac) > 3 || whole == "" {
		return 0, report{id: "precision"}
	}
	n, e := strconv.ParseUint(whole+frac+strings.Repeat("0", 3-len(frac)), 10, 32)
	if e != nil || n > maxRate {
		return 0, report{id: "range"}
	}
	return int(n), nil
}
func (a *controller) rateString(v int) string {
	s := strconv.FormatFloat(float64(v)/1000, 'f', -1, 64)
	switch codes[a.lang] {
	case "RU", "PT", "VI", "ID":
		return strings.Replace(s, ".", ",", 1)
	}
	return s
}
func bump(v int, delta int) int {
	step := 100
	base := v
	if delta < 0 {
		base--
	}
	switch {
	case base >= 100000:
		step = 10000
	case base >= 10000:
		step = 1000
	case base >= 1000:
		step = 500
	case base < 100:
		step = 10
	}
	return min(maxRate, max(0, v+delta*step))
}
