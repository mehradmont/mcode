package studio

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// program is the program that runs in the output panel.
type program struct {
	id    int64
	cmd   *exec.Cmd
	stdin io.WriteCloser
	mu    sync.Mutex
	dead  bool // stopped by the user
}

func (s *server) current() *program { s.mu.Lock(); defer s.mu.Unlock(); return s.prog }

func (s *server) stop() {
	s.mu.Lock()
	p := s.prog
	s.prog = nil
	s.mu.Unlock()
	if p == nil {
		return
	}
	p.mu.Lock()
	p.dead = true
	c := p.cmd
	p.mu.Unlock()
	if c != nil {
		killTree(c)
	}
}

func (s *server) input(a *args) (any, error) {
	p := s.current()
	if p == nil {
		return nil, errors.New("no program is running")
	}
	p.mu.Lock()
	w := p.stdin
	p.mu.Unlock()
	if w == nil {
		return nil, errors.New("the program is not ready yet")
	}
	_, err := io.WriteString(w, a.Text)
	return true, err
}

// run compiles and starts a file. Mode: run, test, build or window (an own
// console window for programs that draw on the console).
func (s *server) run(a *args) (any, error) {
	s.stop()
	p := &program{id: time.Now().UnixNano() / 1000}
	s.mu.Lock()
	s.prog = p
	s.mu.Unlock()
	go s.work(p, a)
	return p.id, nil
}

func (s *server) work(p *program, a *args) {
	out := func(kind, t string) { s.send(map[string]any{"type": "out", "id": p.id, "kind": kind, "text": t}) }
	done := func(code int, began time.Time) {
		p.mu.Lock()
		dead := p.dead
		p.mu.Unlock()
		s.mu.Lock()
		if s.prog == p {
			s.prog = nil
		}
		s.mu.Unlock()
		s.send(map[string]any{"type": "exit", "id": p.id, "code": code, "ms": time.Since(began).Milliseconds(), "stopped": dead, "mode": a.Mode})
	}
	start := func(c *exec.Cmd) error {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.dead {
			return errors.New("stopped")
		}
		if err := c.Start(); err != nil {
			return err
		}
		p.cmd = c
		return nil
	}
	dir := filepath.Dir(a.Path)
	began := time.Now()
	if a.Mode == "build" {
		exe := strings.TrimSuffix(a.Path, ".mcode") + exeSuffix
		b := []string{"build", a.Path, "-o", exe}
		for _, n := range []string{strings.TrimSuffix(a.Path, ".mcode") + ".ico", filepath.Join(dir, "icon.ico")} {
			if _, err := os.Stat(n); err == nil {
				b = append(b, "--icon", n)
				break
			}
		}
		c := command(s.Self, b...)
		c.Dir = dir
		var sb strings.Builder
		c.Stdout, c.Stderr = &sb, &sb
		if err := start(c); err != nil {
			out("err", err.Error()+"\n")
			done(1, began)
			return
		}
		if c.Wait() != nil {
			out("err", sb.String())
			done(1, began)
			return
		}
		st, _ := os.Stat(exe)
		s.send(map[string]any{"type": "built", "id": p.id, "path": exe, "size": st.Size()})
		done(0, began)
		return
	}
	// compile first, so that mistakes are not mixed with the program's output
	ca := []string{"__exe", a.Path}
	if a.Mode == "test" {
		ca = []string{"__exe", "--test", a.Path}
	}
	c := command(s.Self, ca...)
	c.Dir = dir
	var so, se strings.Builder
	c.Stdout, c.Stderr = &so, &se
	if err := start(c); err != nil {
		out("err", err.Error()+"\n")
		done(1, began)
		return
	}
	if c.Wait() != nil {
		out("err", se.String())
		done(1, began)
		return
	}
	exe := strings.TrimSpace(so.String())
	s.send(map[string]any{"type": "started", "id": p.id, "ms": time.Since(began).Milliseconds()})
	began = time.Now()
	if a.Mode == "window" {
		c = consoleWindow(exe, a.Args)
		c.Dir = dir
		if err := start(c); err != nil {
			out("err", err.Error()+"\n")
		}
		c.Wait()
		done(0, began)
		return
	}
	c = command(exe, a.Args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "MCODE_UNBUFFERED=1")
	in, _ := c.StdinPipe()
	r, w, err := os.Pipe()
	if err != nil {
		done(1, began)
		return
	}
	c.Stdout, c.Stderr = w, w
	if err := start(c); err != nil {
		w.Close()
		r.Close()
		out("err", fmt.Sprintf("could not start the program: %s\n", err))
		done(1, began)
		return
	}
	p.mu.Lock()
	p.stdin = in
	p.mu.Unlock()
	w.Close()
	finished := make(chan bool)
	go func() { pump(r, func(t string) { out("out", t) }); close(finished) }()
	err = c.Wait()
	select { // a background process of the program may keep the pipe open
	case <-finished:
	case <-time.After(700 * time.Millisecond):
	}
	r.Close()
	code := 0
	if err != nil {
		code = 1
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		}
	}
	done(code, began)
}

const (
	outRate = 32 << 10  // bytes for the window per tick
	outKeep = 512 << 10 // waiting output; a flood drops its oldest part
)

// pump passes on what the program says in packets, about 25 times a second. A
// program that says far too much keeps its speed: the window gets the newest part.
func pump(r io.Reader, send func(string)) {
	var mu sync.Mutex
	var wait []byte
	ended, skipped := false, false
	wake := make(chan bool, 1)
	go func() {
		buf := make([]byte, 64<<10)
		for {
			n, err := r.Read(buf)
			mu.Lock()
			wait = append(wait, buf[:n]...)
			if len(wait) > outKeep {
				rest := wait[len(wait)-outKeep/2:]
				if i := bytes.IndexByte(rest, '\n'); i >= 0 {
					rest = rest[i+1:]
				}
				wait = append([]byte(nil), rest...)
				skipped = true
			}
			ended = err != nil
			mu.Unlock()
			select {
			case wake <- true:
			default:
			}
			if err != nil {
				return
			}
		}
	}()
	for range wake {
		for {
			mu.Lock()
			n, last, skip := len(wait), ended, skipped
			if n > outRate && !last {
				n = outRate
			}
			if !last || n < len(wait) { // keep letters whole
				for k := 1; k <= 3 && k <= n; k++ {
					if b := wait[n-k]; b >= 0xC0 {
						if !utf8.FullRune(wait[n-k : n]) {
							n -= k
						}
						break
					} else if b < 0x80 {
						break
					}
				}
			}
			t := string(wait[:n])
			wait = wait[n:]
			skipped = false
			more := len(wait) > 0 && n > 0
			mu.Unlock()
			if skip {
				t = "\n[...]\n" + t
			}
			if t != "" {
				send(strings.ToValidUTF8(t, "\uFFFD"))
			}
			if last {
				return
			}
			time.Sleep(40 * time.Millisecond)
			if !more {
				break
			}
		}
	}
}
