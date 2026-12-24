//go:build !windows

package studio

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

const exeSuffix = ""

func command(name string, a ...string) *exec.Cmd {
	c := exec.Command(name, a...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return c
}

func killTree(c *exec.Cmd) { syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }

func consoleWindow(exe string, a []string) *exec.Cmd {
	return exec.Command("x-terminal-emulator", append([]string{"-e", exe}, a...)...)
}

func trash(p string) error {
	d := filepath.Join(home(), ".local", "share", "Trash", "files")
	os.MkdirAll(d, 0o755)
	return os.Rename(p, filepath.Join(d, filepath.Base(p)+time.Now().Format(".150405")))
}

func openWindow(url string) error {
	if b := os.Getenv("MCODE_BROWSER"); b != "" {
		return exec.Command(b, "--app="+url, "--no-sandbox", "--user-data-dir="+filepath.Join(filepath.Dir(settingsFile()), "window")).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
