package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mcode/lang"
)

type build struct {
	file     string
	c        *lang.Checker
	quick    bool
	tests    bool
	windowed bool
	console  bool
	icon     string
	bare     bool   // a program that is its own operating system
	size     int    // of its disk in MB
	disk     string // folder with the first files of the disk
}

func newBuild(file string) *build {
	if _, err := os.Stat(file); err != nil {
		if _, err2 := os.Stat(file + ".mcode"); err2 == nil {
			file += ".mcode"
		} else {
			fmt.Fprintf(os.Stderr, "cannot find the file '%s'\n", file)
			os.Exit(2)
		}
	}
	return &build{file: file}
}

func (b *build) check0() {
	b.c = lang.Check(b.file, lang.Options{Std: std, Tests: b.tests})
}

func (b *build) check() bool {
	b.check0()
	return printDiags(b.c, false) == 0
}

// home is the installation folder (it holds runtime/ and toolchain/).
func home() string {
	if h := os.Getenv("MCODE_HOME"); h != "" {
		return h
	}
	self, err := os.Executable()
	if err != nil {
		return "."
	}
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	d := filepath.Dir(self)
	if filepath.Base(d) == "bin" {
		d = filepath.Dir(d)
	}
	return d
}

func examplesDir() string { return filepath.Join(home(), "examples") }

func cacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "mcode")
	os.MkdirAll(d, 0o755)
	return d
}

// cachePath is where 'mcode run' keeps the compiled program.
func (b *build) cachePath() string {
	abs, _ := filepath.Abs(b.file)
	h := sha256.Sum256([]byte(abs + fmt.Sprint(b.tests)))
	d := filepath.Join(cacheDir(), "run")
	os.MkdirAll(d, 0o755)
	cleanCache(d)
	return filepath.Join(d, fmt.Sprintf("%s-%x%s", strings.TrimSuffix(filepath.Base(b.file), ".mcode"), h[:4], exeSuffix))
}

func cleanCache(d string) {
	es, _ := os.ReadDir(d)
	if len(es) < 60 {
		return
	}
	for _, e := range es {
		if i, err := e.Info(); err == nil && time.Since(i.ModTime()) > 7*24*time.Hour {
			os.Remove(filepath.Join(d, e.Name()))
		}
	}
}

func tool(dir, name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Dir = dir
	hideWindow(c)
	out, err := c.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 3000 {
			msg = msg[:3000] + "\n..."
		}
		return fmt.Errorf("%s\n%s", err, msg)
	}
	return nil
}

var winLibs = []string{"mcrt", "mingw32", "gcc", "moldname", "mingwex", "msvcrt", "ws2_32", "winhttp", "crypt32", "bcrypt", "gdi32", "msimg32", "comdlg32", "comctl32", "winmm", "ole32", "uuid", "shell32", "user32", "advapi32", "iphlpapi", "secur32", "kernel32"}

