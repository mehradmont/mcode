package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWorkFolder(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only for Windows")
	}
	old := shortName
	shortName = func(p string) string { return p } // a disk without 8.3 names
	defer func() { shortName = old }()
	top, _ := os.MkdirTemp("", "t")
	defer os.RemoveAll(top)
	h := filepath.Join(top, "برنامه", "Mcode")
	os.MkdirAll(filepath.Join(h, "runtime"), 0o755)
	os.MkdirAll(filepath.Join(top, "دما"), 0o755)
	os.Setenv("TMP", filepath.Join(top, "دما"))
	tmp, near, err := workFolder(h, filepath.Join(h, "runtime"))
	if err != nil || !strings.HasPrefix(tmp, filepath.Join(h, "tmp")) || near(filepath.Join(h, "toolchain", "lib")) != `..\..\toolchain\lib` {
		t.Fatal(tmp, err)
	}
	if left, _ := os.ReadDir(filepath.Join(top, "دما")); len(left) > 0 {
		t.Error("something is left in the temporary folder")
	}
}
