package main

import (
	"fmt"
	"net"
	"sort"
	"syscall"
	"unsafe"
)

type adapter struct {
	index int
	luid  uint64
	name  string
}

var toLUID = systemLib("iphlpapi.dll").NewProc("ConvertInterfaceIndexToLuid")

func identify(n net.Interface) (adapter, bool) {
	if n.Flags&net.FlagUp == 0 || n.Flags&net.FlagLoopback != 0 || n.Index <= 0 {
		return adapter{}, false
	}
	var id uint64
	code, _, _ := toLUID.Call(uintptr(n.Index), uintptr(unsafe.Pointer(&id)))
	return adapter{n.Index, id, n.Name}, code == 0 && id != 0
}

func adapters() ([]adapter, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []adapter
	for _, n := range list {
		if a, ok := identify(n); ok {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	if len(out) == 0 {
		return nil, report{id: "empty"}
	}
	return out, nil
}

func (a adapter) online() bool {
	// Windows can reuse an interface index after a disconnect. Recheck the
	// LUID and name before starting and while the session is active.
	n, err := net.InterfaceByIndex(a.index)
	if err != nil {
		return false
	}
	b, ok := identify(*n)
	return ok && a == b
}

type settings struct {
	device   adapter
	channels [2]channel
	light    bool
	lang     int
}

func (c settings) filter() string {
	direction := ""
	_, down := c.channels[0].bounds()
	_, up := c.channels[1].bounds()
	if down == 0 {
		direction = " and outbound"
	} else if up == 0 {
		direction = " and inbound"
	}
	return fmt.Sprintf("ifIdx == %d and !loopback and (ip or ipv6)%s", c.device.index, direction)
}

func exclusive() (syscall.Handle, error) {
	name := str("Global\\FlowCap.Limiter.v1")
	h, _, e := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return 0, e
	}
	if e == syscall.ERROR_ALREADY_EXISTS {
		syscall.CloseHandle(syscall.Handle(h))
		return 0, report{id: "duplicate"}
	}
	return syscall.Handle(h), nil
}
