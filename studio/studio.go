// Package studio serves the Mcode Studio editor. The window is a browser in
// "app" mode; everything stays on this computer.
package studio

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"mcode/lang"
)

type Config struct {
	Std      func(string) (string, bool)
	Libs     []string
	Version  string
	Self     string
	Dir      string
	Port     int
	NoOpen   bool
	Examples string
	Kinds    []string
	Guides   map[string]string // language -> markdown
	New      func(kind, dir string) error
}

//go:embed web
var webFS embed.FS

type server struct {
	Config
	token   string
	host    string
	mu      sync.Mutex
	clients map[chan []byte]bool
	seen    time.Time // when the last window was connected
	had     bool
	prog    *program
	checkMu sync.Mutex
}

// Run starts the editor and returns when its window is closed.
func Run(c Config) int {
	b := make([]byte, 24)
	rand.Read(b)
	s := &server{Config: c, token: hex.EncodeToString(b), clients: map[chan []byte]bool{}, seen: time.Now()}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", c.Port))
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot start Mcode Studio:", err)
		return 1
	}
	s.host = ln.Addr().String()
	srv := &http.Server{Handler: s.guard(s.routes()), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	url := "http://" + s.host + "/?key=" + s.token
	if c.NoOpen {
		fmt.Println(url)
	} else if err := openWindow(url); err != nil {
		fmt.Fprintln(os.Stderr, "cannot open a browser window. Open this address yourself:\n"+url)
	}
	// stay as long as a window is open
	for {
		time.Sleep(time.Second)
		s.mu.Lock()
		n, seen, had := len(s.clients), s.seen, s.had
		s.mu.Unlock()
		limit := 120 * time.Second // time for the first start of the browser
		if had {
			limit = 8 * time.Second // a reload needs a moment
		}
		if n == 0 && time.Since(seen) > limit && !c.NoOpen {
			break
		}
	}
	s.stop()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	return 0
}

// guard lets only our own window in: other web pages and programs do not know
// the key, and a foreign page cannot use the cookie because of its origin.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.host && r.Host != strings.Replace(s.host, "127.0.0.1", "localhost", 1) {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		if k := r.URL.Query().Get("key"); r.URL.Path == "/" && s.right(k) {
			http.SetCookie(w, &http.Cookie{Name: s.cookie(), Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie(s.cookie())
		if err != nil || !s.right(c.Value) {
			http.Error(w, "Please open Mcode Studio from the Start menu.", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'")
		next.ServeHTTP(w, r)
	})
}

func (s *server) right(k string) bool {
	return subtle.ConstantTimeCompare([]byte(k), []byte(s.token)) == 1
}

// cookies ignore the port, so two open editors need different names
func (s *server) cookie() string { return "mcode" + s.host[strings.LastIndexByte(s.host, ':')+1:] }

type args struct {
	Path, Text, To, Kind, Name, Query, Mode, Line, Lang string
	L, C                                                int
	Args                                                []string
	Files                                               map[string]string
	Console                                             bool
	Dir                                                 bool
	Settings                                            json.RawMessage
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(web)))
	mux.HandleFunc("/api/events", s.events)
	mux.HandleFunc("/api/raw", s.raw)
	api := func(name string, f func(a *args) (any, error)) {
		mux.HandleFunc("/api/"+name, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				http.Error(w, "use POST", http.StatusMethodNotAllowed)
				return
			}
			a := &args{}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(a); err != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			v, err := f(a)
			if err != nil {
				json.NewEncoder(w).Encode(map[string]any{"error": friendly(err)})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"ok": v})
		})
	}
	api("state", s.state)
	api("settings", s.saveSettings)
	api("list", s.list)
	api("read", s.read)
	api("write", func(a *args) (any, error) { return true, writeFile(a.Path, a.Text) })
	api("create", s.create)
	api("rename", s.rename)
	api("delete", func(a *args) (any, error) { return true, trash(a.Path) })
	api("project", s.project)
	api("examples", s.examples)
	api("example", s.example)
	api("search", s.search)
	api("files", s.files)
	api("check", s.check)
	api("complete", s.complete)
	api("docs", s.docs)
	api("guide", func(a *args) (any, error) { return s.Guides[a.Lang], nil })
	api("run", s.run)
	api("input", s.input)
	api("stop", func(a *args) (any, error) { s.stop(); return true, nil })
	api("open", func(a *args) (any, error) { return true, openOutside(a.Path) })
	return mux
}

