package main

import (
	"errors"
	"syscall"
	"unsafe"
)

var (
	advapi   = syscall.NewLazyDLL("advapi32.dll")
	regSet   = advapi.NewProc("RegSetValueExW")
	regMake  = advapi.NewProc("RegCreateKeyExW")
	sendMsg  = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageTimeoutW")
	errLater = errors.New("the PATH of this account could not be read, so it was left alone")
)

// changePath adds a folder to the PATH of this account or takes it out. The
// installer uses it: installers often cut off a long PATH, this never does.
func changePath(add bool, dir string) error {
	name := syscall.StringToUTF16Ptr("Path")
	var k syscall.Handle
	if e, _, _ := regMake.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Environment"))), 0, 0, 0, syscall.KEY_READ|syscall.KEY_WRITE, 0, uintptr(unsafe.Pointer(&k)), 0); e != 0 {
		return syscall.Errno(e)
	}
	defer syscall.RegCloseKey(k)
	typ, n := uint32(syscall.REG_EXPAND_SZ), uint32(0)
	old := ""
	switch err := syscall.RegQueryValueEx(k, name, nil, &typ, nil, &n); err {
	case nil:
		if typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ {
			return errLater
		}
		if n > 0 {
			buf := make([]uint16, n/2+2)
			n = uint32(len(buf) * 2)
			if syscall.RegQueryValueEx(k, name, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
				return errLater
			}
			old = syscall.UTF16ToString(buf)
		}
	case syscall.ERROR_FILE_NOT_FOUND:
		if !add {
			return nil
		}
	default:
		return errLater
	}
	now := editPath(old, dir, add)
	if now == old {
		return nil
	}
	w, err := syscall.UTF16FromString(now)
	if err != nil {
		return err
	}
	if e, _, _ := regSet.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, uintptr(typ), uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)*2)); e != 0 {
		return syscall.Errno(e)
	}
	// tell open programs, so new terminals know the command
	sendMsg.Call(0xffff, 0x1a, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Environment"))), 2, 3000, 0)
	return nil
}
