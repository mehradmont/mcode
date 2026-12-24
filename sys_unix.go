//go:build !windows

package main

import (
	"os"
	"os/exec"
	"os/signal"
)

const exeSuffix = ""

var useColor bool

func enableColors() {
	st, err := os.Stderr.Stat()
	useColor = err == nil && st.Mode()&os.ModeCharDevice != 0
}
func hideWindow(c *exec.Cmd) {}
func ignoreInterrupt()       { signal.Ignore(os.Interrupt) }

var shortName = func(p string) string { return p }
