package lang

import (
	"sort"
	"strings"
)

func (c *Checker) stop() { panic(&Diag{}) }

func (c *Checker) addComp(name, kind, typ, doc string) {
	for _, x := range c.Comps {
		if x.Name == name {
			return
		}
	}
	if i := strings.IndexByte(doc, '\n'); i > 0 && kind != "function" {
		doc = doc[:i]
	}
	c.Comps = append(c.Comps, Completion{name, kind, typ, doc})
}

func (c *Checker) completeModule(m *Module) {
	for _, n := range m.names() {
		s := m.syms[n]
		if s.Mod != m {
			continue
		}
		switch s.Kind {
		case symFunc:
			c.addComp(n, "function", c.sigStr(s.Fn), s.Fn.Doc)
		case symType:
			c.addComp(n, "type", s.Ty.Kind+" "+n, s.Ty.Doc)
		case symGlobal:
			c.addComp(n, "variable", n, "")
		case symVariant:
			c.addComp(n, "variant", s.Ty.Name+"."+n, "")
		}
	}
	c.stop()
}

func (c *Checker) completeStatic(t *Type) {
	if t.D != nil {
		for _, v := range t.D.Variants {
			c.addComp(v.Name, "variant", t.D.Name+"."+v.Name, v.Doc)
		}
		for _, f := range t.D.Methods {
			if f.Static {
				c.addComp(f.Name, "function", c.sigStr(f), f.Doc)
			}
		}
		if t.K == KRecord {
			c.addComp("from", "function", "func from(data: any) -> "+t.D.Name, "Creates the value from 'any' data such as parsed JSON")
		}
	}
	c.stop()
}

func (c *Checker) completeMembers(t *Type) {
	opt := false
	if t.K == KOpt {
		opt = true
	}
	switch t.K {
	case KRecord:
		for _, f := range c.fieldsOf(t) {
			if !strings.HasPrefix(f.Name, "_") || t.D.Mod == c.fc.mod {
				c.addComp(f.Name, "field", f.Name+": "+c.in.str(f.T), f.Decl.Doc)
			}
		}
	case KError:
		for _, n := range []string{"message", "kind", "place"} {
			c.addComp(n, "field", n+": text", "")
		}
	case KIface:
		for _, f := range t.D.Methods {
			c.addComp(f.Name, "function", c.sigStr(f), f.Doc)
		}
	}
	if t.D != nil && t.K != KIface && !opt {
		for _, f := range t.D.Methods {
			if !f.Static && (!strings.HasPrefix(f.Name, "_") || t.D.Mod == c.fc.mod) {
				c.addComp(f.Name, "function", c.sigStr(f), f.Doc)
			}
		}
	}
	var names []string
	for n := range c.exts {
		if !strings.HasPrefix(n, "_") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		if f := c.findMethod(t, n); f != nil && f.Ext != nil {
			c.addComp(n, "function", c.sigStr(f), f.Doc)
		}
	}
	c.stop()
}

// CompleteAt lists completions at a 1-based line and column.
func CompleteAt(path, text string, line, col int, opt Options) []Completion {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if line < 1 || line > len(lines) {
		return nil
	}
	r := []rune(lines[line-1])
	if col < 1 {
		col = 1
	}
	if col > len(r)+1 {
		col = len(r) + 1
	}
	i := col - 1
	for i > 0 && isIdentPart(r[i-1]) {
		i--
	}
	j := col - 1
	for j < len(r) && isIdentPart(r[j]) {
		j++
	}
	member := i > 0 && r[i-1] == '.'
	try := func(l string) *Checker {
		ls := append([]string{}, lines...)
		ls[line-1] = l
		// a line such as "for x in list." needs a block to be understood
		if w := indentOf(l); startsBlock(l) {
			n := line
			for n < len(ls) && strings.TrimSpace(ls[n]) == "" {
				n++
			}
			if n >= len(ls) || indentOf(ls[n]) <= w {
				ls = append(ls[:line], append([]string{strings.Repeat(" ", w+4) + "pass"}, ls[line:]...)...)
			}
		}
		o := opt
		o.Overlay = map[string]string{}
		for k, v := range opt.Overlay {
			o.Overlay[k] = v
		}
		o.Overlay[path] = strings.Join(ls, "\n")
		return Check(path, o)
	}
	head := string(r[:i]) + completeMark
	c := try(head + string(r[j:]))
	if len(c.Comps) == 0 { // the rest of the line may be broken
		c = try(head + closers(head))
	}
	if t := strings.TrimSpace(head); len(c.Comps) == 0 && !strings.Contains(head, "=") && (strings.HasPrefix(t, "let ") || strings.HasPrefix(t, "var ")) {
		c = try(head + " = 0")
	}
	if len(c.Comps) == 0 { // an open bracket or a missing part before it
		if member {
			k := i - 1
			for k > 0 && (isIdentPart(r[k-1]) || r[k-1] == '.' || r[k-1] == '?') {
				k--
			}
			c = try(strings.Repeat(" ", indentOf(string(r))) + string(r[k:i]) + completeMark)
		} else {
			c = try(strings.Repeat(" ", indentOf(string(r))) + completeMark)
		}
	}
	if len(c.Comps) == 0 && !member {
		c.TopNames()
		c.addKeywords()
	}
	return c.Comps
}