// compile produces an executable. Unchanged programs are not rebuilt.
func (b *build) compile(out string) (string, bool) {
	if !b.check() {
		return "", false
	}
	if !b.quick && !b.console && b.c.UsesStd("gui", "game", "desktop") {
		b.windowed = true
	}
	if !b.bare && b.c.UsesStd("hardware", "canvas") {
		fmt.Fprintln(os.Stderr, "this program works without an operating system (it uses 'hardware' or 'canvas')\nbuild it with: mcode build "+b.file+" --os")
		return "", false
	}
	b.c.Windows = runtime.GOOS == "windows" || b.bare
	csrc := b.c.Generate()
	if os.Getenv("MCODE_KEEP_C") != "" {
		os.WriteFile(os.Getenv("MCODE_KEEP_C"), []byte(csrc), 0o644)
	}
	abs, _ := filepath.Abs(out)
	h := home()
	rt := filepath.Join(h, "runtime")
	key := ""
	if b.quick {
		sum := sha256.New()
		sum.Write([]byte(csrc + version))
		if st, err := os.Stat(filepath.Join(rt, "libmcrt.a")); err == nil {
			fmt.Fprint(sum, st.ModTime(), st.Size())
		}
		key = fmt.Sprintf("%x", sum.Sum(nil))
		if old, err := os.ReadFile(abs + ".key"); err == nil && string(old) == key {
			if _, err := os.Stat(abs); err == nil {
				return abs, true
			}
		}
	}
	tmp, near, err := workFolder(h, rt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot create a temporary folder:", err)
		return "", false
	}
	defer os.RemoveAll(tmp)
	cf := filepath.Join(tmp, "p.c")
	if err := os.WriteFile(cf, []byte(csrc), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return "", false
	}
	for i, f := range b.c.Embeds {
		d, err := os.ReadFile(f)
		if err == nil {
			err = os.WriteFile(filepath.Join(tmp, fmt.Sprintf("emb%d.bin", i)), d, 0o644)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return "", false
		}
	}
	opt := []string{"-O2", "-fwrapv", "-fno-strict-aliasing", "-std=gnu11", "-Werror=implicit-function-declaration", "-Werror=int-conversion", "-Werror=incompatible-pointer-types", "-ffunction-sections", "-fno-ident", "-fno-asynchronous-unwind-tables", "-fno-math-errno", "-ffp-contract=off"}
	if b.quick {
		opt[0] = "-O1"
	}
	fail := func(step string, err error) (string, bool) {
		if runtime.GOOS != "windows" && strings.Contains(err.Error(), "ermission denied") || strings.Contains(err.Error(), "cannot open output file") {
			fmt.Fprintf(os.Stderr, "cannot write '%s' - is the program still running?\n", out)
			return "", false
		}
		fmt.Fprintf(os.Stderr, "internal compiler problem while %s:\n%s\n", step, err)
		return "", false
	}
	if b.bare {
		return b.compileBare(h, rt, tmp, near, opt, abs, fail)
	}
	if runtime.GOOS == "windows" {
		bin := filepath.Join(h, "toolchain", "bin")
		lib := filepath.Join(h, "toolchain", "lib")
		if _, err := os.Stat(filepath.Join(bin, "cc1.exe")); err != nil {
			fmt.Fprintf(os.Stderr, "the folder '%s' is missing - please reinstall Mcode\n", bin)
			return "", false
		}
		// The C tools only understand plain letters in file names, but folders
		// may have any name (think of C:\Users\مهراد). So they work inside the
		// temporary folder and see short relative names.
		nlib, nrt := near(lib), near(rt)
		a := append([]string{"-quiet", "-mtune=generic", "-march=x86-64", "-I", nrt}, opt...)
		if err := tool(tmp, filepath.Join(bin, "cc1.exe"), append(a, "p.c", "-o", "p.s")...); err != nil {
			return fail("compiling", err)
		}
		if err := tool(tmp, filepath.Join(bin, "as.exe"), "-o", "p.o", "p.s"); err != nil {
			return fail("assembling", err)
		}
		sub := "console"
		if b.windowed {
			sub = "windows"
		}
		l := []string{"-m", "i386pep", "--subsystem", sub, "-Bstatic", "--stack", "67108864", "-s", "--gc-sections", "--dynamicbase", "--nxcompat", "--high-entropy-va", "-o", "p.exe",
			filepath.Join(nlib, "crt2.o"), filepath.Join(nlib, "crtbegin.o"), "p.o"}
		if err := writeResources(b.icon, filepath.Join(tmp, "res.o")); err != nil {
			fmt.Fprintf(os.Stderr, "cannot use the icon '%s': %s\n", b.icon, err)
			return "", false
		}
		l = append(l, "res.o", "-L", nrt, "-L", nlib)
		for i, d := range b.c.ExternLibs() {
			if fileExists(filepath.Join(lib, "lib"+d+".a")) {
				l = append(l, "-l"+d)
				continue
			}
			p := filepath.Join(filepath.Dir(b.file), d+".dll")
			if !fileExists(p) {
				p = filepath.Join(os.Getenv("SystemRoot"), "System32", d+".dll")
			}
			dll, err := os.ReadFile(p)
			if err != nil {
				fmt.Fprintf(os.Stderr, "cannot find the library '%s.dll'\n", d)
				return "", false
			}
			n := d + ".dll"
			if !plain(n) {
				n = fmt.Sprintf("d%d.dll", i)
			}
			if err := os.WriteFile(filepath.Join(tmp, n), dll, 0o644); err != nil {
				return fail("linking", err)
			}
			l = append(l, n)
		}
		l = append(l, "--start-group")
		for _, x := range winLibs {
			l = append(l, "-l"+x)
		}
		l = append(l, "--end-group", filepath.Join(nlib, "crtend.o"))
		if err := tool(tmp, filepath.Join(bin, "ld.exe"), l...); err != nil {
			return fail("linking", err)
		}
		if err := place(filepath.Join(tmp, "p.exe"), abs); err != nil {
			why := err.Error()
			if errors.Is(err, os.ErrPermission) || strings.Contains(why, "being used") || strings.Contains(why, "haring violation") {
				why = "is the program still running?"
			}
			fmt.Fprintf(os.Stderr, "cannot write '%s' - %s\n", out, why)
			return "", false
		}
	} else {
		a := append(append([]string{}, opt...), "-I", rt, "-Wa,-I,"+tmp, cf, "-o", abs, "-L", rt, "-s", "-Wl,--gc-sections", "-Wl,-z,stack-size=67108864", "-lmcrt", "-lm", "-lpthread", "-ldl")
		for _, d := range b.c.ExternLibs() {
			a = append(a, "-l"+d)
		}
		if err := tool("", "gcc", a...); err != nil {
			return fail("compiling", err)
		}
	}
	if key != "" {
		os.WriteFile(abs+".key", []byte(key), 0o644)
	} else {
		os.Remove(abs + ".key")
	}
	return abs, true
}