func friendly(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		n := filepath.Base(pe.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "'" + n + "' does not exist"
		case errors.Is(err, fs.ErrPermission):
			return "no permission for '" + n + "'"
		case errors.Is(err, fs.ErrExist):
			return "'" + n + "' already exists"
		}
	}
	return err.Error()
}

// ------------------------------------------------------------ state

func home() string { h, _ := os.UserHomeDir(); return h }

func projectsDir() string {
	d := filepath.Join(home(), "Documents")
	if _, err := os.Stat(d); err != nil {
		d = home()
	}
	return filepath.Join(d, "Mcode Projects")
}

func settingsFile() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = home()
	}
	return filepath.Join(d, "Mcode", "studio.json")
}

func (s *server) state(a *args) (any, error) {
	var set json.RawMessage
	if b, err := os.ReadFile(settingsFile()); err == nil && json.Valid(b) {
		set = b
	}
	dir, file := "", ""
	if s.Dir != "" {
		dir, _ = filepath.Abs(s.Dir)
		if st, err := os.Stat(dir); err == nil && !st.IsDir() {
			file = dir
			dir = filepath.Dir(dir)
		}
	}
	return map[string]any{"version": s.Version, "folder": dir, "file": file, "settings": set, "projects": projectsDir(), "kinds": s.Kinds,
		"libs": s.Libs, "sep": string(filepath.Separator), "os": runtime.GOOS, "home": home()}, nil
}

func (s *server) saveSettings(a *args) (any, error) {
	os.MkdirAll(filepath.Dir(settingsFile()), 0o755)
	return true, os.WriteFile(settingsFile(), a.Settings, 0o644)
}

// ------------------------------------------------------------ files

type entry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
}

func hidden(n string) bool {
	return strings.HasPrefix(n, ".") || n == "node_modules" || n == "$RECYCLE.BIN" || strings.HasSuffix(n, "-wal") || strings.HasSuffix(n, "-shm")
}

func (s *server) list(a *args) (any, error) {
	if a.Path == "" { // the places to start from
		out := []entry{{"Mcode Projects", projectsDir(), true}, {"Home", home(), true}}
		os.MkdirAll(projectsDir(), 0o755)
		if runtime.GOOS == "windows" {
			for c := 'A'; c <= 'Z'; c++ {
				d := string(c) + ":\\"
				if _, err := os.Stat(d); err == nil {
					out = append(out, entry{d, d, true})
				}
			}
		} else {
			out = append(out, entry{"/", "/", true})
		}
		return map[string]any{"path": "", "parent": "", "items": out}, nil
	}
	es, err := os.ReadDir(a.Path)
	if err != nil {
		return nil, err
	}
	out := []entry{}
	for _, e := range es {
		p := filepath.Join(a.Path, e.Name())
		d := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			if st, err := os.Stat(p); err == nil {
				d = st.IsDir()
			}
		}
		if hidden(e.Name()) || a.Dir && !d {
			continue
		}
		out = append(out, entry{e.Name(), p, d})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	parent := filepath.Dir(a.Path)
	if parent == a.Path {
		parent = ""
	}
	return map[string]any{"path": a.Path, "parent": parent, "items": out}, nil
}

func (s *server) read(a *args) (any, error) {
	st, err := os.Stat(a.Path)
	if err != nil {
		return nil, err
	}
	if st.Size() > 8<<20 {
		return nil, errors.New("this file is too large for the editor")
	}
	b, err := os.ReadFile(a.Path)
	if err != nil {
		return nil, err
	}
	for _, c := range b[:min(len(b), 8000)] {
		if c == 0 {
			return nil, errors.New("this is not a text file")
		}
	}
	t := strings.TrimPrefix(string(b), "\ufeff")
	return map[string]any{"text": strings.ReplaceAll(t, "\r\n", "\n"), "path": a.Path}, nil
}

// raw shows pictures
func (s *server) raw(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".ico", ".svg":
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
		http.ServeFile(w, r, p)
	default:
		http.Error(w, "not a picture", http.StatusForbidden)
	}
}

// writeFile replaces a file in one step, so that a crash cannot destroy it.
func writeFile(p, text string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".saving"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return os.WriteFile(p, []byte(text), 0o644)
	}
	return nil
}

func badName(n string) bool {
	return n == "" || n == "." || n == ".." || strings.ContainsAny(n, "\\/:*?\"<>|") || len(n) > 200
}

