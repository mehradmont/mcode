package studio

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const exeSuffix = ".exe"

func command(name string, a ...string) *exec.Cmd {
	c := exec.Command(name, a...)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // no console window
	return c
}

func killTree(c *exec.Cmd) {
	k := command("taskkill", "/PID", strconv.Itoa(c.Process.Pid), "/T", "/F")
	if k.Run() != nil {
		c.Process.Kill()
	}
}

// consoleWindow runs a program in its own console window that stays open.
func consoleWindow(exe string, a []string) *exec.Cmd {
	line := "\"" + exe + "\""
	for _, x := range a {
		line += " " + syscall.EscapeArg(x)
	}
	c := exec.Command("cmd.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x10, CmdLine: `cmd.exe /S /C "chcp 65001 >nul & ` + line + ` & echo. & pause"`}
	return c
}

// trash moves a file or folder to the recycle bin.
func trash(p string) error {
	if _, err := os.Lstat(p); err != nil {
		return err
	}
	w, err := syscall.UTF16FromString(p)
	if err != nil {
		return err
	}
	w = append(w, 0) // the list of names ends with two zeros
	op := struct {
		wnd   uintptr
		fn    uint32
		from  *uint16
		to    *uint16
		flags uint16
		abort int32
		names uintptr
		title *uint16
	}{fn: 3, from: &w[0], flags: 0x40 | 0x10 | 0x400 | 0x4}
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW").Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 {
		return errors.New("'" + filepath.Base(p) + "' could not be deleted; is it still in use?")
	}
	return nil
}

func openWindow(url string) error {
	pf, pf86, local := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")
	for _, b := range []string{
		os.Getenv("MCODE_BROWSER"),
		filepath.Join(pf86, `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(pf, `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(pf, `Google\Chrome\Application\chrome.exe`),
		filepath.Join(pf86, `Google\Chrome\Application\chrome.exe`),
		filepath.Join(local, `Google\Chrome\Application\chrome.exe`),
		filepath.Join(pf, `BraveSoftware\Brave-Browser\Application\brave.exe`),
	} {
		if b == "" || !strings.HasSuffix(strings.ToLower(b), ".exe") {
			continue
		}
		if _, err := os.Stat(b); err != nil {
			continue
		}
		data := filepath.Join(local, "Mcode", "StudioWindow")
		c := exec.Command(b, "--app="+url, "--user-data-dir="+data, "--window-size=1360,860", "--no-first-run", "--no-default-browser-check", "--disable-features=Translate,msEdgeSidebarV2")
		if c.Start() == nil {
			return nil
		}
	}
	return openOutside(url)
}
