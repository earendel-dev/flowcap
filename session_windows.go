package main

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type report struct {
	id   string
	code int
}

func (r report) Error() string { return r.message(0) }
func (r report) message(lang int) string {
	label := words[r.id][lang]
	if r.code != 0 {
		return fmt.Sprintf("%s (%d)", label, r.code)
	}
	return label
}
func (a *controller) problemText() string {
	if r, ok := a.problem.(report); ok {
		return r.message(a.lang)
	}
	return report{"system", errno(a.problem)}.message(a.lang)
}

type session struct {
	stop    chan struct{}
	done    chan error
	once    sync.Once
	started atomic.Pointer[time.Time]
}

func start(dir string, cfg settings) *session {
	s := &session{stop: make(chan struct{}), done: make(chan error, 1)}
	go func() { s.done <- s.run(dir, cfg) }()
	return s
}
func (s *session) halt() { s.once.Do(func() { close(s.stop) }) }

func (s *session) run(dir string, cfg settings) error {
	guard, err := exclusive()
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(guard)
	api, issue := loadDriver(dir)
	if issue.id != "" {
		return issue
	}
	defer api.release()
	if !cfg.device.online() {
		return report{id: "offline"}
	}
	rule, err := syscall.BytePtrFromString(cfg.filter())
	if err != nil {
		return err
	}
	select {
	case <-s.stop:
		return nil
	default:
	}
	h, _, e := api.open.Call(uintptr(unsafe.Pointer(rule)), 0, 0, 0)
	runtime.KeepAlive(rule)
	if h == 0 || h == ^uintptr(0) {
		return report{"open", errno(e)}
	}

	var links [2]link
	started := time.Now()
	for i := range links {
		links[i].init(cfg.channels[i], started)
	}
	failed := make(chan error, 1)
	fail := func(err error) {
		select {
		case failed <- err:
		default:
		}
	}
	write := func(p *packet) error {
		var n uint32
		ok, _, e := api.send.Call(h, uintptr(unsafe.Pointer(&p.data[0])), uintptr(len(p.data)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&p.addr)))
		runtime.KeepAlive(p)
		if ok == 0 || int(n) != len(p.data) {
			return report{"write", errno(e)}
		}
		return nil
	}
	var wg sync.WaitGroup
	for i := range links {
		wg.Add(1)
		go func() { defer wg.Done(); links[i].send(s.stop, write, fail) }()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(links[0].queue)
		defer close(links[1].queue)
		buf := make([]byte, 40+65535)
		var addr [10]uint64
		for {
			var n uint32
			ok, _, e := api.recv.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&addr)))
			draining := false
			select {
			case <-s.stop:
				draining = true
			default:
			}
			if ok == 0 || n == 0 || int(n) > len(buf) {
				if !draining || errno(e) != 232 {
					fail(report{"read", errno(e)})
				}
				return
			}
			// WINDIVERT_ADDRESS.Outbound is bit 17 in the flags following Timestamp.
			links[(addr[1]>>17)&1].enqueue(addr, buf[:n], draining)
		}
	}()
	s.started.Store(&started)
	watch := time.NewTicker(600 * time.Millisecond)
	defer watch.Stop()
running:
	for {
		select {
		case <-s.stop:
			break running
		case err = <-failed:
			break running
		case <-watch.C:
			if !cfg.device.online() {
				err = report{id: "offline"}
				break running
			}
		}
	}
	s.halt()
	// Stop capturing first, then release both FIFOs and any packets still queued
	// by the driver. Keep the DLL loaded until all synchronous I/O has finished.
	ok, _, e := api.shutdown.Call(h, 1)
	if ok == 0 {
		api.close.Call(h)
		wg.Wait()
		return report{"closeErr", errno(e)}
	}
	wg.Wait()
	if ok, _, e := api.close.Call(h); ok == 0 {
		return report{"closeErr", errno(e)}
	}
	if err == nil {
		select {
		case err = <-failed:
		default:
		}
	}
	return err
}
