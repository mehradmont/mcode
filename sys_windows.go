package main

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

const exeSuffix = ".exe"

var useColor bool

func enableColors() {
	k := syscall.NewLazyDLL("kernel32.dll")
	k.NewProc("SetConsoleOutputCP").Call(65001)
	h, _ := syscall.GetStdHandle(syscall.STD_ERROR_HANDLE)
	var m uint32
	if syscall.GetConsoleMode(h, &m) == nil {
		r, _, _ := k.NewProc("SetConsoleMode").Call(uintptr(h), uintptr(m|4))
		useColor = r != 0
	}
}

func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func ignoreInterrupt() { signal.Ignore(os.Interrupt) }

// shortName gives the old 8.3 name of a folder, if the disk keeps such names.
var shortName = func(p string) string {
	w, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	b := make([]uint16, 1024)
	n, err := syscall.GetShortPathName(w, &b[0], uint32(len(b)))
	if err != nil || n == 0 || int(n) > len(b) {
		return p
	}
	return syscall.UTF16ToString(b[:n])
}
