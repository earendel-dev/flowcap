package main

import (
	"sync/atomic"
	"time"
)

const (
	packetSlots   = 2048
	smallPacket   = 2048
	payloadBudget = 4 << 20 // Per direction. Excludes queue metadata and driver buffers.
)

// One reader schedules packets for both directions. Each link has one writer.
// Only the reader updates the deadline and rate cache. The writer releases byte credit after sending.
type link struct {
	limit  channel
	start  time.Time
	second uint64
	kbps   int
	next   time.Time
	queue  chan packet
	used   atomic.Int64
	reuse  chan []byte
}
type packet struct {
	addr [10]uint64 // WINDIVERT_ADDRESS, 80 bytes, 8-byte aligned
	data []byte
	due  time.Time
}

func (l *link) init(limit channel, start time.Time) {
	l.limit, l.start = limit, start
	l.queue = make(chan packet, packetSlots)
	// Keep a small session-local cache. Release it with the link on stop.
	l.reuse = make(chan []byte, 128)
}

func (l *link) release(data []byte) {
	if cap(data) == smallPacket {
		select {
		case l.reuse <- data[:cap(data)]:
		default:
		}
	}
	l.used.Add(-int64(cap(data)))
}

// A kbit/s is one bit per millisecond. Split transmission at each change
// of limit, even for a single slow packet spanning several seconds.
func (l *link) deadline(from time.Time, size int) time.Time {
	work := time.Duration(size) * 8 * time.Millisecond
	lo, hi := l.limit.bounds()
	if lo == hi {
		if lo == 0 {
			return from
		}
		return from.Add(work / time.Duration(lo))
	}
	for {
		elapsed := from.Sub(l.start)
		second := uint64(elapsed / time.Second)
		// The reader owns this cache. Sample once per second instead of
		// allocating a random source for every packet in the same slot.
		if l.kbps == 0 || l.second != second {
			l.second, l.kbps = second, l.limit.at(second)
		}
		rate := time.Duration(l.kbps)
		left := time.Second - elapsed%time.Second
		if work <= left*rate {
			return from.Add(work / rate)
		}
		work -= left * rate
		from = from.Add(left)
	}
}

func (l *link) enqueue(addr [10]uint64, data []byte, stopping bool) {
	now := time.Now()
	// Drop new arrivals under sustained overload. The 150 ms threshold
	// limits queued waiting time, not the current packet's transmission time.
	if !stopping && (len(l.queue) == cap(l.queue) || l.next.Sub(now) > 150*time.Millisecond) {
		return
	}
	// Charge backing storage, including padding on short packets. Packet count
	// alone would let jumbo packets retain hundreds of MiB if sends stall.
	size := max(smallPacket, len(data))
	if size > payloadBudget {
		return
	}
	for l.used.Load()+int64(size) > payloadBudget {
		if !stopping {
			return
		}
		// Shutdown drains the driver's remaining packets without pacing.
		// Wait for the writer to free space instead of exceeding the budget.
		time.Sleep(time.Millisecond)
	}
	l.used.Add(int64(size))
	p := packet{addr: addr, due: now}
	if !stopping {
		if l.next.After(now) {
			p.due = l.next
		}
		p.due = l.deadline(p.due, len(data))
	}
	if size == smallPacket {
		select {
		case p.data = <-l.reuse:
		default:
		}
	}
	if p.data == nil {
		p.data = make([]byte, size)
	}
	p.data = p.data[:len(data)]
	copy(p.data, data)
	// This is the only producer, so a free slot cannot disappear.
	l.queue <- p
	l.next = p.due
}

func (l *link) send(stop <-chan struct{}, write func(*packet) error, fail func(error)) {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	draining := false
	// write is synchronous and must not retain the packet after it returns.
	var p packet
	for p = range l.queue {
		if wait := time.Until(p.due); !draining && wait > 0 {
			timer.Reset(wait)
			select {
			case <-stop:
				draining = true
			case <-timer.C:
			}
		}
		if err := write(&p); err != nil {
			fail(err)
			draining = true
		}
		l.release(p.data)
		p.data = nil
	}
}
