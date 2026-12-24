// Command mcode is the Mcode compiler, test runner and Mcode Studio server.
package main

import (
	"bufio"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"mcode/lang"
	"mcode/studio"
)

const version = "1.0.0"

//go:embed lib/*.mcode
var libFS embed.FS

func std(name string) (string, bool) {
	if d := os.Getenv("MCODE_LIB"); d != "" {
		if b, err := os.ReadFile(filepath.Join(d, name+".mcode")); err == nil {
			return string(b), true
		}
	}
	b, err := libFS.ReadFile("lib/" + name + ".mcode")
	return string(b), err == nil
}

func libNames() []string {
	var out []string
	es, _ := libFS.ReadDir("lib")
	for _, e := range es {
		n := strings.TrimSuffix(e.Name(), ".mcode")
		if n != "core" {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

const usage = `Mcode %s - a readable language that compiles to small, fast programs

Usage:
  mcode run <file.mcode> [args]     compile and run a program
  mcode build <file.mcode>          make an .exe file
        -o <name.exe>               choose the output name
        --icon <file.ico>           give the program an icon
        --windowed / --console      without or with a console window; programs that
                                    use gui, game or desktop get none by themselves
  mcode check <file.mcode>          look for mistakes without running
  mcode test <file.mcode>           run the 'test' blocks of a file
  mcode new <kind> <name>           create a project: console, web, api, gui,
                                    game or desktop
  mcode studio [folder]             open Mcode Studio, the editor
  mcode libs [name]                 list the libraries, or the functions of one
  mcode version                     show the version
`

func main() {
	lang.LibNames = libNames()
	args := os.Args[1:]
	enableColors()
	if len(args) == 0 {
		if strings.Contains(strings.ToLower(filepath.Base(os.Args[0])), "studio") {
			os.Exit(runStudio(nil))
		}
		fmt.Printf(usage, version)
		return
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "run", "r":
		os.Exit(cmdRun(rest))
	case "build", "b":
		os.Exit(cmdBuild(rest))
	case "check", "c":
		os.Exit(cmdCheck(rest))
	case "test", "t":
		os.Exit(cmdTest(rest))
	case "__exe": // used by Mcode Studio: compiles and prints the program's path
		b := &build{quick: true}
		if len(rest) > 1 && rest[0] == "--test" {
			b.tests = true
			rest = rest[1:]
		}
		need(rest)
		b.file = rest[0]
		exe, ok := b.compile(b.cachePath())
		if !ok {
			os.Exit(1)
		}
		fmt.Println(exe)
	case "emit-c":
		tests := len(rest) > 0 && rest[0] == "--test"
		if tests {
			rest = rest[1:]
		}
		need(rest)
		b := newBuild(rest[0])
		b.tests = tests
		if !b.check() {
			os.Exit(1)
		}
		fmt.Print(b.c.Generate())
	case "new":
		os.Exit(cmdNew(rest))
	case "studio", "ide":
		os.Exit(runStudio(rest))
	case "__path": // used by the installer
		if len(rest) != 2 || rest[0] != "add" && rest[0] != "remove" {
			os.Exit(2)
		}
		if err := changePath(rest[0] == "add", rest[1]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "serve": // used by the VS Code extension
		os.Exit(studio.Serve(studioConfig(), os.Stdin, os.Stdout))
	case "libs", "lib", "docs":
		os.Exit(cmdLibs(rest))
	case "version", "--version", "-v":
		fmt.Printf("Mcode %s (%s-%s)\n", version, runtime.GOOS, runtime.GOARCH)
	case "help", "--help", "-h", "/?":
		fmt.Printf(usage, version)
	default:
		if strings.HasSuffix(cmd, ".mcode") {
			os.Exit(cmdRun(args))
		}
		fmt.Fprintf(os.Stderr, "unknown command '%s'\n\n", cmd)
		fmt.Fprintf(os.Stderr, usage, version)
		os.Exit(2)
	}
}

//go:embed docs/*.md
var docFS embed.FS

func guides() map[string]string {
	m := map[string]string{}
	for _, l := range []string{"en", "fa"} {
		b, _ := docFS.ReadFile("docs/guide." + l + ".md")
		m[l] = string(b)
	}
	return m
}

func need(a []string) {
	if len(a) == 0 {
		fmt.Fprintln(os.Stderr, "which file? for example: mcode run hello.mcode")
		os.Exit(2)
	}
}

func color(c, s string) string {
	if !useColor {
		return s
	}
	return "\x1b[" + c + "m" + s + "\x1b[0m"
}

func printDiags(c *lang.Checker, warn bool) int {
	n := 0
	syntax := false
	for _, d := range c.Diags {
		syntax = syntax || d.Syntax
	}
	for _, d := range c.Diags {
		if d.Warn && !warn || syntax && !d.Syntax {
			continue
		}
		if !d.Warn {
			n++
			if n > 20 {
				continue
			}
		}
		k := color("91", "error")
		if d.Warn {
			k = color("93", "warning")
		}
		fmt.Fprintf(os.Stderr, "%s: %s\n", k, color("1", d.Msg))
		if d.Pos.File != nil {
			fmt.Fprintf(os.Stderr, "  --> %s:%d:%d\n", d.Pos.File.Name, d.Pos.Line, d.Pos.Col)
			lines := strings.Split(strings.ReplaceAll(d.Pos.File.Text, "\r\n", "\n"), "\n")
			if d.Pos.Line >= 1 && d.Pos.Line <= len(lines) {
				ln := strings.ReplaceAll(lines[d.Pos.Line-1], "\t", " ")
				num := fmt.Sprintf("%4d", d.Pos.Line)
				w := d.End - d.Pos.Col
				if w < 1 {
					w = 1
				}
				fmt.Fprintf(os.Stderr, "%s | %s\n     | %s%s\n", num, ln, strings.Repeat(" ", max(0, d.Pos.Col-1)), color("91", strings.Repeat("^", w)))
			}
		}
		for _, h := range strings.Split(d.Hint, "\n") {
			if h != "" {
				fmt.Fprintf(os.Stderr, "  %s %s\n", color("96", "help:"), h)
			}
		}
	}
	if n > 20 {
		fmt.Fprintf(os.Stderr, "... and %d more errors\n", n-20)
	}
	return n
}

func cmdRun(a []string) int {
	if len(a) > 0 && a[0] == "--pause" { // from the Explorer menu: keep the window open
		code := cmdRun(a[1:])
		fmt.Print("\nPress Enter to close this window.")
		bufio.NewReader(os.Stdin).ReadString('\n')
		return code
	}
	need(a)
	b := newBuild(a[0])
	b.quick = true
	exe, ok := b.compile(b.cachePath())
	if !ok {
		return 1
	}
	c := exec.Command(exe, a[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	ignoreInterrupt()
	err := c.Run()
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not start the program:", err)
		return 1
	}
	return 0
}

func cmdBuild(a []string) int {
	var file, out, icon string
	win, console, bare, size, disk := false, false, false, 256, ""
	for i := 0; i < len(a); i++ {
		switch {
		case a[i] == "--os":
			bare = true
		case a[i] == "--size" && i+1 < len(a):
			i++
			size, _ = strconv.Atoi(a[i])
			if size < 48 || size > 4096 {
				fmt.Fprintln(os.Stderr, "--size needs a number of MB from 48 to 4096")
				return 2
			}
		case a[i] == "--disk" && i+1 < len(a):
			i++
			disk = a[i]
		case a[i] == "-o" && i+1 < len(a):
			i++
			out = a[i]
		case a[i] == "--icon" && i+1 < len(a):
			i++
			icon = a[i]
		case a[i] == "--windowed" || a[i] == "-w":
			win = true
		case a[i] == "--console":
			console = true
		case strings.HasPrefix(a[i], "-"):
			fmt.Fprintf(os.Stderr, "unknown option '%s'\n", a[i])
			return 2
		default:
			file = a[i]
		}
	}
	if file == "" {
		need(nil)
	}
	b := newBuild(file)
	b.windowed = win
	b.console = console
	b.icon = icon
	b.bare, b.size, b.disk = bare, size, disk
	if bare {
		if out == "" {
			out = strings.TrimSuffix(filepath.Base(file), ".mcode") + ".img"
		}
	} else if out == "" {
		out = strings.TrimSuffix(filepath.Base(file), ".mcode") + exeSuffix
	} else if exeSuffix != "" && filepath.Ext(out) == "" {
		out += exeSuffix
	}
	exe, ok := b.compile(out)
	if !ok {
		return 1
	}
	st, _ := os.Stat(exe)
	fmt.Printf("%s %s (%d KB)\n", color("92", "built"), out, (st.Size()+1023)/1024)
	return 0
}

func cmdCheck(a []string) int {
	js := false
	if len(a) > 0 && a[0] == "--json" {
		js = true
		a = a[1:]
	}
	need(a)
	b := newBuild(a[0])
	b.check0()
	if js {
		type jd struct {
			File           string
			Line, Col, End int
			Message, Hint  string
			Warning        bool
		}
		out := []jd{}
		for _, d := range b.c.Diags {
			f := ""
			if d.Pos.File != nil {
				f = d.Pos.File.Path
			}
			out = append(out, jd{f, d.Pos.Line, d.Pos.Col, d.End, d.Msg, d.Hint, d.Warn})
		}
		j, _ := json.Marshal(out)
		fmt.Println(string(j))
		return 0
	}
	if printDiags(b.c, true) > 0 {
		return 1
	}
	fmt.Println(color("92", "ok"), "no mistakes found")
	return 0
}

func cmdTest(a []string) int {
	need(a)
	code := 0
	for _, f := range a {
		b := newBuild(f)
		b.tests = true
		b.quick = true
		exe, ok := b.compile(b.cachePath())
		if !ok {
			code = 1
			continue
		}
		fmt.Println(filepath.Base(f))
		c := exec.Command(exe)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := c.Run(); err != nil {
			code = 1
		}
	}
	return code
}

func cmdLibs(a []string) int {
	if len(a) == 0 {
		names := libNames()
		fmt.Printf("%d libraries (use one with 'use name'):\n\n", len(names))
		for _, n := range names {
			t, _ := std(n)
			doc := ""
			if strings.HasPrefix(t, "##") {
				doc = strings.TrimSpace(strings.TrimLeft(strings.SplitN(t, "\n", 2)[0], "#"))
			}
			fmt.Printf("  %-12s %s\n", n, doc)
		}
		return 0
	}
	t, ok := std(a[0])
	if !ok {
		fmt.Fprintf(os.Stderr, "there is no library named '%s'\n", a[0])
		return 1
	}
	fmt.Print(lang.DocText(a[0], t))
	return 0
}

func runStudio(a []string) int {
	dir := ""
	port := 0
	noOpen := false
	for i := 0; i < len(a); i++ {
		switch {
		case a[i] == "--port" && i+1 < len(a):
			i++
			fmt.Sscan(a[i], &port)
		case a[i] == "--no-open":
			noOpen = true
		default:
			dir = a[i]
		}
	}
	c := studioConfig()
	c.Dir, c.Port, c.NoOpen = dir, port, noOpen
	return studio.Run(c)
}

func studioConfig() studio.Config {
	self, _ := os.Executable()
	return studio.Config{Std: std, Libs: libNames(), Version: version, Self: self, Examples: examplesDir(), Kinds: templateNames(), Guides: guides(), New: createProject}
}
