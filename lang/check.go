package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Module is a loaded source file.
type Module struct {
	Name  string
	Src   *Source
	AST   *FileAST
	Std   bool
	syms  map[string]*Sym
	uses  map[string]*Module
	init  *Inst
	cname string
	state int
	fc    *fctx
	scope *scope
	dir   string
	order int
	stmts []*topStmt
}

type symKind int

const (
	symFunc symKind = iota
	symType
	symGlobal
	symVariant
	symModule
)

// Sym is a module level name.
type Sym struct {
	Kind symKind
	Name string
	Fn   *FuncDecl
	Ty   *TypeDecl
	Var  *Var
	Top  *topStmt
	Vi   int // variant index
	Mod  *Module
	Pos  Pos
}

type topStmt struct {
	s     Stmt
	mod   *Module
	nodes []*Node
	state int
	late  bool
}

type scope struct {
	up    *scope
	names map[string]*Var
	fn    *Inst
}

// fctx is the state while elaborating one function body.
type fctx struct {
	fn     *Inst
	mod    *Module
	scope  *scope
	env    map[string]*Type
	narrow map[string]*Type
	loop   int
	me     *Var
	up     *fctx
	td     *TypeDecl
	diags  int // problems found before this body
}

// SymInfo describes one name occurrence for editors.
type SymInfo struct {
	Line, Col, End int
	Kind, Name     string
	Type           string
	Doc            string
	Def            Pos
}

// Completion is an editor completion item.
type Completion struct {
	Name, Kind, Type, Doc string
}

type pendCall struct {
	n    *Node
	from string
}

type Checker struct {
	in      *interner
	Diags   []*Diag
	mods    map[string]*Module
	order   []*Module
	main    *Module
	core    *Module
	exts    map[string][]*FuncDecl
	fc      *fctx
	varID   int
	fnID    int
	insts   []*Inst
	pend    []pendCall
	need    []needItem
	needed  map[string]bool
	widen   map[Pos]bool
	rewiden bool
	decls   []*FuncDecl
	allT    []*TypeDecl
	tests   bool
	TestFns []*Inst
	TestNm  []string
	overlay map[string]string
	std     func(string) (string, bool)
	Infos   []SymInfo
	info    bool
	Comps   []Completion
	depth   int
	parsed  map[string]*FileAST
	fromFn  []string
	seenD   map[string]bool
	Libs    map[string]bool
	Uses    map[string]bool
	userPos map[string]Pos
	// minst maps type+method to the instance used by helpers and vtables.
	minst map[string]*Inst
	// Embeds lists the files that become part of the program.
	Embeds []string
	// Windows is set when the program is made for Windows (or without a system).
	Windows bool
}

type needItem struct {
	kind string // str, eq, any, from, hash, cmp, vt
	t    *Type
	t2   *Type
}

// Options configures a compile.
type Options struct {
	Std     func(name string) (string, bool)
	Overlay map[string]string // path -> text
	Tests   bool
	Info    bool
}