func (s *server) create(a *args) (any, error) {
	if badName(a.Name) {
		return nil, fmt.Errorf("'%s' cannot be used as a name", a.Name)
	}
	p := filepath.Join(a.Path, a.Name)
	if _, err := os.Lstat(p); err == nil {
		return nil, fmt.Errorf("'%s' already exists", a.Name)
	}
	if a.Dir {
		return p, os.Mkdir(p, 0o755)
	}
	return p, os.WriteFile(p, []byte(a.Text), 0o644)
}

func (s *server) rename(a *args) (any, error) {
	if badName(a.Name) {
		return nil, fmt.Errorf("'%s' cannot be used as a name", a.Name)
	}
	to := filepath.Join(filepath.Dir(a.Path), a.Name)
	if _, err := os.Lstat(to); err == nil && !strings.EqualFold(to, a.Path) {
		return nil, fmt.Errorf("'%s' already exists", a.Name)
	}
	return to, os.Rename(a.Path, to)
}

func (s *server) project(a *args) (any, error) {
	if badName(a.Name) {
		return nil, fmt.Errorf("'%s' cannot be used as a name", a.Name)
	}
	dir := filepath.Join(a.Path, a.Name)
	if a.Path == "" {
		dir = filepath.Join(projectsDir(), a.Name)
	}
	if err := s.New(a.Kind, dir); err != nil {
		return nil, err
	}
	return map[string]any{"folder": dir, "file": filepath.Join(dir, "main.mcode")}, nil
}

func (s *server) examples(a *args) (any, error) {
	type ex struct {
		Name string `json:"name"`
		Doc  string `json:"doc"`
	}
	out := []ex{}
	es, _ := os.ReadDir(s.Examples)
	for _, e := range es {
		if !strings.HasSuffix(e.Name(), ".mcode") {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(s.Examples, e.Name()))
		l, _, _ := strings.Cut(string(b), "\n")
		out = append(out, ex{strings.TrimSuffix(e.Name(), ".mcode"), strings.TrimSpace(strings.TrimLeft(l, "# "))})
	}
	return out, nil
}

// example copies an example to the user's own folder, where it can be changed.
func (s *server) example(a *args) (any, error) {
	if badName(a.Name) {
		return nil, errors.New("bad name")
	}
	b, err := os.ReadFile(filepath.Join(s.Examples, a.Name+".mcode"))
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(projectsDir(), "Examples")
	p := filepath.Join(dir, a.Name+".mcode")
	if _, err := os.Stat(p); err != nil {
		if err := writeFile(p, string(b)); err != nil {
			return nil, err
		}
	}
	return map[string]any{"folder": dir, "file": p}, nil
}

func walk(dir string, f func(p string) bool) {
	n := 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != dir && hidden(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		n++
		if n > 20000 || !f(p) {
			return filepath.SkipAll
		}
		return nil
	})
}

func (s *server) files(a *args) (any, error) {
	out := []string{}
	walk(a.Path, func(p string) bool {
		if r, err := filepath.Rel(a.Path, p); err == nil {
			out = append(out, r)
		}
		return len(out) < 3000
	})
	return out, nil
}

func (s *server) search(a *args) (any, error) {
	type hit struct {
		Path string `json:"path"`
		Rel  string `json:"rel"`
		Line int    `json:"line"`
		Col  int    `json:"col"`
		Text string `json:"text"`
	}
	out := []hit{}
	q := strings.ToLower(a.Query)
	if strings.TrimSpace(q) == "" {
		return out, nil
	}
	walk(a.Path, func(p string) bool {
		st, err := os.Stat(p)
		if err != nil || st.Size() > 2<<20 {
			return true
		}
		b, err := os.ReadFile(p)
		if err != nil || strings.IndexByte(string(b[:min(len(b), 4000)]), 0) >= 0 {
			return true
		}
		rel, _ := filepath.Rel(a.Path, p)
		for i, l := range strings.Split(string(b), "\n") {
			if c := strings.Index(strings.ToLower(l), q); c >= 0 {
				t := strings.TrimRight(l, "\r")
				if len([]rune(t)) > 200 {
					t = string([]rune(t)[:200])
				}
				out = append(out, hit{p, rel, i + 1, len([]rune(strings.ToLower(l)[:c])) + 1, t})
				if len(out) >= 500 {
					return false
				}
			}
		}
		return true
	})
	return out, nil
}

// ------------------------------------------------------------ language

func (s *server) opts(a *args) lang.Options {
	o := map[string]string{}
	for p, t := range a.Files {
		o[p] = t
	}
	o[a.Path] = a.Text
	return lang.Options{Std: s.Std, Overlay: o, Info: true}
}