// closers returns the brackets that are still open at the end of a line.
func closers(l string) string {
	var open []byte
	var q byte
	for i := 0; i < len(l); i++ {
		switch b := l[i]; {
		case q != 0:
			if b == '\\' {
				i++
			} else if b == q {
				q = 0
			}
		case b == '"' || b == '\'':
			q = b
		case b == '(':
			open = append(open, ')')
		case b == '[':
			open = append(open, ']')
		case b == '{':
			open = append(open, '}')
		case (b == ')' || b == ']' || b == '}') && len(open) > 0:
			open = open[:len(open)-1]
		}
	}
	out := ""
	for i := len(open) - 1; i >= 0; i-- {
		out += string(open[i])
	}
	return out
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " \t")) }

func startsBlock(l string) bool {
	w, _, _ := strings.Cut(strings.TrimSpace(l), " ")
	switch w {
	case "if", "for", "while", "repeat", "else", "try", "catch", "test":
		return true
	case "func":
		return !strings.Contains(l, "=")
	}
	return strings.HasSuffix(l, " do")
}

// completeNames lists everything that can stand at the marker.
func (c *Checker) completeNames() {
	for s := c.fc.scope; s != nil; s = s.up {
		var ns []string
		for n := range s.names {
			ns = append(ns, n)
		}
		sort.Strings(ns)
		for _, n := range ns {
			if v := s.names[n]; v != nil && !strings.HasPrefix(n, "$") && n != completeMark {
				c.addComp(n, "variable", n+": "+c.in.str(v.T), "")
			}
		}
	}
	c.TopNames()
	c.addKeywords()
	c.stop()
}

func (c *Checker) addKeywords() {
	for _, k := range []string{"let", "var", "say", "if", "else", "for", "while", "repeat", "in", "func", "return", "type", "choice", "match", "use", "true", "false", "none", "and", "or", "not", "my", "me", "do", "try", "catch", "fail", "break", "continue", "test", "assert", "interface", "extend", "then", "is"} {
		c.addComp(k, "keyword", "", "")
	}
}

func (c *Checker) completeTypes(mod string, fc *fctx) {
	add := func(m *Module) {
		for _, n := range m.typeNames() {
			if s := m.syms[n]; !strings.HasPrefix(n, "_") {
				c.addComp(n, "type", s.Ty.Kind+" "+n, s.Ty.Doc)
			}
		}
	}
	if mod != "" {
		if m := fc.mod.uses[mod]; m != nil {
			add(m)
		}
		c.stop()
	}
	for _, n := range []string{"text", "int", "float", "bool", "any", "bytes", "error"} {
		c.addComp(n, "type", n, "")
	}
	add(fc.mod)
	for n := range fc.mod.uses {
		c.addComp(n, "module", "library "+n, "")
	}
	c.stop()
}

// TopNames lists names visible at the top level of a file, for completion.
func (c *Checker) TopNames() []Completion {
	add := func(m *Module) {
		for _, n := range m.names() {
			s := m.syms[n]
			switch s.Kind {
			case symFunc:
				c.addComp(n, "function", c.sigStr(s.Fn), s.Fn.Doc)
			case symType:
				c.addComp(n, "type", s.Ty.Kind+" "+n, s.Ty.Doc)
			case symGlobal:
				t := ""
				if s.Var != nil {
					t = n + ": " + c.in.str(s.Var.T)
				}
				c.addComp(n, "variable", t, "")
			case symVariant:
				c.addComp(n, "variant", s.Ty.Name+"."+n, "")
			}
		}
	}
	if c.main != nil {
		add(c.main)
		for n := range c.main.uses {
			c.addComp(n, "module", "library "+n, "")
		}
	}
	if c.core != nil {
		add(c.core)
	}
	return c.Comps
}