// Check loads and type checks the program at path.
func Check(path string, opt Options) *Checker {
	widen := map[Pos]bool{}
	parsed := map[string]*FileAST{}
	var c *Checker
	for pass := 0; pass < 12; pass++ {
		c = &Checker{in: newInterner(), mods: map[string]*Module{}, exts: map[string][]*FuncDecl{}, needed: map[string]bool{},
			widen: widen, std: opt.Std, overlay: opt.Overlay, tests: opt.Tests, info: opt.Info, parsed: parsed, seenD: map[string]bool{}, Libs: map[string]bool{}, Uses: map[string]bool{}, userPos: map[string]Pos{}, minst: map[string]*Inst{}}
		c.run(path)
		if !c.rewiden {
			break
		}
	}
	sort.SliceStable(c.Diags, func(i, j int) bool {
		a, b := c.Diags[i].Pos, c.Diags[j].Pos
		if a.File != b.File {
			return false
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Col < b.Col
	})
	return c
}

// Errors reports whether any real errors were found.
func (c *Checker) Errors() bool {
	for _, d := range c.Diags {
		if !d.Warn {
			return true
		}
	}
	return false
}

func (c *Checker) report(d *Diag) {
	if d.Warn && d.Pos.File != nil && strings.HasPrefix(d.Pos.File.Path, "std:") {
		return
	}
	k := fmt.Sprintf("%s:%s", d.Pos, d.Msg)
	if c.seenD[k] {
		return
	}
	c.seenD[k] = true
	c.Diags = append(c.Diags, d)
}

func (c *Checker) fail(p Pos, format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	hint := ""
	if i := strings.Index(msg, "\n"); i >= 0 {
		hint = msg[i+1:]
		msg = msg[:i]
	}
	d := &Diag{Pos: p, Msg: msg, Hint: hint}
	// errors inside the standard library are reported at the user's call
	if p.File != nil && strings.HasPrefix(p.File.Path, "std:") && len(c.fromFn) > 0 && os.Getenv("MCODE_DEBUG") == "" {
		for i := len(c.fromFn) - 1; i >= 0; i-- {
			if u, ok := c.userPos[c.fromFn[i]]; ok {
				d.Msg = msg + " (inside " + strings.TrimSuffix(p.File.Name, ".mcode") + " library)"
				d.Pos = u
				break
			}
		}
	} else if len(c.fromFn) > 0 {
		if f := c.fromFn[len(c.fromFn)-1]; f != "" {
			d.Hint = strings.TrimSpace(hint + "\n" + "in the use at " + f)
		}
	}
	panic(d)
}

func (c *Checker) try(f func()) (ok bool) {
	fc := c.fc
	var saved fctx
	if fc != nil {
		saved = *fc
	}
	from := len(c.fromFn)
	defer func() {
		if r := recover(); r != nil {
			d, isD := r.(*Diag)
			if !isD {
				panic(r)
			}
			if d.Msg != "" {
				c.report(d)
			}
			c.fc = fc
			if fc != nil {
				*fc = saved
			}
			c.fromFn = c.fromFn[:from]
			ok = false
		}
	}()
	f()
	return true
}

func (c *Checker) run(path string) {
	c.try(func() { c.core = c.loadStd("core", Pos{}) })
	if c.core == nil {
		return
	}
	c.try(func() { c.main = c.loadFile(path, Pos{}) })
	if c.main == nil {
		return
	}
	// module bodies in dependency order
	for _, m := range c.order {
		c.initModule(m)
	}
	// check all concrete functions of user modules
	for _, m := range c.order {
		if m.Std && !(c.tests && m == c.main) {
			continue
		}
		for _, f := range m.AST.Funcs {
			c.checkDecl(f, nil)
		}
		for _, td := range m.AST.Types {
			td := td
			if len(td.TParams) > 0 || td.Kind == "alias" {
				continue
			}
			c.try(func() {
				t := c.in.mk(kindOf(td), td, nil)
				c.ready(t)
				for _, ix := range td.Is {
					it := c.in.resolve(c.typeX(ix, c.modCtx(m)))
					if it.K != KIface {
						c.fail(ix.P(), "'%s' is not an interface", c.in.str(it))
					}
					c.checkIface(t, it, td.Pos)
				}
			})
			for _, f := range td.Methods {
				if td.Kind != "interface" {
					c.checkDecl(f, map[string]*Type{})
				}
			}
		}
		for _, e := range m.AST.Exts {
			if len(e.TParams) == 0 {
				for _, f := range e.Methods {
					c.checkDecl(f, map[string]*Type{})
				}
			}
		}
	}
	if c.tests && c.main != nil {
		for i, t := range c.main.AST.Tests {
			t := t
			in := c.newInst(fmt.Sprintf("test_%d", i), t.Pos)
			in.Mod = c.main
			in.Ret = tVoid
			c.insts = append(c.insts, in)
			c.withCtx(&fctx{fn: in, mod: c.main, scope: &scope{up: c.main.scope, names: map[string]*Var{}, fn: in}, narrow: map[string]*Type{}}, func() {
				in.Body = c.block(t.Body)
			})
			in.state = 2
			c.TestFns = append(c.TestFns, in)
			c.TestNm = append(c.TestNm, t.Name)
		}
		for _, ts := range c.main.stmts {
			if ts.late && c.main.init != nil {
				c.main.init.Body = append(c.main.init.Body, ts.nodes...)
			}
		}
	}
	c.finish()
}

func (c *Checker) checkDecl(f *FuncDecl, env map[string]*Type) {
	if f.Extern != "" {
		c.try(func() {
			fc := c.modCtx(f.Mod)
			for _, p := range f.Params {
				if p.Type == nil {
					c.fail(p.Pos, "extern function parameters need a type")
				}
				c.typeX(p.Type, fc)
			}
		})
		return
	}
	if len(f.TParams) > 0 || len(f.impl) > 0 {
		return
	}
	c.try(func() {
		if env == nil {
			env = map[string]*Type{}
		}
		in := c.getInst(f, env, f.Pos)
		c.elabInst(in)
	})
}

func kindOf(td *TypeDecl) Kind {
	switch td.Kind {
	case "type":
		return KRecord
	case "choice":
		return KChoice
	case "interface":
		return KIface
	}
	return KBad
}

// ------------------------------------------------------------------ modules

func (c *Checker) read(path string) (string, bool) {
	if t, ok := c.overlay[path]; ok {
		return t, true
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// UsesStd tells whether one of the user's files uses one of these libraries.
func (c *Checker) UsesStd(names ...string) bool {
	for _, m := range c.mods {
		if m.Std {
			continue
		}
		for _, u := range m.uses {
			for _, n := range names {
				if u.Std && u.Name == n {
					return true
				}
			}
		}
	}
	return false
}

func (c *Checker) loadStd(name string, at Pos) *Module {
	key := "std:" + name
	if m := c.mods[key]; m != nil {
		return m
	}
	txt, ok := c.std(name)
	if !ok {
		return nil
	}
	return c.load(&Source{Name: name + ".mcode", Path: key, Text: txt}, name, true, "")
}

func (c *Checker) loadFile(path string, at Pos) *Module {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if m := c.mods[abs]; m != nil {
		return m
	}
	txt, ok := c.read(abs)
	if !ok {
		c.fail(at, "cannot open the file '%s'", path)
	}
	name := strings.TrimSuffix(filepath.Base(abs), ".mcode")
	return c.load(&Source{Name: filepath.Base(abs), Path: abs, Text: txt}, name, false, filepath.Dir(abs))
}

func (c *Checker) load(src *Source, name string, std bool, dir string) *Module {
	m := &Module{Name: name, Src: src, Std: std, syms: map[string]*Sym{}, uses: map[string]*Module{}, dir: dir}
	c.mods[src.Path] = m
	m.cname = cIdent(name)
	for _, o := range c.mods {
		if o != m && o.cname == m.cname {
			m.cname = fmt.Sprintf("%s_%d", cIdent(name), len(c.mods))
		}
	}
	m.AST = c.parsed[src.Path]
	if m.AST == nil {
		m.AST = Parse(src)
		c.parsed[src.Path] = m.AST
	} else {
		m.Src = m.AST.Src
	}
	for _, d := range m.AST.Diags {
		c.report(d)
	}
	add := func(s *Sym) {
		s.Mod = m
		if old := m.syms[s.Name]; old != nil {
			if s.Kind == symVariant || old.Kind == symVariant {
				if old.Kind == symVariant && s.Kind != symVariant {
					m.syms[s.Name] = s
				}
				return
			}
			c.report(&Diag{Pos: s.Pos, Msg: fmt.Sprintf("'%s' is already defined at line %d", s.Name, old.Pos.Line)})
			return
		}
		m.syms[s.Name] = s
	}
	prep := func(f *FuncDecl) {
		f.Mod = m
		f.insts = map[string]*Inst{}
		f.impl = nil
		for i, p := range f.Params {
			if p.Type == nil {
				f.impl = append(f.impl, fmt.Sprintf("$%d", i))
			}
		}
	}
	for _, f := range m.AST.Funcs {
		prep(f)
		add(&Sym{Kind: symFunc, Name: f.Name, Fn: f, Pos: f.Pos})
	}
	for _, td := range m.AST.Types {
		td.Mod = m
		td.methods = map[string]*FuncDecl{}
		for _, f := range td.Methods {
			prep(f)
			if td.methods[f.Name] != nil {
				c.report(&Diag{Pos: f.Pos, Msg: fmt.Sprintf("'%s' already has a function named '%s'", td.Name, f.Name)})
			}
			td.methods[f.Name] = f
		}
		c.allT = append(c.allT, td)
		if primNames[td.Name] != nil {
			c.report(&Diag{Pos: td.Pos, Msg: fmt.Sprintf("'%s' is a built-in type name", td.Name)})
			continue
		}
		add(&Sym{Kind: symType, Name: td.Name, Ty: td, Pos: td.Pos})
	}
	for _, td := range m.AST.Types {
		for i, v := range td.Variants {
			add(&Sym{Kind: symVariant, Name: v.Name, Ty: td, Vi: i, Pos: v.Pos})
		}
	}
	for _, e := range m.AST.Exts {
		e.Mod = m
		for _, f := range e.Methods {
			prep(f)
			c.exts[f.Name] = append(c.exts[f.Name], f)
		}
	}
	// tests run after everything above the last test; what stands below it is
	// left out unless a function needs it, so a program can end with app.run()
	last := 1 << 30
	if c.tests && c.main == nil && len(m.AST.Tests) > 0 {
		last = m.AST.Tests[len(m.AST.Tests)-1].Pos.Line
	}
	for _, s := range m.AST.Body {
		ts := &topStmt{s: s, mod: m, late: s.P().Line > last}
		m.stmts = append(m.stmts, ts)
		reg := func(name string, p Pos) {
			if old := m.syms[name]; old != nil && old.Kind == symGlobal {
				return
			}
			add(&Sym{Kind: symGlobal, Name: name, Top: ts, Pos: p})
		}
		switch x := s.(type) {
		case *SLet:
			for i, n := range x.Names {
				if old := m.syms[n]; old != nil && old.Kind == symGlobal {
					c.report(&Diag{Pos: x.NPos[i], Msg: fmt.Sprintf("'%s' is already defined at line %d", n, old.Pos.Line)})
				}
				reg(n, x.NPos[i])
			}
		case *SAssign:
			if x.Op == "=" {
				switch t := x.Target.(type) {
				case *EName:
					reg(t.Name, t.Pos)
				case *ETuple:
					for _, it := range t.Items {
						if n, ok := it.(*EName); ok {
							reg(n.Name, n.Pos)
						}
					}
				}
			}
		}
	}
	for _, u := range m.AST.Uses {
		u := u
		c.try(func() {
			var um *Module
			if !std && (u.Local || dir != "") {
				p := filepath.Join(dir, filepath.FromSlash(u.Path)+".mcode")
				if _, ok := c.read(p); ok {
					um = c.loadFile(p, u.Pos)
				} else if u.Local {
					c.fail(u.Pos, "cannot find the file '%s.mcode'", u.Path)
				}
			}
			if um == nil {
				if u.Path == "core" {
					c.fail(u.Pos, "'core' is always available and does not need 'use'")
				}
				um = c.loadStd(u.Path, u.Pos)
			}
			if um == nil {
				c.fail(u.Pos, "there is no library or file named '%s'%s", u.Path, c.suggest(u.Path, LibNames))
			}
			m.uses[u.As] = um
			c.addInfo(u.Pos, len([]rune(u.Path)), "module", u.Path, "library "+u.Path, "", Pos{File: um.Src, Line: 1, Col: 1})
			for i, n := range u.Names {
				s := um.syms[n]
				if s == nil || strings.HasPrefix(n, "_") {
					c.report(&Diag{Pos: u.NPos[i], Msg: fmt.Sprintf("'%s' has no '%s'%s", u.Path, n, c.suggest(n, um.names()))})
					continue
				}
				if old := m.syms[n]; old != nil && old.Mod == m {
					c.report(&Diag{Pos: u.NPos[i], Msg: fmt.Sprintf("'%s' is already defined in this file", n)})
					continue
				}
				m.syms[n] = s
			}
		})
	}
	c.order = append(c.order, m)
	return m
}

// LibNames lists the standard library modules (set by the driver).
var LibNames []string

func (m *Module) names() []string {
	var out []string
	for n := range m.syms {
		if !strings.HasPrefix(n, "_") {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func (c *Checker) modCtx(m *Module) *fctx {
	if m.fc == nil {
		in := c.newInst("init_"+m.cname, Pos{File: m.Src, Line: 1, Col: 1})
		in.Ret = tVoid
		in.Mod = m
		in.state = 1
		m.init = in
		m.scope = &scope{names: map[string]*Var{}, fn: in}
		m.fc = &fctx{fn: in, mod: m, scope: m.scope, narrow: map[string]*Type{}}
	}
	return m.fc
}

func (c *Checker) initModule(m *Module) {
	fc := c.modCtx(m)
	for _, ts := range m.stmts {
		if ts.late {
			continue
		}
		c.topStmt(ts)
		fc.fn.Body = append(fc.fn.Body, ts.nodes...)
	}
	fc.fn.state = 2
	c.insts = append(c.insts, fc.fn)
}

func (c *Checker) topStmt(ts *topStmt) {
	if ts.state != 0 {
		return
	}
	ts.state = 1
	fc := c.modCtx(ts.mod)
	old := c.fc
	c.fc = fc
	from := c.fromFn
	c.fromFn = nil
	c.try(func() { ts.nodes = c.stmt(ts.s) })
	c.fromFn = from
	c.fc = old
	ts.state = 2
}

func (c *Checker) newInst(name string, p Pos) *Inst {
	c.fnID++
	return &Inst{Name: name, Pos: p, id: c.fnID}
}

func (c *Checker) withCtx(fc *fctx, f func()) {
	fc.diags = len(c.Diags)
	old := c.fc
	c.fc = fc
	defer func() { c.fc = old }()
	f()
}

// ------------------------------------------------------------------ names

func lev(a, b string) int {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	d := make([]int, len(rb)+1)
	for j := range d {
		d[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		p := d[0]
		d[0] = i
		for j := 1; j <= len(rb); j++ {
			t := d[j]
			k := p
			if ra[i-1] != rb[j-1] {
				k++
			}
			d[j] = min(k, min(d[j]+1, d[j-1]+1))
			p = t
		}
	}
	return d[len(rb)]
}

func (c *Checker) suggest(n string, cands []string) string {
	best, bd := "", 99
	for _, x := range cands {
		if strings.HasPrefix(x, "_") {
			continue
		}
		if d := lev(n, x); d < bd {
			best, bd = x, d
		}
	}
	lim := 1 + len([]rune(n))/4
	if bd <= lim && best != "" && best != n {
		return fmt.Sprintf("\ndid you mean '%s'?", best)
	}
	// a short form or a long form: integer and int, max and maximum
	for _, x := range cands {
		if len(x) >= 3 && len(n) >= 3 && x != n && (strings.HasPrefix(n, x) || strings.HasPrefix(x, n)) && !strings.HasPrefix(x, "_") {
			return fmt.Sprintf("\ndid you mean '%s'?", x)
		}
	}
	return ""
}

// notInModule explains a name that a library does not have.
func (c *Checker) notInModule(m *Module, name string, p Pos) {
	if s := c.core.syms[name]; s != nil && s.Kind == symFunc && !strings.HasPrefix(name, "_") {
		c.fail(p, "'%s' has no '%s'\n'%s' needs no library, just write %s(...)", m.Name, name, name, name)
	}
	c.fail(p, "'%s' has no '%s'%s", m.Name, name, c.suggest(name, m.names()))
}

func (c *Checker) addInfo(p Pos, n int, kind, name, typ, doc string, def Pos) {
	if c.info && c.main == nil || c.info && c.main != nil && p.File == c.main.Src {
		c.Infos = append(c.Infos, SymInfo{Line: p.Line, Col: p.Col, End: p.Col + n, Kind: kind, Name: name, Type: typ, Doc: doc, Def: def})
	}
}

func (c *Checker) lookupVar(name string) *Var {
	for s := c.fc.scope; s != nil; s = s.up {
		if v := s.names[name]; v != nil {
			c.capture(v)
			return v
		}
	}
	return nil
}

// capture records the use of an outer function's variable by a closure.
func (c *Checker) capture(v *Var) {
	v.Used = true
	if v.Global {
		if c.fc.fn != v.Owner {
			v.InFunc = true
		}
		return
	}
	for f := c.fc.fn; f != nil && f != v.Owner; f = f.Parent {
		found := false
		for _, x := range f.Captures {
			if x == v {
				found = true
			}
		}
		if !found {
			f.Captures = append(f.Captures, v)
			v.Captured = true
		}
	}
}

func (c *Checker) lookupSym(name string) *Sym {
	if s := c.fc.mod.syms[name]; s != nil {
		return s
	}
	if s := c.core.syms[name]; s != nil && !strings.HasPrefix(name, "_") {
		return s
	}
	return nil
}

// globalVar returns the variable of a module level name, elaborating its
// definition when it is needed early.
func (c *Checker) globalVar(s *Sym, at Pos) *Var {
	if s.Var == nil {
		if s.Top.state == 1 {
			c.fail(at, "'%s' is used before it has a value", s.Name)
		}
		c.topStmt(s.Top)
	}
	if s.Var == nil {
		v := &Var{Name: s.Name, T: tBad, Global: true, Mod: s.Mod, Pos: s.Pos}
		s.Var = v
	}
	c.capture(s.Var)
	return s.Var
}

func (c *Checker) visible() []string {
	var out []string
	for s := c.fc.scope; s != nil; s = s.up {
		for n := range s.names {
			out = append(out, n)
		}
	}
	out = append(out, c.fc.mod.names()...)
	out = append(out, c.core.names()...)
	for n := range c.fc.mod.uses {
		out = append(out, n)
	}
	out = append(out, "int", "float", "text", "bool", "bytes", "any", "say", "true", "false", "none")
	sort.Strings(out)
	return out
}

func (c *Checker) declare(name string, p Pos, t *Type, mut bool) *Var {
	c.varID++
	v := &Var{Name: name, T: t, Owner: c.fc.fn, Mut: mut, id: c.varID, Pos: p}
	if t != nil && c.in.resolve(t).K == KVoid && name != "" {
		c.fail(p, "'%s' would hold nothing: the right side has no value", name)
	}
	if name != "_" && name != "" {
		c.fc.scope.names[name] = v
		c.addInfo(p, len([]rune(name)), "variable", name, "", "", p)
		if n := len(c.Infos); c.info && n > 0 && c.Infos[n-1].Name == name {
			c.Infos[n-1].Type = name + ": " + c.in.str(t)
		}
	}
	c.fc.fn.Locals = append(c.fc.fn.Locals, v)
	return v
}

func (c *Checker) temp(t *Type) *Var {
	c.varID++
	v := &Var{T: t, Owner: c.fc.fn, id: c.varID}
	c.fc.fn.Locals = append(c.fc.fn.Locals, v)
	return v
}

func (c *Checker) push() { c.fc.scope = &scope{up: c.fc.scope, names: map[string]*Var{}, fn: c.fc.fn} }
func (c *Checker) pop()  { c.fc.scope = c.fc.scope.up }

// ------------------------------------------------------------------ type expressions

func (c *Checker) typeX(x TypeX, fc *fctx) *Type {
	switch t := x.(type) {
	case *TList:
		return c.in.list(c.typeX(t.Elem, fc))
	case *TSet:
		e := c.typeX(t.Elem, fc)
		c.keyable(e, t.Pos)
		return c.in.set(e)
	case *TMap:
		k := c.typeX(t.Key, fc)
		c.keyable(k, t.Pos)
		return c.in.mapT(k, c.typeX(t.Val, fc))
	case *TOpt:
		e := c.in.resolve(c.typeX(t.Elem, fc))
		if e.K == KOpt {
			return e
		}
		return c.in.opt(e)
	case *TTuple:
		var e []*Type
		for _, i := range t.Items {
			e = append(e, c.typeX(i, fc))
		}
		return c.in.mk(KTuple, nil, nil, e...)
	case *TFunc:
		var e []*Type
		for _, i := range t.Params {
			e = append(e, c.typeX(i, fc))
		}
		r := tVoid
		if t.Ret != nil {
			r = c.typeX(t.Ret, fc)
		}
		return c.in.fn(e, r)
	case *TName:
		if t.Name == completeMark {
			c.completeTypes(t.Mod, fc)
		}
		if t.Mod == "" {
			if r := fc.env[t.Name]; r != nil {
				return r
			}
			if r := primNames[t.Name]; r != nil {
				return r
			}
			switch t.Name {
			case "int32", "uint32":
				return tInt
			case "string", "str":
				c.fail(t.Pos, "unknown type '%s'\nthe text type is called 'text'", t.Name)
			case "boolean":
				c.fail(t.Pos, "unknown type 'boolean'\ndid you mean 'bool'?")
			case "list":
				if len(t.Args) == 1 {
					return c.in.list(c.typeX(t.Args[0], fc))
				}
				c.fail(t.Pos, "write a list type as [int], [text], ...")
			case "map", "dict":
				c.fail(t.Pos, "write a map type as {text: int}")
			case "set":
				c.fail(t.Pos, "write a set type as {int}")
			}
		}
		var s *Sym
		if t.Mod != "" {
			m := fc.mod.uses[t.Mod]
			if m == nil {
				c.fail(t.Pos, "'%s' is not a library in use here\nadd 'use %s' at the top of the file", t.Mod, t.Mod)
			}
			s = m.syms[t.Name]
			if s == nil || s.Kind != symType {
				c.fail(t.Pos, "'%s' has no type named '%s'%s", t.Mod, t.Name, c.suggest(t.Name, m.typeNames()))
			}
		} else {
			s = fc.mod.syms[t.Name]
			if s == nil || s.Kind != symType {
				if o := c.core.syms[t.Name]; o != nil {
					s = o
				}
			}
			if s == nil || s.Kind != symType {
				// a unique type of a used library
				for as, m := range fc.mod.uses {
					if o := m.syms[t.Name]; o != nil && o.Kind == symType {
						c.fail(t.Pos, "unknown type '%s'\ndid you mean '%s.%s'?", t.Name, as, t.Name)
					}
				}
				names := append(fc.mod.typeNames(), "int", "float", "text", "bool", "bytes", "any", "error", "ptr")
				c.fail(t.Pos, "unknown type '%s'%s", t.Name, c.suggest(t.Name, names))
			}
		}
		td := s.Ty
		c.addInfo(t.Pos, len([]rune(t.Name)), "type", t.Name, td.Kind+" "+t.Name, td.Doc, td.Pos)
		if td.Kind == "alias" {
			c.depth++
			if c.depth > 50 {
				c.depth = 0
				c.fail(t.Pos, "type '%s' refers to itself", t.Name)
			}
			r := c.typeX(td.Alias, &fctx{mod: td.Mod})
			c.depth--
			return r
		}
		if len(t.Args) != len(td.TParams) {
			if len(t.Args) == 0 && fc.td == td {
				var e []*Type
				for _, n := range td.TParams {
					e = append(e, fc.env[n])
				}
				return c.in.mk(kindOf(td), td, nil, e...)
			}
			c.fail(t.Pos, "'%s' needs %d type argument(s), like %s<%s>", t.Name, len(td.TParams), t.Name, strings.Join(td.TParams, ", "))
		}
		var e []*Type
		for _, a := range t.Args {
			e = append(e, c.typeX(a, fc))
		}
		return c.in.mk(kindOf(td), td, nil, e...)
	}
	return tBad
}

func (m *Module) typeNames() []string {
	var out []string
	for n, s := range m.syms {
		if s.Kind == symType {
			out = append(out, n)
		}
	}
	return out
}

func (c *Checker) keyable(t *Type, p Pos) {
	t = c.in.resolve(t)
	switch t.K {
	case KVar, KBad, KInt, KText, KBool, KFloat, KRecord, KChoice:
		return
	case KTuple:
		for _, e := range t.E {
			c.keyable(e, p)
		}
		return
	}
	c.fail(p, "'%s' cannot be used as a key", c.in.str(t))
}

func tenv(td *TypeDecl, t *Type) map[string]*Type {
	env := map[string]*Type{}
	for i, n := range td.TParams {
		if i < len(t.E) {
			env[n] = t.E[i]
		}
	}
	return env
}

// fieldsOf returns the fields of a record type (which may still contain
// type variables).
func (c *Checker) fieldsOf(t *Type) []*Field {
	t = c.in.resolve(t)
	if !t.hasV && t.fields != nil {
		return t.fields
	}
	td := t.D
	fc := &fctx{mod: td.Mod, env: tenv(td, t), td: td, narrow: map[string]*Type{}}
	out := make([]*Field, 0, len(td.Fields))
	for _, f := range td.Fields {
		var ft *Type
		if f.Type != nil {
			ft = c.typeX(f.Type, fc)
		} else {
			ft = c.literalType(f.Def, td.Mod)
		}
		if c.in.resolve(ft).K == KVoid {
			c.fail(f.Pos, "a field cannot have the type 'nothing'")
		}
		out = append(out, &Field{Name: f.Name, T: ft, Decl: f})
	}
	if !t.hasV {
		t.fields = out
	}
	return out
}

// literalType infers the type of an un-annotated field default.
func (c *Checker) literalType(x Expr, m *Module) *Type {
	var t *Type
	mc := c.modCtx(m)
	in := c.newInst("fieldtype", x.P())
	in.Mod = m
	c.withCtx(&fctx{fn: in, mod: m, scope: &scope{up: mc.scope, names: map[string]*Var{}, fn: in}, narrow: map[string]*Type{}}, func() {
		n := c.expr(x, nil)
		t = c.in.resolve(n.T)
	})
	if c.in.isOpen(t) {
		c.fail(x.P(), "this field needs a type, for example 'items: [int] = []'")
	}
	return t
}

func (c *Checker) variantsOf(t *Type) []*Variant {
	t = c.in.resolve(t)
	if !t.hasV && t.variants != nil {
		return t.variants
	}
	td := t.D
	fc := &fctx{mod: td.Mod, env: tenv(td, t), td: td}
	var out []*Variant
	enum := true
	for i, v := range td.Variants {
		vv := &Variant{Name: v.Name, Tag: i}
		for _, f := range v.Fields {
			enum = false
			vv.Fields = append(vv.Fields, &Field{Name: f.Name, T: c.typeX(f.Type, fc), Decl: f})
		}
		out = append(out, vv)
	}
	if !t.hasV {
		t.variants = out
		t.enum = enum
	}
	return out
}

func (c *Checker) methodsOf(t *Type) []*IMethod {
	t = c.in.resolve(t)
	if t.imeths != nil {
		return t.imeths
	}
	td := t.D
	fc := &fctx{mod: td.Mod, env: tenv(td, t), td: td}
	var out []*IMethod
	for _, f := range td.Methods {
		m := &IMethod{Name: f.Name, Ret: tVoid}
		for _, p := range f.Params {
			if p.Type == nil {
				c.fail(p.Pos, "parameters of interface functions need a type")
			}
			m.Params = append(m.Params, c.typeX(p.Type, fc))
			m.PNames = append(m.PNames, p.Name)
		}
		if f.Ret != nil {
			m.Ret = c.typeX(f.Ret, fc)
		}
		out = append(out, m)
	}
	t.imeths = out
	return out
}

// ready resolves the layout of user types so that errors are found early.
func (c *Checker) ready(t *Type) {
	t = c.in.resolve(t)
	if t.ready || t.hasV {
		return
	}
	switch t.K {
	case KRecord:
		c.fieldsOf(t)
	case KChoice:
		c.variantsOf(t)
	case KIface:
		c.methodsOf(t)
	}
	t.ready = true
}

// ------------------------------------------------------------------ instances

func (f *FuncDecl) allParams() []string {
	var out []string
	if f.Owner != nil && !f.Static {
		out = append(out, f.Owner.TParams...)
	}
	if f.Ext != nil {
		out = append(out, f.Ext.TParams...)
	}
	out = append(out, f.TParams...)
	return append(out, f.impl...)
}

func (c *Checker) instKey(f *FuncDecl, env map[string]*Type) string {
	var b strings.Builder
	for _, n := range f.allParams() {
		t := env[n]
		if t == nil {
			t = tBad
		}
		fmt.Fprintf(&b, "%d,", c.in.resolve(t).id)
	}
	return b.String()
}

func (c *Checker) declName(f *FuncDecl) string {
	n := f.Name
	if f.Owner != nil {
		n = f.Owner.Name + "." + n
	}
	return n
}

func (c *Checker) getInst(f *FuncDecl, env map[string]*Type, at Pos) *Inst {
	e := map[string]*Type{}
	for _, n := range f.allParams() {
		t := env[n]
		if t == nil {
			c.fail(at, "cannot work out the type '%s' of '%s'", n, c.declName(f))
		}
		t = c.in.resolve(t)
		if c.in.isOpen(t) {
			c.bindOpen(t)
			t = c.in.resolve(t)
		}
		e[n] = t
	}
	key := c.instKey(f, e)
	if in := f.insts[key]; in != nil {
		return in
	}
	in := c.newInst(c.declName(f), f.Pos)
	in.Decl = f
	in.Env = e
	in.Mod = f.Mod
	if len(f.allParams()) > 0 {
		in.from = at.String()
		if len(c.fromFn) > 0 && strings.HasPrefix(at.File.Path, "std:") {
			in.from = c.fromFn[len(c.fromFn)-1]
		} else {
			c.userPos[in.from] = at
		}
	} else if len(c.fromFn) > 0 {
		in.from = c.fromFn[len(c.fromFn)-1]
	}
	f.insts[key] = in
	fc := c.declCtx(f, e)
	if f.Ret != nil {
		in.Ret = c.typeX(f.Ret, fc)
	} else if f.Extern != "" {
		in.Ret = tVoid
	} else if !returnsValue(f.Body) {
		in.Ret = tVoid
	} else {
		in.retOpen = true
	}
	return in
}

// returnsValue tells whether a block contains 'return value'.
func returnsValue(b []Stmt) bool {
	for _, s := range b {
		switch s := s.(type) {
		case *SReturn:
			if s.X != nil {
				return true
			}
		case *SIf:
			if returnsValue(s.Then) || returnsValue(s.Else) {
				return true
			}
		case *SWhile:
			if returnsValue(s.Body) {
				return true
			}
		case *SRepeat:
			if returnsValue(s.Body) {
				return true
			}
		case *SFor:
			if returnsValue(s.Body) {
				return true
			}
		case *STry:
			if returnsValue(s.Body) || returnsValue(s.Catch) || returnsValue(s.Finally) {
				return true
			}
		case *SExpr:
			if m, ok := s.X.(*EMatch); ok {
				for _, a := range m.Arms {
					if returnsValue(a.Body) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (c *Checker) bindOpen(t *Type) {
	t = c.in.resolve(t)
	if t.K == KVar {
		t.Ref = tAny
		return
	}
	for _, e := range t.E {
		c.bindOpen(e)
	}
	if t.R != nil {
		c.bindOpen(t.R)
	}
}

func (c *Checker) declCtx(f *FuncDecl, env map[string]*Type) *fctx {
	return &fctx{mod: f.Mod, env: env, td: f.Owner, narrow: map[string]*Type{}}
}

func (c *Checker) recvType(f *FuncDecl, env map[string]*Type) *Type {
	if f.Static {
		return nil
	}
	if f.Owner != nil {
		var e []*Type
		for _, n := range f.Owner.TParams {
			e = append(e, env[n])
		}
		return c.in.mk(kindOf(f.Owner), f.Owner, nil, e...)
	}
	if f.Ext != nil {
		return c.typeX(f.Ext.Target, c.declCtx(f, env))
	}
	return nil
}

func (c *Checker) elabInst(in *Inst) {
	if in.state != 0 {
		return
	}
	in.state = 1
	f := in.Decl
	mc := c.modCtx(f.Mod)
	c.insts = append(c.insts, in)
	if len(c.insts) > 60000 || c.depth > 400 {
		c.fail(f.Pos, "'%s' keeps creating new versions of itself (endless generic recursion)", c.declName(f))
	}
	c.depth++
	c.fromFn = append(c.fromFn, in.from)
	old := c.fc
	fc := c.declCtx(f, in.Env)
	fc.fn = in
	fc.scope = &scope{up: mc.scope, names: map[string]*Var{}, fn: in}
	c.fc = fc
	defer func() {
		c.fc = old
		c.fromFn = c.fromFn[:len(c.fromFn)-1]
		c.depth--
		in.state = 2
	}()
	if rt := c.recvType(f, in.Env); rt != nil {
		in.Me = c.temp(rt)
		in.Me.Name = "me"
		in.Me.Param = true
		in.Me.Used = true
		fc.me = in.Me
	}
	for i, p := range f.Params {
		var t *Type
		if p.Type != nil {
			t = c.typeX(p.Type, fc)
		} else {
			t = in.Env[fmt.Sprintf("$%d", i)]
		}
		v := c.declareParam(p.Name, p.Pos, t)
		in.Params = append(in.Params, v)
	}
	body := c.block(f.Body)
	c.finishRets(in, f.Pos, body)
	in.Body = body
}

func (c *Checker) declareParam(name string, p Pos, t *Type) *Var {
	if c.fc.scope.names[name] != nil && name != "_" {
		c.fail(p, "the parameter '%s' appears twice", name)
	}
	c.varID++
	v := &Var{Name: name, T: t, Owner: c.fc.fn, Mut: true, id: c.varID, Pos: p, Param: true}
	c.fc.scope.names[name] = v
	c.fc.fn.Locals = append(c.fc.fn.Locals, v)
	c.addInfo(p, len([]rune(name)), "parameter", name, name+": "+c.in.str(t), "", p)
	return v
}

func (c *Checker) finishRets(in *Inst, p Pos, body []*Node) {
	if in.retOpen {
		var t *Type
		for _, r := range in.rets {
			if len(r.A) == 0 {
				if t == nil {
					t = tVoid
				}
				continue
			}
			rt := c.in.resolve(r.A[0].T)
			if t == nil {
				t = rt
			} else if j := c.join(t, rt); j != nil {
				t = j
			} else {
				c.fail(r.Pos, "this returns %s but an earlier return gives %s", c.in.str(rt), c.in.str(t))
			}
		}
		if t == nil {
			t = tVoid
		}
		in.Ret = t
		in.retOpen = false
		for _, r := range in.rets {
			if len(r.A) == 0 {
				if t.K != KVoid {
					c.fail(r.Pos, "this 'return' needs a value of type %s", c.in.str(t))
				}
				continue
			}
			r.A[0] = c.coerce(r.A[0], t, r.Pos)
		}
	}
	if c.in.resolve(in.Ret).K != KVoid && c.in.resolve(in.Ret).K != KBad && !c.ends(body) && len(c.Diags) == c.fc.diags {
		c.fail(p, "'%s' does not return a value on every path\nadd a 'return' at the end", in.Name)
	}
}

// ends reports whether control never reaches the end of the statements.
func (c *Checker) ends(body []*Node) bool {
	for _, n := range body {
		switch n.Op {
		case SxReturn, SxFail, SxBreak, SxContinue:
			return true
		case SxBlock:
			if c.ends(n.Body) {
				return true
			}
		case SxIf:
			if n.Else != nil && c.ends(n.Body) && c.ends(n.Else) {
				return true
			}
		case SxWhile:
			if n.Flag && !hasBreak(n.Body) {
				return true
			}
		case SxRepeat:
			if len(n.A) == 0 && !hasBreak(n.Body) {
				return true
			}
		case SxTry:
			if n.Fin != nil && c.ends(n.Fin) {
				return true
			}
			if c.ends(n.Body) && (!n.Flag || c.ends(n.Else)) {
				return true
			}
		case SxMatch:
			all := n.Flag // exhaustive
			for _, a := range n.Arms {
				if !c.ends(a.Body) {
					all = false
				}
			}
			if all && len(n.Arms) > 0 {
				return true
			}
		case SxExpr:
			if len(n.A) == 1 && (n.A[0].Op == OCall || n.A[0].Op == OExtern) && n.A[0].D != nil && n.A[0].D.Name == "exit" {
				return true
			}
		}
	}
	return false
}

func hasBreak(body []*Node) bool {
	for _, n := range body {
		switch n.Op {
		case SxBreak:
			return true
		case SxIf, SxBlock, SxTry:
			if hasBreak(n.Body) || hasBreak(n.Else) || hasBreak(n.Fin) {
				return true
			}
		case SxMatch:
			for _, a := range n.Arms {
				if hasBreak(a.Body) {
					return true
				}
			}
		}
	}
	return false
}

// finish processes calls whose instances were postponed, and helper needs.
func (c *Checker) finish() {
	for len(c.pend) > 0 || len(c.need) > 0 {
		for len(c.pend) > 0 {
			p := c.pend[0]
			c.pend = c.pend[1:]
			c.try(func() {
				if p.from != "" {
					c.fromFn = append(c.fromFn, p.from)
				}
				in := c.getInst(p.n.D, p.n.Env, p.n.Pos)
				p.n.Fn = in
				if in.Decl.Extern == "" {
					c.elabInst(in)
				}
				if p.from != "" {
					c.fromFn = c.fromFn[:len(c.fromFn)-1]
				}
			})
		}
		for len(c.need) > 0 && len(c.pend) == 0 {
			n := c.need[0]
			c.need = c.need[1:]
			c.try(func() { c.helper(n) })
		}
	}
}

func (c *Checker) wantHelper(kind string, t, t2 *Type) {
	c.need = append(c.need, needItem{kind, t, t2})
}

// helper visits everything a generated helper function will need.
func (c *Checker) helper(n needItem) {
	t := c.in.resolve(n.t)
	if c.in.isOpen(t) {
		c.bindOpen(t)
		t = c.in.resolve(t)
	}
	key := fmt.Sprintf("%s:%d", n.kind, t.id)
	if n.t2 != nil {
		key += fmt.Sprintf(":%d", c.in.resolve(n.t2).id)
	}
	if c.needed[key] {
		return
	}
	c.needed[key] = true
	if n.kind == "vt" {
		it := c.in.resolve(n.t2)
		for _, m := range c.methodsOf(it) {
			f := c.findMethod(t, m.Name)
			if f == nil {
				continue
			}
			env := c.methodEnv(f, t)
			for i := range f.Params {
				if f.Params[i].Type == nil {
					env[fmt.Sprintf("$%d", i)] = m.Params[i]
				}
			}
			in := c.getInst(f, env, f.Pos)
			c.elabInst(in)
			c.wantInst(t, m.Name, in)
		}
		c.wantHelper("str", t, nil)
		return
	}
	mname := map[string]string{"str": "to_text", "eq": "equals", "hash": "hash", "cmp": "compare"}[n.kind]
	if mname != "" && (t.K == KRecord || t.K == KChoice) {
		if f := t.D.methods[mname]; f != nil {
			env := c.methodEnv(f, t)
			for i := range f.Params {
				if f.Params[i].Type == nil {
					env[fmt.Sprintf("$%d", i)] = t
				}
			}
			in := c.getInst(f, env, f.Pos)
			c.elabInst(in)
			c.wantInst(t, mname, in)
			return
		}
	}
	if n.kind == "cmp" && (t.K == KRecord || t.K == KChoice && !t.enum) {
		c.fail(t.D.Pos, "'%s' values cannot be ordered\nadd a function 'compare(other: %s) -> int' to '%s'", t.D.Name, t.D.Name, t.D.Name)
	}
	switch t.K {
	case KList, KSet, KOpt, KMap, KTuple:
		for _, e := range t.E {
			c.wantHelper(n.kind, e, nil)
		}
		if n.kind == "from" && t.K == KSet {
			c.wantHelper("hash", t.E[0], nil)
			c.wantHelper("eq", t.E[0], nil)
		}
		if n.kind == "any" && t.K == KMap && t.E[0].K != KText {
			c.wantHelper("str", t.E[0], nil)
		}
	case KRecord:
		fs := c.fieldsOf(t)
		for _, f := range fs {
			if ft := c.in.resolve(f.T); (n.kind == "any" || n.kind == "from") && !c.anyable(ft) {
				if n.kind == "from" && f.Decl.Def == nil {
					c.fail(f.Decl.Pos, "the field '%s' (%s) cannot be created from 'any'", f.Name, c.in.str(ft))
				}
				if n.kind == "from" {
					c.defaultInst(t, f)
				}
				continue
			}
			c.wantHelper(n.kind, f.T, nil)
			if n.kind == "from" && f.Decl.Def != nil {
				c.defaultInst(t, f)
			}
		}
		if n.kind == "from" {
			c.initMethod(t)
		}
	case KChoice:
		for _, v := range c.variantsOf(t) {
			for _, f := range v.Fields {
				c.wantHelper(n.kind, f.T, nil)
			}
		}
	}
}

func (c *Checker) wantInst(t *Type, name string, in *Inst) {
	methInst[fmt.Sprintf("%p.%s", t, name)] = in
}

// methInst maps type+method to the instance used by helpers and vtables.
var methInst = map[string]*Inst{}

func (c *Checker) methodInst(t *Type, name string) *Inst {
	return methInst[fmt.Sprintf("%p.%s", t, name)]
}

func (c *Checker) anyable(t *Type) bool {
	switch c.in.resolve(t).K {
	case KFunc, KPtr, KIface:
		return false
	}
	return true
}

// defaultInst compiles a field's default value into a small function.
func (c *Checker) defaultInst(t *Type, f *Field) *Inst {
	if f.Def != nil {
		return f.Def
	}
	td := t.D
	in := c.newInst("default_"+td.Name+"_"+f.Name, f.Decl.Pos)
	in.Mod = td.Mod
	in.Ret = f.T
	f.Def = in
	mc := c.modCtx(td.Mod)
	fc := &fctx{fn: in, mod: td.Mod, env: tenv(td, t), td: td, scope: &scope{up: mc.scope, names: map[string]*Var{}, fn: in}, narrow: map[string]*Type{}}
	c.insts = append(c.insts, in)
	c.withCtx(fc, func() {
		x := c.exprTo(f.Decl.Def, f.T)
		in.Body = []*Node{{Op: SxReturn, A: []*Node{x}, T: tVoid, Pos: f.Decl.Pos}}
	})
	in.state = 2
	return in
}

// initMethod returns the instance of a type's optional 'init' function.
func (c *Checker) initMethod(t *Type) *Inst {
	f := t.D.methods["init"]
	if f == nil || len(f.Params) > 0 || f.Static {
		return nil
	}
	in := c.getInst(f, c.methodEnv(f, t), f.Pos)
	c.wantInst(t, "init", in)
	if in.state == 0 {
		c.elabInst(in)
	}
	return in
}

func (c *Checker) methodEnv(f *FuncDecl, t *Type) map[string]*Type {
	t = c.in.resolve(t)
	if f.Owner != nil {
		return tenv(f.Owner, t)
	}
	env := map[string]*Type{}
	for _, n := range f.Ext.TParams {
		env[n] = c.in.fresh()
	}
	c.in.same(c.typeX(f.Ext.Target, c.declCtx(f, env)), t)
	return env
}

// matchExt checks whether an extension target pattern accepts a type.
func (c *Checker) matchExt(x TypeX, t *Type, tp []string, fc *fctx) int {
	t = c.in.resolve(t)
	switch p := x.(type) {
	case *TName:
		if p.Mod == "" {
			for _, n := range tp {
				if n == p.Name {
					return 1
				}
			}
		}
		if len(p.Args) > 0 { // a generic type such as Tree<T>
			if t.D == nil || t.D.Name != p.Name || len(t.E) != len(p.Args) {
				return 0
			}
			m := fc.mod
			if p.Mod != "" {
				m = fc.mod.uses[p.Mod]
			}
			if m == nil || m.syms[p.Name] == nil || m.syms[p.Name].Ty != t.D {
				return 0
			}
			sum := 10
			for i := range p.Args {
				s := c.matchExt(p.Args[i], t.E[i], tp, fc)
				if s == 0 {
					return 0
				}
				sum += s
			}
			return sum
		}
	case *TList:
		if t.K == KList {
			if s := c.matchExt(p.Elem, t.E[0], tp, fc); s > 0 {
				return s + 10
			}
		}
		return 0
	case *TSet:
		if t.K == KSet {
			if s := c.matchExt(p.Elem, t.E[0], tp, fc); s > 0 {
				return s + 10
			}
		}
		return 0
	case *TOpt:
		if t.K == KOpt {
			if s := c.matchExt(p.Elem, t.E[0], tp, fc); s > 0 {
				return s + 10
			}
		}
		return 0
	case *TMap:
		if t.K == KMap {
			a, b := c.matchExt(p.Key, t.E[0], tp, fc), c.matchExt(p.Val, t.E[1], tp, fc)
			if a > 0 && b > 0 {
				return a + b + 10
			}
		}
		return 0
	case *TTuple:
		if t.K == KTuple && len(t.E) == len(p.Items) {
			s := 10
			for i := range p.Items {
				k := c.matchExt(p.Items[i], t.E[i], tp, fc)
				if k == 0 {
					return 0
				}
				s += k
			}
			return s
		}
		return 0
	}
	if t.K == KVar {
		return 5
	}
	r := c.in.resolve(c.typeX(x, fc))
	if r == t {
		return 20
	}
	return 0
}

// findMethod finds a method or extension function for a type.
func (c *Checker) findMethod(t *Type, name string) *FuncDecl {
	t = c.in.resolve(t)
	if t.D != nil && t.K != KIface {
		if f := t.D.methods[name]; f != nil && !f.Static {
			return f
		}
	}
	var best *FuncDecl
	bs := 0
	for _, f := range c.exts[name] {
		if f.Static {
			continue
		}
		if s := c.matchExt(f.Ext.Target, t, f.Ext.TParams, &fctx{mod: f.Ext.Mod}); s > bs {
			best, bs = f, s
		}
	}
	return best
}

func (c *Checker) checkIface(t, it *Type, p Pos) {
	for _, m := range c.methodsOf(it) {
		f := c.findMethod(t, m.Name)
		if f == nil {
			c.fail(p, "'%s' is missing the function '%s' needed by '%s'", c.in.str(t), m.Name, c.in.str(it))
		}
		if len(f.Params) != len(m.Params) {
			c.fail(p, "'%s.%s' takes %d parameter(s) but '%s' needs %d", c.in.str(t), m.Name, len(f.Params), c.in.str(it), len(m.Params))
		}
		env := c.methodEnv(f, t)
		fc := c.declCtx(f, env)
		for i, pr := range f.Params {
			if pr.Type != nil && !c.in.same(c.typeX(pr.Type, fc), m.Params[i]) {
				c.fail(p, "parameter '%s' of '%s.%s' should have the type %s", pr.Name, c.in.str(t), m.Name, c.in.str(m.Params[i]))
			}
		}
		if f.Ret != nil && !c.in.same(c.typeX(f.Ret, fc), m.Ret) {
			c.fail(p, "'%s.%s' should return %s", c.in.str(t), m.Name, c.in.str(m.Ret))
		}
	}
}

func cIdent(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "u%x", r)
		}
	}
	return b.String()
}