// compileBare makes a kernel (a UEFI program) and a disk that starts it.
func (b *build) compileBare(h, rt, tmp string, near func(string) string, opt []string, abs string, fail func(string, error) (string, bool)) (string, bool) {
	link := func(rt, lib, gcc string) []string {
		return []string{"-m", "i386pep", "--subsystem", "10", "-e", "efi_main", "-s", "--gc-sections", "--dynamicbase", "-o", "p.efi", "p.o", "-L", rt, "-L", lib, "-L", gcc, "--start-group", "-lmcos", "-lmingwex", "-lgcc", "--end-group"}
	}
	if !fileExists(filepath.Join(rt, "libmcos.a")) {
		fmt.Fprintln(os.Stderr, "the file 'libmcos.a' is missing in", rt, "- please reinstall Mcode")
		return "", false
	}
	if runtime.GOOS == "windows" {
		bin, lib := filepath.Join(h, "toolchain", "bin"), filepath.Join(h, "toolchain", "lib")
		a := append([]string{"-quiet", "-mtune=generic", "-march=x86-64", "-I", near(rt)}, opt...)
		if err := tool(tmp, filepath.Join(bin, "cc1.exe"), append(a, "p.c", "-o", "p.s")...); err != nil {
			return fail("compiling", err)
		}
		if err := tool(tmp, filepath.Join(bin, "as.exe"), "-o", "p.o", "p.s"); err != nil {
			return fail("assembling", err)
		}
		if err := tool(tmp, filepath.Join(bin, "ld.exe"), link(near(rt), near(lib), near(lib))...); err != nil {
			return fail("linking", err)
		}
	} else {
		cc := "x86_64-w64-mingw32-gcc"
		if err := tool(tmp, cc, append(append([]string{}, opt...), "-I", rt, "-c", "p.c", "-o", "p.o")...); err != nil {
			return fail("compiling", err)
		}
		g, _ := exec.Command(cc, "-print-libgcc-file-name").Output()
		if err := tool(tmp, "x86_64-w64-mingw32-ld", link(rt, "/usr/x86_64-w64-mingw32/lib", filepath.Dir(strings.TrimSpace(string(g))))...); err != nil {
			return fail("linking", err)
		}
	}
	efi, err := os.ReadFile(filepath.Join(tmp, "p.efi"))
	if err != nil {
		return fail("linking", err)
	}
	var files []*fatNode
	if b.disk != "" {
		if files, err = diskFiles(b.disk); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return "", false
		}
	}
	files = append(files, &fatNode{name: "EFI", dir: true, kids: []*fatNode{{name: "BOOT", dir: true, kids: []*fatNode{{name: "BOOTX64.EFI", data: efi}}}}})
	img, err := buildDisk(files, b.size, efi)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return "", false
	}
	if strings.EqualFold(filepath.Ext(abs), ".vdi") {
		img = vdi(img, efi)
	}
	if strings.EqualFold(filepath.Ext(abs), ".efi") {
		img = efi
	}
	if err := os.WriteFile(abs, img, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return "", false
	}
	return abs, true
}

// plain tells whether the C tools can read a file name.
func plain(p string) bool {
	for i := 0; i < len(p); i++ {
		if p[i] < ' ' || p[i] > '~' {
			return false
		}
	}
	return true
}

// workFolder makes a temporary folder, and a function that names other folders
// as seen from it. When names from the usual temporary folder would need
// special letters, the folder is made inside the installation.
func workFolder(h, rt string) (string, func(string) string, error) {
	var err error
	first := ""
	for _, base := range []string{os.TempDir(), filepath.Join(h, "tmp")} {
		if base != os.TempDir() {
			os.MkdirAll(base, 0o755)
		}
		tmp, e := os.MkdirTemp(base, "mcode")
		if e != nil {
			err = e
			continue
		}
		if real, e := filepath.Abs(tmp); e == nil {
			tmp = real
		}
		near := func(p string) string {
			if p, e := filepath.Abs(p); e == nil {
				if plain(p) {
					return p
				}
				if r, e := filepath.Rel(tmp, p); e == nil && plain(r) {
					return r
				}
				if s := shortName(p); plain(s) {
					return s
				}
			}
			return p
		}
		if runtime.GOOS != "windows" || plain(near(rt)) && plain(near(filepath.Join(h, "toolchain", "lib"))) {
			if first != "" {
				os.RemoveAll(first)
			}
			return tmp, near, nil
		}
		if first == "" {
			first = tmp
		} else {
			os.RemoveAll(tmp)
		}
	}
	if first != "" {
		os.RemoveAll(first)
		err = fmt.Errorf("the folder names around '%s' cannot be used; please install Mcode in a folder with English letters", h)
	}
	return "", nil, err
}

// place copies the finished program to its place. A virus scanner may hold a
// new file for a moment, so it tries a few times.
func place(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	for i := 0; ; i++ {
		if err = os.WriteFile(to, b, 0o755); err == nil || i == 5 {
			return err
		}
		time.Sleep(time.Duration(40*(i+1)) * time.Millisecond)
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
