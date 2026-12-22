package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// The official x64 files in the WinDivert 2.2.2-A release. No downloads or fallback DLL search.
const dllDigest = "C1E060EE19444A259B2162F8AF0F3FE8C4428A1C6F694DCE20DE194AC8D7D9A2"
const driverDigest = "8DA085332782708D8767BCACE5327A6EC7283C17CFB85E40B03CD2323A90DDC2"

func errno(e error) int {
	var n syscall.Errno
	if errors.As(e, &n) {
		return int(n)
	}
	return 0
}

type driverFiles [2]*os.File

func (files *driverFiles) close() {
	for _, f := range files {
		if f != nil {
			f.Close()
		}
	}
}

// Keep both verified handles open until WinDivert has been unloaded. Sharing
// reads only prevents normal writes, deletes and renames during this interval.
func (files *driverFiles) lock(dir string) report {
	for i, part := range []struct {
		name, digest, key string
		size              int64
	}{
		{"WinDivert.dll", dllDigest, "library", 47616}, {"WinDivert64.sys", driverDigest, "driver", 94144},
	} {
		path := filepath.Join(dir, part.name)
		h, e := syscall.CreateFile(str(path), syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if e != nil {
			return report{part.key, errno(e)}
		}
		f := os.NewFile(uintptr(h), path)
		files[i] = f
		var info syscall.ByHandleFileInformation
		if e = syscall.GetFileInformationByHandle(h, &info); e != nil {
			return report{part.key, errno(e)}
		}
		if info.FileAttributes&(syscall.FILE_ATTRIBUTE_DIRECTORY|syscall.FILE_ATTRIBUTE_REPARSE_POINT) != 0 ||
			info.FileSizeHigh != 0 || int64(info.FileSizeLow) != part.size {
			return report{id: "hash"}
		}
		// Bound reads even if a local file is unexpectedly large.
		digest := sha256.New()
		if _, e = io.CopyN(digest, f, part.size); e != nil {
			return report{part.key, errno(e)}
		}
		if fmt.Sprintf("%X", digest.Sum(nil)) != part.digest {
			return report{id: "hash"}
		}
	}
	return report{}
}

func verifyFiles(dir string) report {
	var files driverFiles
	defer files.close()
	return files.lock(dir)
}

type driverAPI struct {
	lib                               *syscall.DLL
	files                             driverFiles
	open, recv, send, shutdown, close *syscall.Proc
}

func loadDriver(dir string) (*driverAPI, report) {
	d := new(driverAPI)
	if msg := d.files.lock(dir); msg.id != "" {
		d.files.close()
		return nil, msg
	}
	lib, e := syscall.LoadDLL(filepath.Join(dir, "WinDivert.dll"))
	if e != nil {
		d.files.close()
		return nil, report{"load", errno(e)}
	}
	d.lib = lib
	for k, p := range map[string]**syscall.Proc{"Open": &d.open, "Recv": &d.recv, "Send": &d.send, "Shutdown": &d.shutdown, "Close": &d.close} {
		*p, e = lib.FindProc("WinDivert" + k)
		if e != nil {
			d.release()
			return nil, report{"load", errno(e)}
		}
	}
	return d, report{}
}

func (d *driverAPI) release() {
	d.lib.Release()
	d.files.close()
}