func (s *server) check(a *args) (v any, err error) {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			v, err = map[string]any{"diags": []any{}, "infos": []any{}}, nil
		}
	}()
	c := lang.Check(a.Path, s.opts(a))
	type diag struct {
		File string `json:"file"`
		Line int    `json:"line"`
		Col  int    `json:"col"`
		End  int    `json:"end"`
		Msg  string `json:"msg"`
		Hint string `json:"hint"`
		Warn bool   `json:"warn"`
	}
	type info struct {
		Line    int    `json:"l"`
		Col     int    `json:"c"`
		End     int    `json:"e"`
		Kind    string `json:"k"`
		Type    string `json:"t"`
		Doc     string `json:"d"`
		DefFile string `json:"df"`
		DefLine int    `json:"dl"`
	}
	syntax := false
	for _, d := range c.Diags {
		syntax = syntax || d.Syntax
	}
	ds := []diag{}
	for _, d := range c.Diags {
		if syntax && !d.Syntax || len(ds) >= 100 {
			continue
		}
		f := ""
		if d.Pos.File != nil {
			f = d.Pos.File.Path
		}
		ds = append(ds, diag{f, d.Pos.Line, d.Pos.Col, d.End, d.Msg, d.Hint, d.Warn})
	}
	is := []info{}
	for _, i := range c.Infos {
		df := ""
		if i.Def.File != nil {
			df = i.Def.File.Path
		}
		is = append(is, info{i.Line, i.Col, i.End, i.Kind, i.Type, i.Doc, df, i.Def.Line})
	}
	return map[string]any{"diags": ds, "infos": is}, nil
}

func (s *server) complete(a *args) (v any, err error) {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			v, err = []any{}, nil
		}
	}()
	type item struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		Type string `json:"type"`
		Doc  string `json:"doc"`
	}
	out := []item{}
	for _, c := range lang.CompleteAt(a.Path, a.Text, a.L, a.C, s.opts(a)) {
		out = append(out, item{c.Name, c.Kind, c.Type, c.Doc})
	}
	return out, nil
}

func (s *server) docs(a *args) (any, error) {
	type item struct {
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Sig   string `json:"sig"`
		Doc   string `json:"doc"`
		Owner string `json:"owner"`
	}
	if a.Name != "" {
		t, ok := s.Std(a.Name)
		if !ok {
			return nil, fmt.Errorf("there is no library named '%s'", a.Name)
		}
		sum, items := lang.Docs(a.Name, t)
		out := []item{}
		for _, i := range items {
			out = append(out, item{i.Kind, i.Name, i.Sig, i.Doc, i.Owner})
		}
		return map[string]any{"name": a.Name, "doc": sum, "items": out}, nil
	}
	type lib struct {
		Name string `json:"name"`
		Doc  string `json:"doc"`
	}
	out := []lib{}
	for _, n := range s.Libs {
		t, _ := s.Std(n)
		l, _, _ := strings.Cut(t, "\n")
		out = append(out, lib{n, strings.TrimSpace(strings.TrimLeft(l, "#"))})
	}
	return out, nil
}

// ------------------------------------------------------------ events

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	ch := make(chan []byte, 256)
	s.mu.Lock()
	s.clients[ch] = true
	s.had = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.clients, ch)
		s.seen = time.Now()
		s.mu.Unlock()
	}()
	fmt.Fprint(w, ": hello\n\n")
	f.Flush()
	beat := time.NewTicker(5 * time.Second)
	defer beat.Stop()
	for {
		select {
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
		case <-beat.C:
			fmt.Fprint(w, ": still here\n\n")
		case <-r.Context().Done():
			return
		}
		f.Flush()
	}
}

func (s *server) send(v any) {
	b, _ := json.Marshal(v)
	s.mu.Lock()
	var cs []chan []byte
	for c := range s.clients {
		cs = append(cs, c)
	}
	s.mu.Unlock()
	for _, c := range cs {
		select {
		case c <- b:
		case <-time.After(3 * time.Second): // a window that no longer reads
		}
	}
}

func openOutside(p string) error {
	if !strings.HasPrefix(p, "http://") && !strings.HasPrefix(p, "https://") {
		if _, err := os.Stat(p); err != nil {
			return err
		}
	}
	if runtime.GOOS == "windows" {
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", p).Start()
	}
	return exec.Command("xdg-open", p).Start()
}
