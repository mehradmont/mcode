package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func (c *Checker) nd(op Op, t *Type, p Pos, a ...*Node) *Node {
	return &Node{Op: op, T: t, Pos: p, A: a}
}

func (c *Checker) exprTo(x Expr, want *Type) *Node {
	return c.coerce(c.expr(x, want), want, x.P())
}

// fits reports whether coerce would succeed (without binding type variables
// in the failing case).
func (c *Checker) fits(n *Node, want *Type) bool {
	w, t := c.in.resolve(want), c.in.resolve(n.T)
	if w == t || w.K == KBad || t.K == KBad || w.K == KVar || t.K == KVar || w.K == KVoid {
		return true
	}
	if w.K == KOpt {
		if t.K == KOpt {
			return n.Op == OOptNone || c.in.same(t, w)
		}
		return c.fits(&Node{Op: n.Op, T: t, A: n.A}, w.E[0])
	}
	if t.K == KInt && w.K == KFloat || t.K == KAny {
		return true
	}
	if w.K == KAny {
		return c.anyable(t)
	}
	if w.K == KIface && t.K == KRecord {
		return true
	}
	if n.Op == OTuple && w.K == KTuple && len(w.E) == len(t.E) {
		for i := range w.E {
			if !c.fits(n.A[i], w.E[i]) {
				return false
			}
		}
		return true
	}
	return c.in.same(t, w)
}

func (c *Checker) convHint(from, to *Type) string {
	f, t := c.in.resolve(from), c.in.resolve(to)
	switch {
	case f.K == KOpt && t == c.in.resolve(f.E[0]):
		return "\nthe value may be none: use 'value or default', 'value!' or check it with 'if'"
	case t.K == KInt && f.K == KFloat:
		return "\nuse round(x), floor(x) or int(x) - or // for whole-number division"
	case t.K == KInt && f.K == KText:
		return "\nuse int(x) to read a number from a text"
	case t.K == KFloat && f.K == KText:
		return "\nuse float(x) to read a number from a text"
	case t.K == KText && (isNum(f) || f.K == KBool):
		return "\nuse text(x) or \"{x}\""
	case t.K == KBool:
		return "\nwrite a comparison such as x > 0 or x != \"\""
	case t.K == KList && f.K == KList:
		return "\nconvert each item with .map(...)"
	}
	return ""
}

func (c *Checker) coerce(n *Node, want *Type, p Pos) *Node {
	if want == nil {
		return n
	}
	w, t := c.in.resolve(want), c.in.resolve(n.T)
	if w == t || w.K == KBad || t.K == KBad {
		return n
	}
	if n.Op == OOptNone && w.K == KOpt {
		c.in.same(n.T, w)
		return c.nd(OOptNone, w, p)
	}
	if w.K == KVoid {
		return &Node{Op: OSeq, T: tVoid, Pos: p, Body: []*Node{{Op: SxExpr, T: tVoid, A: []*Node{n}, Pos: p}}, A: []*Node{c.nd(OUnit, tVoid, p)}}
	}
	if w.K == KVar || t.K == KVar {
		if t.K == KVoid {
			c.in.same(w, t)
			return n
		}
		if c.in.same(t, w) {
			return n
		}
	}
	if w.K == KOpt && t.K != KOpt {
		in := c.coerce(n, w.E[0], p)
		return c.nd(OOptSome, w, p, in)
	}
	if w.K == KFloat && t.K == KInt {
		if n.Op == OInt {
			return &Node{Op: OFloat, F: float64(n.I), T: tFloat, Pos: p}
		}
		return c.nd(OI2F, tFloat, p, n)
	}
	if w.K == KAny {
		if t.K == KVoid {
			c.fail(p, "this has no value")
		}
		if !c.anyable(t) {
			c.fail(p, "%s cannot be stored in 'any'", c.in.str(t))
		}
		c.wantHelper("any", t, nil)
		return c.nd(OToAny, tAny, p, n)
	}
	if t.K == KAny {
		if !c.anyable(w) {
			c.fail(p, "expected %s but found any", c.in.str(w))
		}
		if w.K == KOpt && c.in.isOpen(w) || w.K == KVar {
			c.bindOpen(w)
		}
		c.wantHelper("from", w, nil)
		if w.K == KMap {
			c.wantHelper("hash", w.E[0], nil)
			c.wantHelper("eq", w.E[0], nil)
		}
		return c.nd(OFromAny, w, p, n)
	}
	if w.K == KIface && t.K == KRecord {
		c.checkIface(t, w, p)
		c.wantHelper("vt", t, w)
		return c.nd(OIface, w, p, n)
	}
	if n.Op == OTuple && w.K == KTuple && len(w.E) == len(t.E) {
		m := &Node{Op: OTuple, T: w, Pos: p}
		for i := range w.E {
			m.A = append(m.A, c.coerce(n.A[i], w.E[i], n.A[i].Pos))
		}
		return m
	}
	if c.in.same(t, w) {
		return n
	}
	if t.K == KVoid {
		c.fail(p, "expected %s but this has no value", c.in.str(w))
	}
	c.fail(p, "expected %s but found %s%s", c.in.str(w), c.in.str(t), c.convHint(t, w))
	return nil
}

// join finds the common type of two values.
func (c *Checker) join(a, b *Type) *Type {
	a, b = c.in.resolve(a), c.in.resolve(b)
	if a == b || b.K == KBad {
		return a
	}
	if a.K == KBad {
		return b
	}
	if a.K == KVar || b.K == KVar {
		if c.in.same(a, b) {
			return c.in.resolve(a)
		}
		return nil
	}
	if isNum(a) && isNum(b) {
		return tFloat
	}
	if a.K == KAny && c.anyable(b) || b.K == KAny && c.anyable(a) {
		return tAny
	}
	if a.K == KOpt || b.K == KOpt {
		x, y := a, b
		if a.K == KOpt {
			x = a.E[0]
		}
		if b.K == KOpt {
			y = b.E[0]
		}
		if j := c.join(x, y); j != nil {
			return c.in.opt(j)
		}
		return nil
	}
	if a.K == KTuple && b.K == KTuple && len(a.E) == len(b.E) {
		var e []*Type
		for i := range a.E {
			j := c.join(a.E[i], b.E[i])
			if j == nil {
				return nil
			}
			e = append(e, j)
		}
		return c.in.mk(KTuple, nil, nil, e...)
	}
	if (a.hasV || b.hasV) && c.in.same(a, b) {
		return c.in.resolve(a)
	}
	return nil
}

func (c *Checker) toText(n *Node, p Pos) *Node {
	t := c.in.resolve(n.T)
	if t.K == KText || t.K == KBad {
		return n
	}
	if t.K == KVoid {
		c.fail(p, "this has no value to show")
	}
	if t.K == KFunc {
		c.fail(p, "a function cannot be shown as text (did you forget the parentheses?)")
	}
	c.wantHelper("str", t, nil)
	return c.nd(OToText, tText, p, n)
}

func (c *Checker) cond(x Expr) *Node {
	n := c.expr(x, tBool)
	t := c.in.resolve(n.T)
	switch t.K {
	case KBool, KBad:
		return n
	case KOpt:
		return c.nd(OOptHas, tBool, x.P(), n)
	case KAny:
		r := c.nd(OAnyIs, tBool, x.P(), n)
		r.S = "truthy"
		return r
	}
	h := ""
	switch t.K {
	case KInt, KFloat:
		h = "\nwrite a comparison such as x != 0"
	case KText, KList, KMap, KSet:
		h = "\nwrite 'not x.is_empty' or 'x.length > 0'"
	}
	c.fail(x.P(), "a condition must be true or false, but this is %s%s", c.in.str(t), h)
	return nil
}

// ------------------------------------------------------------------ narrowing

func (c *Checker) peekVar(name string) *Var {
	for s := c.fc.scope; s != nil; s = s.up {
		if v := s.names[name]; v != nil {
			return v
		}
	}
	if s := c.lookupSym(name); s != nil && s.Kind == symGlobal {
		return s.Var
	}
	return nil
}

func (c *Checker) pathKey(x Expr) string {
	switch e := x.(type) {
	case *EName:
		if v := c.peekVar(e.Name); v != nil {
			return fmt.Sprintf("v%d", v.id)
		}
	case *EMe:
		if c.fc.me != nil {
			return "me"
		}
	case *EDot:
		if e.Safe {
			return ""
		}
		if b := c.pathKey(e.X); b != "" {
			return b + "." + e.Name
		}
	}
	return ""
}

// pathType returns the declared type of a simple path or nil.
func (c *Checker) pathType(x Expr) *Type {
	switch e := x.(type) {
	case *EName:
		if v := c.peekVar(e.Name); v != nil {
			return c.in.resolve(v.T)
		}
	case *EMe:
		if c.fc.me != nil {
			return c.fc.me.T
		}
	case *EDot:
		t := c.pathType(e.X)
		if n := c.fc.narrow[c.pathKey(e.X)]; n != nil {
			t = c.in.resolve(n)
		}
		if t != nil && t.K == KRecord {
			for _, f := range c.fieldsOf(t) {
				if f.Name == e.Name {
					return c.in.resolve(f.T)
				}
			}
		}
		if t != nil && t.K == KAny {
			return tAny
		}
	}
	return nil
}

func (c *Checker) facts(x Expr) (yes, no map[string]*Type) {
	yes, no = map[string]*Type{}, map[string]*Type{}
	merge := func(a, b map[string]*Type) map[string]*Type {
		o := copyNarrow(a)
		for k, v := range b {
			o[k] = v
		}
		return o
	}
	some := func(p Expr, m map[string]*Type) {
		if k := c.pathKey(p); k != "" {
			if t := c.pathType(p); t != nil && t.K == KOpt {
				m[k] = t.E[0]
			}
		}
	}
	switch e := x.(type) {
	case *EBin:
		switch e.Op {
		case "and":
			y1, _ := c.facts(e.L)
			y2, _ := c.facts(e.R)
			return merge(y1, y2), no
		case "or":
			_, n1 := c.facts(e.L)
			_, n2 := c.facts(e.R)
			return yes, merge(n1, n2)
		case "==", "!=":
			p := e.L
			_, isN := e.R.(*ENone)
			if _, l := e.L.(*ENone); l {
				p, isN = e.R, true
			}
			if isN {
				if e.Op == "!=" {
					some(p, yes)
				} else {
					some(p, no)
				}
			} else if e.Op == "==" {
				// x == value  proves x is not none
				if rt := c.pathType(e.R); rt == nil || rt.K != KOpt {
					some(e.L, yes)
				}
			}
		}
	case *EUn:
		if e.Op == "not" {
			y, n := c.facts(e.X)
			return n, y
		}
	case *EIs:
		m, o := yes, no
		if e.Not {
			m, o = no, yes
		}
		switch pt := e.Pat.(type) {
		case *PNone:
			some(e.X, o)
		case *PVariant:
			k := c.pathKey(e.X)
			if k == "" {
				break
			}
			if t := c.pathType(e.X); t != nil && (t.K == KIface || t.K == KAny) {
				if nt := c.typeTest(pt, t); nt != nil {
					m[k] = nt
				}
			}
		}
	case *EName, *EDot:
		some(x, yes)
	}
	return
}

func (c *Checker) typeTest(p *PVariant, t *Type) *Type {
	if t.K == KAny {
		switch p.Name {
		case "list":
			return c.in.list(tAny)
		case "map":
			return c.in.mapT(tText, tAny)
		case "int", "float", "text", "bool", "bytes":
			return primNames[p.Name]
		}
		return nil
	}
	m := c.fc.mod
	if p.Mod != "" {
		m = m.uses[p.Mod]
	}
	if m == nil {
		return nil
	}
	s := m.syms[p.Name]
	if s != nil && s.Kind == symType && s.Ty.Kind == "type" && len(s.Ty.TParams) == 0 {
		return c.in.mk(KRecord, s.Ty, nil)
	}
	return nil
}

func (c *Checker) narrowRead(n *Node, key string) *Node {
	nt := c.fc.narrow[key]
	if nt == nil {
		return n
	}
	t := c.in.resolve(n.T)
	switch t.K {
	case KOpt:
		r := c.nd(OOptGet, t.E[0], n.Pos, n)
		r.Flag = n.Op == OVar && !n.V.Global
		return r
	case KIface:
		return c.nd(OIfaceGet, nt, n.Pos, n)
	case KAny:
		if c.in.resolve(nt).K == KAny {
			return n
		}
		return c.coerce(n, nt, n.Pos)
	}
	return n
}

// ------------------------------------------------------------------ expressions

func (c *Checker) expr(x Expr, want *Type) *Node {
	p := x.P()
	var w *Type
	if want != nil {
		w = c.in.resolve(want)
	}
	switch e := x.(type) {
	case *eNode:
		if e.N.Op == OVar {
			c.capture(e.N.V)
		}
		return e.N
	case *EInt:
		if w != nil && w.K == KFloat {
			return &Node{Op: OFloat, F: float64(e.V), T: tFloat, Pos: p}
		}
		return &Node{Op: OInt, I: e.V, T: tInt, Pos: p}
	case *EFloat:
		return &Node{Op: OFloat, F: e.V, T: tFloat, Pos: p}
	case *EBool:
		n := &Node{Op: OBool, T: tBool, Pos: p}
		if e.V {
			n.I = 1
		}
		return n
	case *EStr:
		return c.strLit(e)
	case *ENone:
		if w != nil && w.K == KOpt {
			return c.nd(OOptNone, w, p)
		}
		if w != nil && w.K == KAny {
			return c.nd(OToAny, tAny, p, c.nd(OUnit, tVoid, p))
		}
		if w != nil && w.K != KVar && w.K != KBad && w.K != KVoid {
			c.fail(p, "%s can never be none\nuse the optional type %s?", c.in.str(w), c.in.str(w))
		}
		return c.nd(OOptNone, c.in.opt(c.in.fresh()), p)
	case *EName:
		return c.name(e, w)
	case *EMe:
		if c.fc.me == nil {
			c.fail(p, "'me' and 'my' only work inside functions of a type")
		}
		c.capture(c.fc.me)
		return c.narrowRead(c.ref2(c.fc.me, p), "me")
	case *EList:
		return c.listLit(e, w)
	case *EMap:
		return c.mapLit(e, w)
	case *ESet:
		n := &Node{Op: OSet, Pos: p}
		var et *Type
		if w != nil && w.K == KSet {
			et = w.E[0]
		}
		n.A, et = c.items(e.Items, et, "a set")
		c.keyable(et, p)
		n.T = c.in.set(et)
		c.wantHelper("hash", et, nil)
		c.wantHelper("eq", et, nil)
		return n
	case *ETuple:
		n := &Node{Op: OTuple, Pos: p}
		var ts []*Type
		for i, it := range e.Items {
			var h *Type
			if w != nil && w.K == KTuple && len(w.E) == len(e.Items) {
				h = w.E[i]
			}
			a := c.expr(it, h)
			if h != nil && c.in.resolve(h).K != KVar {
				a = c.coerce(a, h, it.P())
			}
			if c.in.resolve(a.T).K == KVoid {
				c.fail(it.P(), "this has no value")
			}
			c.settle(a, it.P())
			n.A = append(n.A, a)
			ts = append(ts, a.T)
		}
		n.T = c.in.mk(KTuple, nil, nil, ts...)
		return n
	case *ERange:
		f := c.core.syms["_range_list"].Fn
		b := e.B
		if !e.Excl {
			b = &EBin{base{p}, "+", e.B, &EInt{base{p}, 1}}
		}
		return c.callFunc(f, map[string]*Type{}, nil, []Arg{{X: e.A, Pos: p}, {X: b, Pos: p}}, p, w)
	case *ECall:
		return c.call(e, w)
	case *EDot:
		return c.dot(e, w)
	case *EIndex:
		return c.index(e)
	case *ESlice:
		return c.slice(e)
	case *EUn:
		return c.unary(e, w)
	case *EBin:
		return c.binary(e, w)
	case *EChain:
		return c.chain(e)
	case *ELambda:
		return c.lambda(e, w, nil)
	case *EIf:
		cond := c.cond(e.C)
		y, no := c.facts(e.C)
		var a, b *Node
		c.withFacts(y, func() { a = c.expr(e.A, w) })
		c.withFacts(no, func() { b = c.expr(e.B, w) })
		var t *Type
		if w != nil && w.K != KVar && w.K != KVoid {
			t = w
		} else {
			t = c.join(a.T, b.T)
			if t == nil {
				c.fail(p, "the two sides of 'if' have different types: %s and %s", c.in.str(a.T), c.in.str(b.T))
			}
		}
		return c.nd(OCond, t, p, cond, c.coerce(a, t, e.A.P()), c.coerce(b, t, e.B.P()))
	case *EMatch:
		return c.match(e, w, false)
	case *EComp:
		return c.comp(e, w)
	case *EUnwrap:
		n := c.rawPath(e.X)
		t := c.in.resolve(n.T)
		if t.K == KBad {
			return n
		}
		if t.K != KOpt {
			c.fail(p, "'!' is only for values that may be none; this is %s", c.in.str(t))
		}
		return c.nd(OOptGet, t.E[0], p, n)
	case *EIs:
		return c.is(e)
	case *EAs:
		t := c.typeX(e.T, c.fc)
		return c.convert(c.expr(e.X, t), t, p)
	}
	c.fail(p, "unsupported expression")
	return nil
}

func (c *Checker) ref2(v *Var, p Pos) *Node { return &Node{Op: OVar, V: v, T: v.T, Pos: p} }

func (c *Checker) name(e *EName, w *Type) *Node {
	p := e.Pos
	if e.Name == completeMark {
		c.completeNames()
	}
	if v := c.lookupVar(e.Name); v != nil {
		c.addInfo(p, len([]rune(e.Name)), "variable", e.Name, e.Name+": "+c.in.str(v.T), "", v.Pos)
		return c.narrowRead(c.ref2(v, p), c.pathKey(e))
	}
	if w != nil {
		ct := w
		if ct.K == KOpt {
			ct = c.in.resolve(ct.E[0])
		}
		if ct.K == KChoice {
			for i, v := range c.variantsOf(ct) {
				if v.Name == e.Name {
					return c.variant(ct, i, nil, p, w)
				}
			}
		}
	}
	s := c.lookupSym(e.Name)
	if s == nil {
		if primNames[e.Name] != nil {
			c.fail(p, "'%s' is a type; call it like %s(x) to convert a value", e.Name, e.Name)
		}
		if m := c.fc.mod.uses[e.Name]; m != nil {
			c.fail(p, "'%s' is a library; use one of its functions, like %s.something()", e.Name, e.Name)
		}
		for _, l := range LibNames {
			if l == e.Name {
				c.fail(p, "'%s' is not known here\nadd 'use %s' at the top of the file", e.Name, e.Name)
			}
		}
		h := c.suggest(e.Name, c.visible())
		switch e.Name {
		case "True", "False":
			h = "\nwrite '" + strings.ToLower(e.Name) + "'"
		case "None", "null", "nil", "NULL", "undefined":
			h = "\nwrite 'none'"
		case "self", "this":
			h = "\nwrite 'me' (or 'my.field' for a field)"
		case "print", "printf", "echo", "puts":
			h = "\nwrite: say \"hello\""
		}
		c.fail(p, "'%s' is not known here%s", e.Name, h)
	}
	switch s.Kind {
	case symGlobal:
		v := c.globalVar(s, p)
		c.addInfo(p, len([]rune(e.Name)), "variable", e.Name, e.Name+": "+c.in.str(v.T), "", v.Pos)
		return c.narrowRead(c.ref2(v, p), c.pathKey(e))
	case symVariant:
		t := c.openType(s.Ty)
		return c.variant(t, s.Vi, nil, p, w)
	case symFunc:
		c.addInfo(p, len([]rune(e.Name)), "function", e.Name, c.sigStr(s.Fn), s.Fn.Doc, s.Fn.Pos)
		return c.funcValue(e, s.Fn, w, p)
	case symType:
		if w != nil && w.K == KFunc {
			return c.wrapCall(e, len(w.E), w, p)
		}
		c.fail(p, "'%s' is a type; create a value with %s(...)", e.Name, e.Name)
	}
	return nil
}

// openType makes a type with fresh type arguments.
func (c *Checker) openType(td *TypeDecl) *Type {
	var e []*Type
	for range td.TParams {
		e = append(e, c.in.fresh())
	}
	return c.in.mk(kindOf(td), td, nil, e...)
}

func (c *Checker) sigStr(f *FuncDecl) string {
	var ps []string
	ts := func(x TypeX) string { return typeXStr(x) }
	for _, p := range f.Params {
		s := p.Name
		if p.Type != nil {
			s += ": " + ts(p.Type)
		}
		if p.Def != nil {
			s += " = " + exprStr(p.Def)
		}
		ps = append(ps, s)
	}
	r := "func " + f.Name + "(" + strings.Join(ps, ", ") + ")"
	if f.Ret != nil {
		r += " -> " + ts(f.Ret)
	} else {
		for _, in := range f.insts {
			if !in.retOpen && in.Ret != nil && c.in.resolve(in.Ret).K != KVoid && len(f.insts) == 1 {
				r += " -> " + c.in.str(in.Ret)
			}
		}
	}
	return r
}

func exprStr(x Expr) string {
	switch e := x.(type) {
	case *EInt:
		return fmt.Sprint(e.V)
	case *EFloat:
		return fmt.Sprint(e.V)
	case *EBool:
		return fmt.Sprint(e.V)
	case *ENone:
		return "none"
	case *EStr:
		s := ""
		for _, p := range e.Parts {
			s += p.Lit
		}
		return fmt.Sprintf("%q", s)
	case *EList:
		return "[" + strings.Repeat("...", min(1, len(e.Items))) + "]"
	case *EMap:
		return "{" + strings.Repeat("...", min(1, len(e.Keys))) + "}"
	}
	return "..."
}

func typeXStr(x TypeX) string {
	list := func(l []TypeX) string {
		var s []string
		for _, i := range l {
			s = append(s, typeXStr(i))
		}
		return strings.Join(s, ", ")
	}
	switch t := x.(type) {
	case *TName:
		s := t.Name
		if t.Mod != "" {
			s = t.Mod + "." + s
		}
		if len(t.Args) > 0 {
			s += "<" + list(t.Args) + ">"
		}
		return s
	case *TList:
		return "[" + typeXStr(t.Elem) + "]"
	case *TSet:
		return "{" + typeXStr(t.Elem) + "}"
	case *TMap:
		return "{" + typeXStr(t.Key) + ": " + typeXStr(t.Val) + "}"
	case *TOpt:
		return typeXStr(t.Elem) + "?"
	case *TTuple:
		return "(" + list(t.Items) + ")"
	case *TFunc:
		if t.Ret == nil {
			return "func(" + list(t.Params) + ")"
		}
		return "(" + list(t.Params) + ") -> " + typeXStr(t.Ret)
	}
	return "?"
}

// funcValue turns a named function into a closure value.
func (c *Checker) funcValue(x Expr, f *FuncDecl, w *Type, p Pos) *Node {
	if w == nil || w.K != KFunc {
		if len(f.allParams()) > 0 {
			c.fail(p, "'%s' needs parentheses, or parameter types when it is used as a value", f.Name)
		}
		fc := c.declCtx(f, map[string]*Type{})
		var ps []*Type
		for _, q := range f.Params {
			ps = append(ps, c.typeX(q.Type, fc))
		}
		var r *Type
		if f.Ret != nil {
			r = c.typeX(f.Ret, fc)
		} else if f.Extern == "" {
			in := c.getInst(f, map[string]*Type{}, p)
			c.elabInst(in)
			if in.retOpen {
				c.fail(p, "'%s' needs a declared result type here", f.Name)
			}
			r = in.Ret
		} else {
			r = tVoid
		}
		w = c.in.fn(ps, r)
	}
	n := len(f.Params)
	if len(w.E) < n {
		n = len(w.E)
	}
	return c.wrapCall(x, n, w, p)
}

func (c *Checker) wrapCall(x Expr, n int, w *Type, p Pos) *Node {
	l := &ELambda{base: base{p}}
	call := &ECall{base: base{p}, Fn: x}
	for i := 0; i < n; i++ {
		nm := fmt.Sprintf("·%d", i)
		l.Params = append(l.Params, &Param{Name: nm, Pos: p})
		call.Args = append(call.Args, Arg{X: &EName{base{p}, nm}, Pos: p})
	}
	l.X = call
	return c.lambda(l, w, nil)
}

func (c *Checker) lambda(e *ELambda, w *Type, selfRet *Type) *Node {
	p := e.Pos
	in := c.newInst("lambda", p)
	if e.Name != "" {
		in.Name = e.Name
	}
	in.Mod = c.fc.mod
	in.Parent = c.fc.fn
	in.state = 1
	if w != nil && w.K != KFunc {
		w = nil
	}
	if w != nil && len(e.Params) > len(w.E) {
		c.fail(p, "this function takes %d parameter(s) but %d expected", len(e.Params), len(w.E))
	}
	fc := &fctx{fn: in, mod: c.fc.mod, env: c.fc.env, td: c.fc.td, me: c.fc.me, narrow: copyNarrow(c.fc.narrow)}
	fc.scope = &scope{up: c.fc.scope, names: map[string]*Var{}, fn: in}
	var ps []*Type
	old := c.fc
	var ret *Type
	if w != nil {
		ret = w.R
	}
	if e.Ret != nil {
		ret = c.typeX(e.Ret, c.fc)
	} else if selfRet != nil {
		ret = selfRet
	}
	c.fc = fc
	defer func() { c.fc = old }()
	for i, q := range e.Params {
		var t *Type
		if q.Type != nil {
			t = c.typeX(q.Type, fc)
		} else if w != nil {
			t = w.E[i]
		} else {
			c.fail(q.Pos, "the type of '%s' is not known here\nwrite it down: (%s: int) -> ...", q.Name, q.Name)
		}
		if q.Name == "_" {
			v := c.temp(t)
			v.Param = true
			in.Params = append(in.Params, v)
		} else {
			in.Params = append(in.Params, c.declareParam(q.Name, q.Pos, t))
		}
		ps = append(ps, t)
	}
	if w != nil {
		for i := len(e.Params); i < len(w.E); i++ {
			v := c.temp(w.E[i])
			v.Param = true
			in.Params = append(in.Params, v)
			ps = append(ps, w.E[i])
		}
	}
	rk := KVar
	if ret != nil {
		ret = c.in.resolve(ret)
		rk = ret.K
	}
	if e.X != nil {
		if rk == KVoid {
			in.Ret = tVoid
			x := c.expr(e.X, tVoid)
			in.Body = []*Node{{Op: SxExpr, A: []*Node{x}, T: tVoid, Pos: p}}
		} else {
			x := c.expr(e.X, ret)
			c.settle(x, p)
			if ret != nil {
				x = c.coerce(x, ret, e.X.P())
			}
			in.Ret = x.T
			if ret != nil && rk != KVar {
				in.Ret = ret
			}
			in.Body = []*Node{{Op: SxReturn, A: []*Node{x}, T: tVoid, Pos: p}}
		}
	} else {
		if rk == KVar || ret != nil && c.in.isOpen(ret) && rk != KVoid {
			in.retOpen = true
			in.retVar = ret
			in.Body = c.block(e.Body)
			if ret != nil && c.in.resolve(ret).K != KVar {
				for _, r := range in.rets {
					if len(r.A) > 0 {
						r.A[0] = c.coerce(r.A[0], ret, r.Pos)
					}
				}
			}
			c.finishRets(in, p, in.Body)
			if ret != nil && !c.in.same(ret, in.Ret) {
				c.fail(p, "this function should return %s but returns %s", c.in.str(ret), c.in.str(in.Ret))
			}
		} else {
			in.Ret = ret
			in.Body = c.block(e.Body)
			c.finishRets(in, p, in.Body)
		}
	}
	in.state = 2
	c.insts = append(c.insts, in)
	return &Node{Op: OClosure, Fn: in, T: c.in.fn(ps, in.Ret), Pos: p}
}

func (c *Checker) strLit(e *EStr) *Node {
	if len(e.Parts) == 0 {
		return &Node{Op: OText, T: tText, Pos: e.Pos}
	}
	if len(e.Parts) == 1 && e.Parts[0].X == nil {
		return &Node{Op: OText, S: e.Parts[0].Lit, T: tText, Pos: e.Pos}
	}
	n := &Node{Op: OConcat, T: tText, Pos: e.Pos}
	for _, p := range e.Parts {
		if p.X == nil {
			n.A = append(n.A, &Node{Op: OText, S: p.Lit, T: tText, Pos: e.Pos})
			continue
		}
		x := c.expr(p.X, nil)
		if p.Fmt != "" {
			spec, _ := ParseFmt(p.Fmt)
			t := c.in.resolve(x.T)
			if t.K == KAny || t.K == KOpt {
				if spec.Prec >= 0 || spec.Comma || spec.Verb != 0 {
					x = c.coerce(x, tFloat, p.X.P())
				} else {
					x = c.toText(x, p.X.P())
				}
			} else if !isNum(t) {
				if spec.Comma || spec.Verb != 0 {
					c.fail(p.X.P(), "the format '%s' only works with numbers", p.Fmt)
				}
				x = c.toText(x, p.X.P())
			}
			n.A = append(n.A, &Node{Op: OFmt, T: tText, S: p.Fmt, A: []*Node{x}, Pos: e.Pos})
			continue
		}
		n.A = append(n.A, c.toText(x, p.X.P()))
	}
	return n
}

// items elaborates collection elements to one common type.
func (c *Checker) items(xs []Expr, et *Type, what string) ([]*Node, *Type) {
	var out []*Node
	if et != nil && c.in.resolve(et).K != KVar && !c.in.isOpen(et) {
		for _, x := range xs {
			out = append(out, c.exprTo(x, et))
		}
		return out, et
	}
	var t *Type
	for _, x := range xs {
		hint := t
		if hint == nil {
			hint = et
		} else if c.in.resolve(hint).K == KInt || c.in.resolve(hint).K == KAny {
			hint = nil
		}
		n := c.expr(x, hint)
		if c.in.resolve(n.T).K == KVoid {
			c.fail(x.P(), "this has no value")
		}
		out = append(out, n)
		if t == nil {
			t = n.T
			continue
		}
		j := c.join(t, n.T)
		if j == nil {
			if c.anyable(t) && c.anyable(n.T) {
				j = tAny
			} else {
				c.fail(x.P(), "the items of %s have different types: %s and %s", what, c.in.str(t), c.in.str(n.T))
			}
		}
		t = j
	}
	if t == nil {
		t = et
		if t == nil {
			t = c.in.fresh()
		}
	} else if et != nil {
		c.in.same(et, t)
	}
	for i := range out {
		out[i] = c.coerce(out[i], t, xs[i].P())
	}
	return out, t
}

func (c *Checker) listLit(e *EList, w *Type) *Node {
	n := &Node{Op: OList, Pos: e.Pos}
	var et *Type
	if w != nil && w.K == KOpt {
		w = c.in.resolve(w.E[0])
	}
	if w != nil && w.K == KList {
		et = w.E[0]
	}
	if w != nil && w.K == KAny {
		et = tAny
	}
	n.A, et = c.items(e.Items, et, "a list")
	n.T = c.in.list(et)
	return n
}

func (c *Checker) mapLit(e *EMap, w *Type) *Node {
	n := &Node{Op: OMap, Pos: e.Pos}
	var kt, vt *Type
	if w != nil && w.K == KOpt {
		w = c.in.resolve(w.E[0])
	}
	if w != nil && w.K == KMap {
		kt, vt = w.E[0], w.E[1]
	}
	if w != nil && w.K == KSet && len(e.Keys) == 0 {
		return &Node{Op: OSet, T: w, Pos: e.Pos}
	}
	if w != nil && w.K == KAny {
		kt, vt = tText, tAny
	}
	ks, kt := c.items(e.Keys, kt, "the keys")
	vs, vt := c.items(e.Vals, vt, "a map")
	c.keyable(kt, e.Pos)
	for i := range ks {
		n.A = append(n.A, ks[i], vs[i])
	}
	n.T = c.in.mapT(kt, vt)
	c.wantHelper("hash", kt, nil)
	c.wantHelper("eq", kt, nil)
	return n
}

func (c *Checker) comp(e *EComp, w *Type) *Node {
	p := e.Pos
	c.push()
	defer c.pop()
	seq := &Node{Op: OSeq, Pos: p}
	var res *Type
	res = c.in.fresh()
	acc := c.temp(res)
	var init *Node
	if e.Key == nil {
		et := c.in.fresh()
		if w != nil && w.K == KList {
			et = w.E[0]
		}
		init = &Node{Op: OList, T: c.in.list(et), Pos: p}
	} else {
		k, v := c.in.fresh(), c.in.fresh()
		if w != nil && w.K == KMap {
			k, v = w.E[0], w.E[1]
		}
		init = &Node{Op: OMap, T: c.in.mapT(k, v), Pos: p}
	}
	acc.T = init.T
	var build func(i int) []*Node
	build = func(i int) []*Node {
		if i == len(e.Fors) {
			if e.Key == nil {
				x := c.expr(e.Elem, init.T.E[0])
				x = c.coerce(x, init.T.E[0], e.Elem.P())
				f := c.findMethod(init.T, "add")
				call := c.callMethod(c.ref(acc), f, []Arg{{X: &eNode{base{p}, x}, Pos: p}}, nil, p, nil)
				return one(&Node{Op: SxExpr, A: []*Node{call}, T: tVoid, Pos: p})
			}
			k := c.exprTo(e.Key, init.T.E[0])
			c.keyable(k.T, p)
			c.wantHelper("hash", init.T.E[0], nil)
			c.wantHelper("eq", init.T.E[0], nil)
			v := c.exprTo(e.Elem, init.T.E[1])
			return one(&Node{Op: SxSet, T: tVoid, Pos: p, A: []*Node{{Op: OMapAt, T: init.T.E[1], A: []*Node{c.ref(acc), k}, Pos: p}, v}})
		}
		f := e.Fors[i]
		var pos []Pos
		for range f.Vars {
			pos = append(pos, f.Pos)
		}
		return c.forLoop(f.Pos, f.Vars, pos, f.Iter, nil, func() []*Node {
			if f.Cond == nil {
				return build(i + 1)
			}
			cn := c.cond(f.Cond)
			y, _ := c.facts(f.Cond)
			n := &Node{Op: SxIf, T: tVoid, Pos: f.Pos, A: []*Node{cn}}
			c.withFacts(y, func() { n.Body = build(i + 1) })
			return one(n)
		})
	}
	seq.Body = append([]*Node{c.decl(acc, init)}, build(0)...)
	seq.A = []*Node{c.ref(acc)}
	seq.T = init.T
	return seq
}

func (c *Checker) index(e *EIndex) *Node {
	n := c.expr(e.X, nil)
	t := c.in.resolve(n.T)
	p := e.Pos
	switch t.K {
	case KList:
		if r, ok := e.I.(*ERange); ok {
			return c.slice(&ESlice{base{p}, &eNode{base{p}, n}, r.A, plusOne(r)})
		}
		return c.nd(OListAt, t.E[0], p, n, c.exprTo(e.I, tInt))
	case KText:
		return c.nd(OTextAt, tText, p, n, c.exprTo(e.I, tInt))
	case KBytes:
		return c.nd(OBytesAt, tInt, p, n, c.exprTo(e.I, tInt))
	case KMap:
		k := c.exprTo(e.I, t.E[0])
		c.wantHelper("hash", t.E[0], nil)
		c.wantHelper("eq", t.E[0], nil)
		c.wantHelper("str", t.E[0], nil)
		return c.nd(OMapAt, t.E[1], p, n, k)
	case KAny:
		return c.nd(OAnyAt, tAny, p, n, c.exprTo(e.I, tAny))
	case KTuple:
		if i, ok := e.I.(*EInt); ok {
			if i.V < 0 || int(i.V) >= len(t.E) {
				c.fail(p, "this tuple has only %d values", len(t.E))
			}
			return &Node{Op: OTupleGet, A: []*Node{n}, J: int(i.V), T: t.E[i.V], Pos: p}
		}
		c.fail(p, "a tuple can only be indexed with a fixed number")
	case KRecord:
		if f := c.findMethod(t, "get_at"); f != nil {
			return c.callMethod(n, f, []Arg{{X: e.I, Pos: e.I.P()}}, nil, p, nil)
		}
	case KOpt:
		c.fail(p, "this value may be none; check it first with 'if ... != none' or use 'or'")
	case KBad:
		return n
	case KVar:
		c.fail(p, "the type of this value is not known yet\ngive it a type where it is created")
	}
	c.fail(p, "%s cannot be indexed with [ ]", c.in.str(t))
	return nil
}

func plusOne(r *ERange) Expr {
	if r.Excl {
		return r.B
	}
	return &EBin{base{r.Pos}, "+", r.B, &EInt{base{r.Pos}, 1}}
}

func (c *Checker) slice(e *ESlice) *Node {
	n := c.expr(e.X, nil)
	var args []Arg
	if e.A != nil {
		args = append(args, Arg{X: e.A, Pos: e.Pos})
	} else {
		args = append(args, Arg{X: &EInt{base{e.Pos}, 0}, Pos: e.Pos})
	}
	if e.B != nil {
		args = append(args, Arg{X: e.B, Pos: e.Pos})
	}
	return c.method(n, "slice", args, e.Pos)
}

func (c *Checker) unary(e *EUn, w *Type) *Node {
	p := e.Pos
	if e.Op == "not" {
		return c.nd(ONot, tBool, p, c.cond(e.X))
	}
	n := c.expr(e.X, w)
	t := c.in.resolve(n.T)
	if t.K == KBad {
		return n
	}
	if e.Op == "-" {
		if isNum(t) {
			r := c.nd(OUn, t, p, n)
			r.S = "-"
			return r
		}
		if t.K == KAny {
			return c.anyArith("-", c.coerce(&Node{Op: OInt, T: tInt, Pos: p}, tAny, p), n, p)
		}
		if c.findMethod(t, "negate") != nil {
			return c.method(n, "negate", nil, p)
		}
	} else if t.K == KInt {
		r := c.nd(OUn, t, p, n)
		r.S = "~"
		return r
	}
	c.fail(p, "'%s' does not work with %s", e.Op, c.in.str(t))
	return nil
}

func (c *Checker) anyArith(op string, l, r *Node, p Pos) *Node {
	n := c.nd(OBin, tAny, p, c.coerce(l, tAny, p), c.coerce(r, tAny, p))
	n.S = op
	return n
}

func (c *Checker) binary(e *EBin, w *Type) *Node {
	p := e.Pos
	switch e.Op {
	case "and":
		l := c.cond(e.L)
		y, _ := c.facts(e.L)
		var r *Node
		c.withFacts(y, func() { r = c.cond(e.R) })
		return c.nd(OAnd, tBool, p, l, r)
	case "or":
		l := c.expr(e.L, nil)
		t := c.in.resolve(l.T)
		if t.K == KOpt || t.K == KAny {
			if w != nil && w.K == KBool && t.K == KOpt && c.in.resolve(t.E[0]).K != KBool {
				_, no := c.facts(e.L)
				var r *Node
				c.withFacts(no, func() { r = c.cond(e.R) })
				return c.nd(OOr, tBool, p, c.nd(OOptHas, tBool, p, l), r)
			}
			tmp := c.temp(l.T)
			seq := &Node{Op: OSeq, Pos: p, Body: one(c.decl(tmp, l))}
			if t.K == KAny {
				r := c.expr(e.R, w)
				is := c.nd(OAnyIs, tBool, p, c.ref(tmp))
				is.S = "some"
				seq.T = r.T
				seq.A = one(c.nd(OCond, r.T, p, is, c.coerce(c.ref(tmp), r.T, p), r))
				return seq
			}
			r := c.expr(e.R, t.E[0])
			rt := c.in.resolve(r.T)
			var res *Type
			if rt.K == KOpt {
				res = c.join(t, rt)
			} else if c.fits(r, t.E[0]) {
				res = t.E[0]
			} else {
				res = c.join(t.E[0], rt)
			}
			if res == nil {
				c.fail(p, "the default after 'or' should be %s, not %s", c.in.str(t.E[0]), c.in.str(rt))
			}
			var a *Node
			if c.in.resolve(res).K == KOpt {
				a = c.coerce(c.ref(tmp), res, p)
			} else {
				g := c.nd(OOptGet, t.E[0], p, c.ref(tmp))
				g.Flag = true
				a = c.coerce(g, res, p)
			}
			seq.T = res
			seq.A = one(c.nd(OCond, res, p, c.nd(OOptHas, tBool, p, c.ref(tmp)), a, c.coerce(r, res, e.R.P())))
			return seq
		}
		if t.K != KBool && t.K != KBad {
			c.fail(e.L.P(), "'or' needs true/false or a value that may be none, but this is %s", c.in.str(t))
		}
		_, no := c.facts(e.L)
		var r *Node
		c.withFacts(no, func() { r = c.cond(e.R) })
		return c.nd(OOr, tBool, p, l, r)
	case "==", "!=":
		var l, r *Node
		if _, ok := e.L.(*ENone); ok {
			r = c.rawPath(e.R)
			l = c.nd(OOptNone, r.T, p)
			l, r = r, l
		} else if _, ok := e.R.(*ENone); ok {
			l = c.rawPath(e.L)
			r = c.nd(OOptNone, l.T, p)
		} else {
			l = c.expr(e.L, nil)
			r = c.expr(e.R, l.T)
		}
		n := c.eq(l, r, p)
		if e.Op == "!=" {
			n = c.nd(ONot, tBool, p, n)
		}
		return n
	case "<", ">", "<=", ">=":
		l := c.expr(e.L, nil)
		return c.compare(e.Op, l, c.expr(e.R, l.T), p)
	case "in":
		return c.contains(e)
	}
	l := c.expr(e.L, w)
	return c.arith(e.Op, l, e.R, p)
}

// rawPath elaborates a value compared with none without unwrapping it.
func (c *Checker) rawPath(x Expr) *Node {
	k := c.pathKey(x)
	if k != "" && c.fc.narrow[k] != nil {
		s := c.fc.narrow[k]
		delete(c.fc.narrow, k)
		n := c.expr(x, nil)
		c.fc.narrow[k] = s
		return n
	}
	return c.expr(x, nil)
}

func (c *Checker) contains(e *EBin) *Node {
	p := e.Pos
	if r, ok := e.R.(*ERange); ok {
		l := c.expr(e.L, nil)
		if !isNum(c.in.resolve(l.T)) {
			l = c.coerce(l, tInt, p)
		}
		v := c.temp(l.T)
		op := "<="
		if r.Excl {
			op = "<"
		}
		a := c.compare(">=", c.ref(v), c.expr(r.A, l.T), p)
		b := c.compare(op, c.ref(v), c.expr(r.B, l.T), p)
		return &Node{Op: OSeq, T: tBool, Pos: p, Body: one(c.decl(v, l)), A: one(c.nd(OAnd, tBool, p, a, b))}
	}
	r := c.expr(e.R, nil)
	t := c.in.resolve(r.T)
	var et *Type
	switch t.K {
	case KList, KSet, KMap:
		et = t.E[0]
	case KText:
		et = tText
	case KOpt:
		c.fail(p, "this value may be none; check it first")
	}
	l := c.expr(e.L, et)
	v := c.temp(l.T)
	name := "contains"
	call := c.method(r, name, []Arg{{X: &eNode{base{p}, c.ref(v)}, Pos: p}}, p)
	return &Node{Op: OSeq, T: tBool, Pos: p, Body: one(c.decl(v, l)), A: one(c.coerce(call, tBool, p))}
}

func (c *Checker) eq(l, r *Node, p Pos) *Node {
	lt, rt := c.in.resolve(l.T), c.in.resolve(r.T)
	if lt.K == KBad || rt.K == KBad {
		return &Node{Op: OBool, T: tBool, Pos: p}
	}
	if r.Op == OOptNone {
		if lt.K == KOpt {
			return c.nd(ONot, tBool, p, c.nd(OOptHas, tBool, p, l))
		}
		if lt.K == KAny {
			n := c.nd(OAnyIs, tBool, p, l)
			n.S = "none"
			return n
		}
		c.fail(p, "%s is never none, so this check is not needed", c.in.str(lt))
	}
	j := c.join(lt, rt)
	if j == nil && lt.K == KIface && rt.K == KRecord {
		j = lt
	}
	if j == nil {
		c.fail(p, "%s and %s can never be equal", c.in.str(lt), c.in.str(rt))
	}
	if k := c.in.resolve(j).K; k == KFunc || k == KPtr && false {
		c.fail(p, "functions cannot be compared")
	}
	c.wantHelper("eq", j, nil)
	return c.nd(OEq, tBool, p, c.coerce(l, j, p), c.coerce(r, j, p))
}

func (c *Checker) compare(op string, l, r *Node, p Pos) *Node {
	lt, rt := c.in.resolve(l.T), c.in.resolve(r.T)
	if lt.K == KBad || rt.K == KBad {
		return &Node{Op: OBool, T: tBool, Pos: p}
	}
	if lt.K == KOpt || rt.K == KOpt {
		c.fail(p, "'%s' cannot compare a value that may be none\ncheck it first, or give a default with 'or'", op)
	}
	j := c.join(lt, rt)
	if j == nil {
		c.fail(p, "cannot compare %s with %s", c.in.str(lt), c.in.str(rt))
	}
	j = c.in.resolve(j)
	switch j.K {
	case KFunc, KMap, KSet, KPtr, KIface, KError, KBytes, KOpt:
		c.fail(p, "'%s' does not work with %s", op, c.in.str(j))
	}
	n := c.nd(OCmp, tBool, p, c.coerce(l, j, p), c.coerce(r, j, p))
	n.S = op
	c.wantHelper("cmp", j, nil)
	return n
}

func (c *Checker) chain(e *EChain) *Node {
	seq := &Node{Op: OSeq, T: tBool, Pos: e.Pos}
	var vs []*Node
	for i, x := range e.Xs {
		var w *Type
		if i > 0 {
			w = vs[i-1].T
		}
		n := c.expr(x, w)
		if n.Op != OInt && n.Op != OFloat {
			v := c.temp(n.T)
			seq.Body = append(seq.Body, c.decl(v, n))
			n = c.ref(v)
		}
		vs = append(vs, n)
	}
	var all *Node
	for i, op := range e.Ops {
		var t *Node
		switch op {
		case "==":
			t = c.eq(vs[i], vs[i+1], e.Pos)
		case "!=":
			t = c.nd(ONot, tBool, e.Pos, c.eq(vs[i], vs[i+1], e.Pos))
		default:
			t = c.compare(op, vs[i], vs[i+1], e.Pos)
		}
		if all == nil {
			all = t
		} else {
			all = c.nd(OAnd, tBool, e.Pos, all, t)
		}
	}
	seq.A = one(all)
	return seq
}

var opMethods = map[string]string{"+": "plus", "-": "minus", "*": "times", "/": "divide", "//": "whole_divide", "%": "modulo", "**": "power",
	"|": "union", "&": "intersect", "^": "xor", "<<": "shift_left", ">>": "shift_right"}

func (c *Checker) arith(op string, l *Node, rx Expr, p Pos) *Node {
	lt := c.in.resolve(l.T)
	var hint *Type
	if lt.K != KInt && lt.K != KText {
		hint = lt
	}
	r := c.expr(rx, hint)
	rt := c.in.resolve(r.T)
	if lt.K == KVar && isNum(rt) || rt.K == KVar && isNum(lt) { // x -> x + 1
		c.in.same(lt, rt)
		lt, rt = c.in.resolve(lt), c.in.resolve(rt)
	}
	if lt.K == KBad || rt.K == KBad {
		return &Node{Op: OBadX, T: tBad, Pos: p}
	}
	if lt.K == KVoid || rt.K == KVoid {
		c.fail(p, "one side of '%s' has no value", op)
	}
	if op == "+" && (lt.K == KText || rt.K == KText) {
		for _, t := range []*Type{lt, rt} {
			if t.K == KOpt {
				c.fail(p, "one side of '+' may be none\ngive a default with 'or', or use '!'")
			}
		}
		n := &Node{Op: OConcat, T: tText, Pos: p}
		for _, s := range []*Node{c.toText(l, p), c.toText(r, p)} {
			if s.Op == OConcat {
				n.A = append(n.A, s.A...)
			} else {
				n.A = append(n.A, s)
			}
		}
		return n
	}
	if lt.K == KOpt || rt.K == KOpt {
		c.fail(p, "one side of '%s' may be none\ngive a default with 'or', or use '!' if you are sure", op)
	}
	if isNum(lt) && isNum(rt) {
		t := tInt
		if lt.K == KFloat || rt.K == KFloat || op == "/" {
			t = tFloat
		}
		switch op {
		case "|", "&", "^", "<<", ">>":
			if t == tFloat {
				c.fail(p, "'%s' only works with whole numbers (int)", op)
			}
		}
		n := c.nd(OBin, t, p, c.coerce(l, t, p), c.coerce(r, t, p))
		n.S = op
		return n
	}
	if lt.K == KAny || rt.K == KAny {
		switch op {
		case "+", "-", "*", "/", "//", "%", "**":
			if c.anyable(lt) && c.anyable(rt) {
				return c.anyArith(op, l, r, p)
			}
		}
	}
	m := opMethods[op]
	arg := []Arg{{X: &eNode{base{p}, r}, Pos: p}}
	if f := c.findMethod(lt, m); f != nil {
		return c.callMethod(l, f, arg, nil, p, nil)
	}
	if isNum(lt) && (op == "*" || op == "+") {
		if f := c.findMethod(rt, m); f != nil {
			return c.callMethod(r, f, []Arg{{X: &eNode{base{p}, l}, Pos: p}}, nil, p, nil)
		}
	}
	h := ""
	if op == "+" && lt.K == KList {
		h = "\nuse list.add(item) to add one item"
	}
	if lt.K == KText || rt.K == KText {
		h = "\nconvert the text to a number first, with int(...) or float(...)"
	}
	c.fail(p, "'%s' does not work between %s and %s%s", op, c.in.str(lt), c.in.str(rt), h)
	return nil
}

func (c *Checker) is(e *EIs) *Node {
	x := c.rawPath(e.X)
	v := c.temp(x.T)
	cond, binds := c.pattern(e.Pat, c.ref(v), true)
	if len(binds) > 0 {
		c.fail(e.Pos, "'is' cannot bind names; use 'match' for that")
	}
	if cond == nil {
		cond = &Node{Op: OBool, I: 1, T: tBool, Pos: e.Pos}
	}
	if e.Not {
		cond = c.nd(ONot, tBool, e.Pos, cond)
	}
	return &Node{Op: OSeq, T: tBool, Pos: e.Pos, Body: one(c.decl(v, x)), A: one(cond)}
}

// convert implements "x as T" and int(x), text(x) ...
func (c *Checker) convert(n *Node, t *Type, p Pos) *Node {
	t = c.in.resolve(t)
	f := c.in.resolve(n.T)
	if f == t || f.K == KBad {
		return n
	}
	un := func(op string, r *Type) *Node {
		x := c.nd(OUn, r, p, n)
		x.S = op
		return x
	}
	if f.K == KOpt && t.K != KOpt && t.K != KAny && t.K != KText {
		c.fail(p, "this value may be none, so it cannot be converted\ngive a default with 'or' first")
	}
	switch t.K {
	case KText:
		if f.K == KBytes {
			return un("bytes2text", tText)
		}
		return c.toText(n, p)
	case KInt:
		switch f.K {
		case KFloat:
			return un("f2i", tInt)
		case KText:
			return un("t2i", tInt)
		case KBool:
			return un("b2i", tInt)
		case KAny:
			return un("a2i", tInt)
		case KChoice:
			c.variantsOf(f)
			if f.enum {
				return un("e2i", tInt)
			}
		}
	case KFloat:
		switch f.K {
		case KText:
			return un("t2f", tFloat)
		case KBool:
			return c.nd(OI2F, tFloat, p, un("b2i", tInt))
		case KAny:
			return un("a2f", tFloat)
		}
	case KBool:
		switch f.K {
		case KInt:
			x := c.nd(OBin, tBool, p, n, &Node{Op: OInt, T: tInt, Pos: p})
			x.S = "!="
			return x
		case KAny:
			x := c.nd(OAnyIs, tBool, p, n)
			x.S = "truthy"
			return x
		case KText:
			return un("t2b", tBool)
		}
	case KBytes:
		if f.K == KList && (c.in.resolve(f.E[0]) == tInt || c.in.isOpen(f.E[0])) {
			c.in.same(f.E[0], tInt)
			return un("list2bytes", tBytes)
		}
		if f.K == KText {
			return un("text2bytes", tBytes)
		}
	}
	return c.coerce(n, t, p)
}

// ------------------------------------------------------------------ members

func (c *Checker) fieldNames(t *Type) []string {
	var out []string
	for _, f := range t.D.Fields {
		out = append(out, f.Name)
	}
	for _, f := range t.D.Methods {
		out = append(out, f.Name)
	}
	return out
}

func (c *Checker) private(name string, td *TypeDecl, p Pos) {
	if strings.HasPrefix(name, "_") && td.Mod != c.fc.mod {
		c.fail(p, "'%s' is private to '%s'", name, td.Name)
	}
}

// typeName resolves an expression that names a type.
func (c *Checker) typeName(x Expr) *Type {
	switch e := x.(type) {
	case *EName:
		if c.peekVar(e.Name) != nil {
			return nil
		}
		if t := c.fc.env[e.Name]; t != nil {
			return c.in.resolve(t)
		}
		if t := primNames[e.Name]; t != nil {
			return t
		}
		if s := c.lookupSym(e.Name); s != nil && s.Kind == symType {
			if s.Ty.Kind == "alias" {
				return c.in.resolve(c.typeX(s.Ty.Alias, &fctx{mod: s.Ty.Mod}))
			}
			return c.openType(s.Ty)
		}
	case *EDot:
		if n, ok := e.X.(*EName); ok && c.peekVar(n.Name) == nil {
			if m := c.fc.mod.uses[n.Name]; m != nil {
				if s := m.syms[e.Name]; s != nil && s.Kind == symType {
					if s.Ty.Kind == "alias" {
						return c.in.resolve(c.typeX(s.Ty.Alias, &fctx{mod: s.Ty.Mod}))
					}
					return c.openType(s.Ty)
				}
			}
		}
	}
	return nil
}

func (c *Checker) dot(e *EDot, w *Type) *Node {
	p := e.NPos
	if n, ok := e.X.(*EName); ok && c.peekVar(n.Name) == nil {
		if m := c.fc.mod.uses[n.Name]; m != nil {
			return c.modMember(e, m, w)
		}
	}
	if t := c.typeName(e.X); t != nil {
		if e.Name == completeMark {
			c.completeStatic(t)
		}
		if t.K == KChoice {
			for i, v := range c.variantsOf(t) {
				if v.Name == e.Name {
					return c.variant(t, i, nil, p, w)
				}
			}
			if e.Name == "all" {
				if !t.enum {
					c.fail(p, "'.all' only works for choices without values")
				}
				l := &Node{Op: OList, T: c.in.list(t), Pos: p}
				for i := range t.variants {
					l.A = append(l.A, &Node{Op: OVariant, T: t, I: int64(i), Pos: p})
				}
				return l
			}
		}
		if t.K == KRecord && (e.Name == "field_names" || e.Name == "type_name") {
			if e.Name == "type_name" {
				return &Node{Op: OText, S: t.D.Name, T: tText, Pos: p}
			}
			l := &Node{Op: OList, T: c.in.list(tText), Pos: p}
			for _, f := range t.D.Fields {
				l.A = append(l.A, &Node{Op: OText, S: f.Name, T: tText, Pos: p})
			}
			return l
		}
		if t.K == KRecord && e.Name == "field_types" {
			l := &Node{Op: OList, T: c.in.list(tText), Pos: p}
			for _, f := range c.fieldsOf(t) {
				l.A = append(l.A, &Node{Op: OText, S: c.in.str(f.T), T: tText, Pos: p})
			}
			return l
		}
		if f := c.staticOf(t, e.Name); f != nil {
			if len(f.Params) == 0 && (w == nil || w.K != KFunc) {
				return c.callFunc(f, c.staticEnv(f, t), nil, nil, p, w)
			}
			return c.funcValue(e, f, w, p)
		}
		c.fail(p, "'%s' has no static function '%s'", c.in.str(t), e.Name)
	}
	var obj *Node
	if e.Safe {
		obj = c.rawPath(e.X)
	} else {
		obj = c.expr(e.X, nil)
	}
	if e.Safe {
		return c.safeDot(obj, p, func(o *Node) *Node { return c.member(o, e, w) })
	}
	n := c.member(obj, e, w)
	return c.narrowRead(n, c.pathKey(e))
}

const completeMark = "complete__here"

func (c *Checker) safeDot(obj *Node, p Pos, f func(*Node) *Node) *Node {
	t := c.in.resolve(obj.T)
	if t.K == KBad {
		return obj
	}
	if t.K != KOpt {
		c.fail(p, "'?.' is only for values that may be none; use '.' here")
	}
	v := c.temp(t)
	g := c.nd(OOptGet, t.E[0], p, c.ref(v))
	g.Flag = true
	r := f(g)
	rt := c.in.resolve(r.T)
	if rt.K == KVoid {
		return &Node{Op: OSeq, T: tVoid, Pos: p, Body: []*Node{c.decl(v, obj), {Op: SxIf, T: tVoid, Pos: p, A: []*Node{c.nd(OOptHas, tBool, p, c.ref(v))}, Body: one(&Node{Op: SxExpr, A: one(r), T: tVoid, Pos: p})}}, A: one(c.nd(OUnit, tVoid, p))}
	}
	if rt.K != KOpt {
		rt = c.in.opt(rt)
	}
	return &Node{Op: OSeq, T: rt, Pos: p, Body: one(c.decl(v, obj)), A: one(c.nd(OCond, rt, p, c.nd(OOptHas, tBool, p, c.ref(v)), c.coerce(r, rt, p), c.nd(OOptNone, rt, p)))}
}

func (c *Checker) modMember(e *EDot, m *Module, w *Type) *Node {
	p := e.NPos
	if e.Name == completeMark {
		c.completeModule(m)
	}
	s := m.syms[e.Name]
	if s == nil || strings.HasPrefix(e.Name, "_") || s.Mod != m {
		c.notInModule(m, e.Name, p)
	}
	switch s.Kind {
	case symGlobal:
		v := c.globalVar(s, p)
		v.InFunc = true
		c.addInfo(p, len([]rune(e.Name)), "variable", e.Name, e.Name+": "+c.in.str(v.T), "", v.Pos)
		return c.ref2(v, p)
	case symVariant:
		return c.variant(c.openType(s.Ty), s.Vi, nil, p, w)
	case symFunc:
		c.addInfo(p, len([]rune(e.Name)), "function", e.Name, c.sigStr(s.Fn), s.Fn.Doc, s.Fn.Pos)
		return c.funcValue(e, s.Fn, w, p)
	case symType:
		if w != nil && w.K == KFunc {
			return c.wrapCall(e, len(w.E), w, p)
		}
	}
	c.fail(p, "'%s.%s' is a type; create a value with %s.%s(...)", m.Name, e.Name, m.Name, e.Name)
	return nil
}

// member reads a field or calls a method without parentheses.
func (c *Checker) member(obj *Node, e *EDot, w *Type) *Node {
	t := c.in.resolve(obj.T)
	p := e.NPos
	if e.Name == completeMark {
		c.completeMembers(t)
	}
	switch t.K {
	case KBad:
		return &Node{Op: OBadX, T: tBad, Pos: p}
	case KRecord:
		for i, f := range c.fieldsOf(t) {
			if f.Name == e.Name {
				c.private(e.Name, t.D, p)
				c.addInfo(p, len([]rune(e.Name)), "field", e.Name, e.Name+": "+c.in.str(f.T), f.Decl.Doc, f.Decl.Pos)
				return &Node{Op: OField, A: one(obj), J: i, T: f.T, Pos: p}
			}
		}
	case KTuple:
		if len(e.Name) == 1 && e.Name[0] >= '0' && e.Name[0] <= '9' {
			i := int(e.Name[0] - '0')
			if i >= len(t.E) {
				c.fail(p, "this tuple has only %d values", len(t.E))
			}
			return &Node{Op: OTupleGet, A: one(obj), J: i, T: t.E[i], Pos: p}
		}
	case KError:
		switch e.Name {
		case "message", "kind", "place":
			return &Node{Op: OErrField, S: e.Name, A: one(obj), T: tText, Pos: p}
		}
	case KAny:
		return c.nd(OAnyAt, tAny, p, obj, c.coerce(&Node{Op: OText, S: e.Name, T: tText, Pos: p}, tAny, p))
	case KOpt:
		if c.findMethod(t, e.Name) == nil {
			c.fail(p, "this value may be none, so '.%s' is not safe\ncheck it first with 'if ... != none', or write '?.%s' or '!.%s'", e.Name, e.Name, e.Name)
		}
	case KVar:
		c.fail(p, "the type of this value is not known yet\ngive it a type where it is created")
	}
	if t.K == KIface {
		for i, m := range c.methodsOf(t) {
			if m.Name == e.Name && len(m.Params) == 0 && (w == nil || w.K != KFunc) {
				return &Node{Op: OIfaceCall, A: one(obj), S: m.Name, J: i, T: m.Ret, Pos: p}
			}
		}
	}
	f := c.findMethod(t, e.Name)
	if f == nil {
		c.noMember(t, e.Name, p)
	}
	need := 0
	for _, q := range f.Params {
		if q.Def == nil {
			need++
		}
	}
	if w != nil && w.K == KFunc && (f.Ret == nil || !isFuncX(f.Ret)) {
		n := len(f.Params)
		if len(w.E) < n {
			n = len(w.E)
		}
		v := c.temp(t)
		cl := c.wrapCall(&EDot{base{p}, &eNode{base{p}, c.capRef(v, p)}, e.Name, false, p}, n, w, p)
		return &Node{Op: OSeq, T: cl.T, Pos: p, Body: one(c.decl(v, obj)), A: one(cl)}
	}
	if need > 0 {
		c.fail(p, "'%s' needs %d argument(s): %s", e.Name, need, c.sigStr(f))
	}
	return c.callMethod(obj, f, nil, nil, p, w)
}

// capRef is a reference that captures the variable when elaborated inside a
// closure; the node is shared, so the capture is recorded right away.
func (c *Checker) capRef(v *Var, p Pos) *Node { return c.ref2(v, p) }

func isFuncX(x TypeX) bool { _, ok := x.(*TFunc); return ok }

func (c *Checker) noMember(t *Type, name string, p Pos) {
	var names []string
	if t.D != nil {
		names = c.fieldNames(t)
	}
	for n := range c.exts {
		if c.findMethod(t, n) != nil {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	h := ""
	if t.K == KMap {
		h = "\nto read an entry write: value[\"" + name + "\"]"
	}
	{
		alias := map[string]string{"push": "add", "append": "add", "size": "length", "len": "length", "count": "length", "toString": "to_text", "indexOf": "index_of", "startswith": "starts_with", "endswith": "ends_with", "strip": "trim", "toUpperCase": "upper", "toLowerCase": "lower", "keys": "keys", "has": "contains", "includes": "contains", "each": "map", "charAt": "slice", "substring": "slice", "remove_all": "clear", "forEach": "map", "sorted": "sort", "extend": "add_all", "isdigit": "is_digit", "replaceAll": "replace", "containsKey": "contains", "insertAt": "insert", "title": "title"}
		if a := alias[name]; a != "" && c.findMethod(t, a) != nil {
			h = "\nin Mcode this is called '" + a + "'"
		}
	}
	if s := c.suggest(name, names); s != "" && (h == "" || t.K == KMap) {
		h = s
	}
	what := c.in.str(t)
	c.fail(p, "%s has no '%s'%s", what, name, h)
}

func (c *Checker) staticOf(t *Type, name string) *FuncDecl {
	t = c.in.resolve(t)
	if t.D != nil {
		if f := t.D.methods[name]; f != nil && f.Static {
			return f
		}
	}
	for _, f := range c.exts[name] {
		if f.Static && c.matchExt(f.Ext.Target, t, f.Ext.TParams, &fctx{mod: f.Ext.Mod}) > 0 {
			return f
		}
	}
	return nil
}

func (c *Checker) staticEnv(f *FuncDecl, t *Type) map[string]*Type {
	env := map[string]*Type{}
	if f.Ext != nil {
		return c.methodEnv(f, t)
	}
	return env
}

// ------------------------------------------------------------------ calls

func (c *Checker) call(e *ECall, w *Type) *Node {
	p := e.Pos
	switch fn := e.Fn.(type) {
	case *EName:
		v := c.lookupVar(fn.Name)
		if v == nil {
			if w != nil {
				ct := w
				if ct.K == KOpt {
					ct = c.in.resolve(ct.E[0])
				}
				if ct.K == KChoice {
					for i, v := range c.variantsOf(ct) {
						if v.Name == fn.Name {
							return c.variant(ct, i, e.Args, p, w)
						}
					}
				}
			}
			if t := c.fc.env[fn.Name]; t != nil {
				return c.construct(c.in.resolve(t), e, w)
			}
			s := c.lookupSym(fn.Name)
			if s == nil || s.Mod == c.core && s.Kind == symFunc && primNames[fn.Name] != nil && fn.Name != "error" {
				if t := primNames[fn.Name]; t != nil && t.K != KError {
					return c.primCall(t, e)
				}
			}
			if s != nil {
				return c.symCall(s, e, fn.Pos, fn.Name, w)
			}
			if t := primNames[fn.Name]; t != nil {
				return c.primCall(t, e)
			}
			switch fn.Name {
			case "print", "println", "printf":
				c.fail(p, "'%s' is not known here\nwrite: say value", fn.Name)
			case "embed":
				return c.embed(e)
			case "input":
				c.fail(p, "'input' is not known here\nwrite: ask(\"question\")")
			}
		}
	case *EDot:
		if n, ok := fn.X.(*EName); ok && c.peekVar(n.Name) == nil {
			if m := c.fc.mod.uses[n.Name]; m != nil {
				s := m.syms[fn.Name]
				if s == nil || strings.HasPrefix(fn.Name, "_") || s.Mod != m {
					if fn.Name == completeMark {
						c.completeModule(m)
					}
					c.notInModule(m, fn.Name, fn.NPos)
				}
				return c.symCall(s, e, fn.NPos, fn.Name, w)
			}
		}
		if t := c.typeName(fn.X); t != nil {
			if t.K == KChoice {
				for i, v := range c.variantsOf(t) {
					if v.Name == fn.Name {
						return c.variant(t, i, e.Args, p, w)
					}
				}
			}
			if f := c.staticOf(t, fn.Name); f != nil {
				env := c.staticEnv(f, t)
				c.addInfo(fn.NPos, len([]rune(fn.Name)), "function", fn.Name, c.sigStr(f), f.Doc, f.Pos)
				return c.callFuncT(f, env, nil, e.Args, e.TArgs, fn.NPos, w)
			}
			if fn.Name == "from" && len(e.Args) == 1 {
				if c.in.isOpen(t) && w != nil {
					c.in.same(t, w)
				}
				return c.coerce(c.exprTo(e.Args[0].X, tAny), t, p)
			}
			if fn.Name == completeMark {
				c.completeStatic(t)
			}
			if t.D != nil {
				if f := t.D.methods[fn.Name]; f != nil {
					c.fail(fn.NPos, "'%s' needs an object: call it on a value of type %s", fn.Name, t.D.Name)
				}
			}
			c.fail(fn.NPos, "'%s' has no static function '%s'", c.in.str(t), fn.Name)
		}
		var obj *Node
		if fn.Safe {
			obj = c.rawPath(fn.X)
		} else {
			obj = c.expr(fn.X, nil)
		}
		if fn.Safe {
			return c.safeDot(obj, fn.NPos, func(o *Node) *Node { return c.methodCall(o, fn, e, w) })
		}
		return c.methodCall(obj, fn, e, w)
	}
	f := c.expr(e.Fn, nil)
	return c.callValue(f, e, p)
}

// embed("picture.png") puts a file into the program; its value is the bytes.
func (c *Checker) embed(e *ECall) *Node {
	if len(e.Args) == 1 {
		if n := c.expr(e.Args[0].X, tText); n.Op == OText && n.S != "" {
			f := filepath.Join(filepath.Dir(c.fc.mod.Src.Path), filepath.FromSlash(n.S))
			if st, err := os.Stat(f); err != nil || st.IsDir() {
				c.fail(n.Pos, "cannot find the file '%s'\nembed looks for files next to this source file", n.S)
			}
			for i, x := range c.Embeds {
				if x == f {
					return &Node{Op: OEmbed, I: int64(i), T: tBytes, Pos: e.Pos}
				}
			}
			c.Embeds = append(c.Embeds, f)
			return &Node{Op: OEmbed, I: int64(len(c.Embeds) - 1), T: tBytes, Pos: e.Pos}
		}
	}
	c.fail(e.Pos, "'embed' needs the name of a file in quotes\nlike this: embed(\"picture.png\")")
	return nil
}

func (c *Checker) callValue(f *Node, e *ECall, p Pos) *Node {
	t := c.in.resolve(f.T)
	if t.K == KBad {
		for _, a := range e.Args {
			c.try(func() { c.expr(a.X, nil) })
		}
		return &Node{Op: OBadX, T: tBad, Pos: p}
	}
	if t.K == KOpt && c.in.resolve(t.E[0]).K == KFunc {
		c.fail(p, "this function may be none; check it first with 'if ... != none'")
	}
	if t.K != KFunc {
		c.fail(p, "%s cannot be called like a function", c.in.str(t))
	}
	if x, ok := e.Fn.(*EName); ok {
		if v := c.lookupVar(x.Name); v != nil && v.Local != nil && len(v.Local.Params) == len(t.E) {
			// a function declared inside this one: names and defaults work
			var names []string
			isFn := make([]bool, len(t.E))
			for i, q := range v.Local.Params {
				names = append(names, q.Name)
				isFn[i] = c.in.resolve(t.E[i]).K == KFunc
			}
			slots := c.matchArgs(names, e.Args, p, "'"+x.Name+"'", isFn...)
			n := c.nd(OCallV, t.R, p, f)
			for i, s := range slots {
				if s != nil {
					n.A = append(n.A, c.exprTo(s.X, t.E[i]))
				} else if d := v.Local.Params[i].Def; d != nil {
					n.A = append(n.A, c.exprTo(d, t.E[i]))
				} else {
					c.fail(p, "'%s' needs a value for '%s'", x.Name, names[i])
				}
			}
			return n
		}
	}
	if len(e.Args) != len(t.E) {
		c.fail(p, "this function needs %d argument(s) but got %d", len(t.E), len(e.Args))
	}
	n := c.nd(OCallV, t.R, p, f)
	for i, a := range e.Args {
		if a.Name != "" {
			c.fail(a.Pos, "argument names only work when a function is called directly")
		}
		n.A = append(n.A, c.exprTo(a.X, t.E[i]))
	}
	return n
}

func (c *Checker) primCall(t *Type, e *ECall) *Node {
	if len(e.Args) != 1 {
		if t.K == KBytes && len(e.Args) == 0 {
			x := c.nd(OUn, tBytes, e.Pos, &Node{Op: OText, T: tText, Pos: e.Pos})
			x.S = "text2bytes"
			return x
		}
		c.fail(e.Pos, "%s(...) converts exactly one value", c.in.str(t))
	}
	var h *Type
	if t.K == KAny {
		h = tAny
	}
	return c.convert(c.expr(e.Args[0].X, h), t, e.Pos)
}

func (c *Checker) symCall(s *Sym, e *ECall, p Pos, name string, w *Type) *Node {
	switch s.Kind {
	case symFunc:
		c.addInfo(p, len([]rune(name)), "function", name, c.sigStr(s.Fn), s.Fn.Doc, s.Fn.Pos)
		return c.callFuncT(s.Fn, map[string]*Type{}, nil, e.Args, e.TArgs, p, w)
	case symType:
		c.addInfo(p, len([]rune(name)), "type", name, s.Ty.Kind+" "+name, s.Ty.Doc, s.Ty.Pos)
		if s.Ty.Kind == "alias" {
			return c.construct(c.in.resolve(c.typeX(s.Ty.Alias, &fctx{mod: s.Ty.Mod})), e, w)
		}
		return c.construct(c.openType(s.Ty), e, w)
	case symVariant:
		return c.variant(c.openType(s.Ty), s.Vi, e.Args, p, w)
	case symGlobal:
		v := c.globalVar(s, p)
		if s.Mod != c.fc.mod {
			v.InFunc = true
		}
		return c.callValue(c.narrowRead(c.ref2(v, p), fmt.Sprintf("v%d", v.id)), e, p)
	}
	return nil
}

// construct creates a record value.
func (c *Checker) construct(t *Type, e *ECall, w *Type) *Node {
	p := e.Pos
	if t.K != KRecord {
		if t.K == KChoice {
			c.fail(p, "'%s' is a choice; create one of its cases, like %s.%s", t.D.Name, t.D.Name, t.D.Variants[0].Name)
		}
		if t.K == KIface {
			c.fail(p, "'%s' is an interface and cannot be created directly", t.D.Name)
		}
		return c.primCall(t, e)
	}
	if len(e.TArgs) > 0 {
		if len(e.TArgs) != len(t.E) {
			c.fail(p, "'%s' needs %d type argument(s)", t.D.Name, len(t.E))
		}
		for i, a := range e.TArgs {
			c.in.same(t.E[i], c.typeX(a, c.fc))
		}
	} else if w != nil && w.K == KRecord && w.D == t.D {
		c.in.same(t, w)
	} else if w != nil && w.K == KOpt {
		if o := c.in.resolve(w.E[0]); o.D == t.D {
			c.in.same(t, o)
		}
	}
	fs := c.fieldsOf(t)
	names := make([]string, len(fs))
	types := make([]*Type, len(fs))
	for i, f := range fs {
		names[i], types[i] = f.Name, f.T
	}
	slots := c.matchArgs(names, e.Args, p, "'"+t.D.Name+"'")
	nodes := c.elabArgs(types, slots)
	t = c.in.resolve(t)
	fs = c.fieldsOf(t)
	n := &Node{Op: ONew, T: t, Pos: p}
	for i, f := range fs {
		if nodes[i] != nil {
			n.A = append(n.A, nodes[i])
			continue
		}
		switch {
		case f.Decl.Def != nil:
			if c.in.isOpen(t) {
				c.fail(p, "cannot work out the types of '%s'\nwrite them: %s<int>(...)", t.D.Name, t.D.Name)
			}
			in := c.defaultInst(t, f)
			n.A = append(n.A, &Node{Op: OCall, Fn: in, T: f.T, Pos: p})
		case c.in.resolve(f.T).K == KOpt:
			n.A = append(n.A, c.nd(OOptNone, f.T, p))
		default:
			c.fail(p, "'%s' needs a value for '%s'", t.D.Name, f.Name)
		}
	}
	if t.D.methods["init"] != nil {
		if c.in.isOpen(t) {
			c.fail(p, "cannot work out the types of '%s'\nwrite them: %s<int>(...)", t.D.Name, t.D.Name)
		}
		if in := c.initMethod(t); in != nil {
			v := c.temp(t)
			return &Node{Op: OSeq, T: t, Pos: p, Body: []*Node{c.decl(v, n), {Op: SxExpr, T: tVoid, Pos: p, A: one(&Node{Op: OCall, Fn: in, A: one(c.ref(v)), T: tVoid, Pos: p})}}, A: one(c.ref(v))}
		}
	}
	return n
}

func (c *Checker) variant(t *Type, vi int, args []Arg, p Pos, w *Type) *Node {
	if w != nil {
		o := w
		if o.K == KOpt {
			o = c.in.resolve(o.E[0])
		}
		if o.K == KChoice && o.D == t.D {
			c.in.same(t, o)
		}
	}
	v := c.variantsOf(t)[vi]
	n := &Node{Op: OVariant, I: int64(vi), Pos: p}
	c.addInfo(p, len([]rune(v.Name)), "variant", v.Name, t.D.Name+"."+v.Name, "", t.D.Variants[vi].Pos)
	if len(v.Fields) == 0 && len(args) > 0 {
		c.fail(p, "'%s' does not hold any values", v.Name)
	}
	if len(v.Fields) > 0 && args == nil {
		if w != nil && w.K == KFunc {
			return c.wrapCall(&EDot{base{p}, &EName{base{p}, t.D.Name}, v.Name, false, p}, len(v.Fields), w, p)
		}
		c.fail(p, "'%s' needs %d value(s): %s(...)", v.Name, len(v.Fields), v.Name)
	}
	names := make([]string, len(v.Fields))
	types := make([]*Type, len(v.Fields))
	for i, f := range v.Fields {
		names[i], types[i] = f.Name, f.T
	}
	slots := c.matchArgs(names, args, p, "'"+v.Name+"'")
	n.A = c.elabArgs(types, slots)
	for i, a := range n.A {
		if a == nil {
			if c.in.resolve(types[i]).K == KOpt {
				n.A[i] = c.nd(OOptNone, types[i], p)
				continue
			}
			c.fail(p, "'%s' needs a value for '%s'", v.Name, strings.TrimPrefix(names[i], "_"))
		}
	}
	n.T = c.in.resolve(t)
	return n
}

// matchArgs assigns call arguments to parameters.
func (c *Checker) matchArgs(names []string, args []Arg, p Pos, what string, isFn ...bool) []*Arg {
	slots := make([]*Arg, len(names))
	pos := 0
	for i := range args {
		a := &args[i]
		if a.Name != "" {
			found := false
			for j, n := range names {
				if n == a.Name {
					if slots[j] != nil {
						c.fail(a.Pos, "'%s' is given twice", n)
					}
					slots[j] = a
					found = true
				}
			}
			if !found {
				c.fail(a.Pos, "%s has no parameter called '%s'%s", what, a.Name, c.suggest(a.Name, names))
			}
			continue
		}
		// a trailing 'do' block goes to the last free function parameter
		if l, ok := a.X.(*ELambda); ok && i == len(args)-1 && l.X == nil {
			k := -1
			for j := range names {
				if slots[j] == nil && (j >= len(isFn) || isFn[j]) {
					k = j
				}
			}
			if k >= 0 {
				slots[k] = a
				continue
			}
		}
		for pos < len(names) && slots[pos] != nil {
			pos++
		}
		if pos >= len(names) {
			if len(names) == 0 {
				c.fail(a.Pos, "%s takes no arguments", what)
			}
			c.fail(a.Pos, "too many arguments: %s takes %d", what, len(names))
		}
		slots[pos] = a
	}
	return slots
}

func (c *Checker) deferred(x Expr) bool {
	switch e := x.(type) {
	case *ELambda:
		return true
	case *EName:
		if c.peekVar(e.Name) != nil {
			return false
		}
		if s := c.lookupSym(e.Name); s != nil {
			return s.Kind == symFunc || s.Kind == symType || s.Kind == symVariant && len(s.Ty.Variants[s.Vi].Fields) > 0
		}
	case *EDot:
		if n, ok := e.X.(*EName); ok && c.peekVar(n.Name) == nil {
			if m := c.fc.mod.uses[n.Name]; m != nil {
				if s := m.syms[e.Name]; s != nil {
					return s.Kind == symFunc || s.Kind == symType
				}
			}
		}
	}
	return false
}

// elabArgs elaborates arguments against parameter types that may contain
// type variables. Function arguments go last so that their parameter types
// are known.
func (c *Checker) elabArgs(types []*Type, slots []*Arg) []*Node {
	out := make([]*Node, len(slots))
	for round := 0; round < 2; round++ {
		for i, a := range slots {
			if a == nil || out[i] != nil || round == 0 && c.deferred(a.X) {
				continue
			}
			pt := c.in.resolve(types[i])
			n := c.expr(a.X, pt)
			c.settle(n, a.Pos)
			if c.in.resolve(n.T).K == KVoid && pt.K != KVoid {
				c.fail(a.X.P(), "this has no value")
			}
			// max(1, 2.5): a type found from an int argument may become float
			if types[i].K == KVar {
				nt := c.in.resolve(n.T)
				if types[i].Ref == nil && nt.K == KInt {
					types[i].Lit = true
				} else if types[i].Lit && nt.K == KFloat && pt.K == KInt {
					types[i].Ref = tFloat
				}
			}
			out[i] = c.coerce(n, types[i], a.X.P())
		}
	}
	for i, a := range slots {
		if a != nil && c.in.resolve(types[i]).K == KFloat {
			out[i] = c.coerce(out[i], types[i], a.X.P())
		}
	}
	return out
}

func (c *Checker) callFuncT(f *FuncDecl, env map[string]*Type, recv *Node, args []Arg, targs []TypeX, p Pos, w *Type) *Node {
	if len(targs) > 0 {
		if len(targs) != len(f.TParams) {
			c.fail(p, "'%s' takes %d type argument(s)", f.Name, len(f.TParams))
		}
		for i, n := range f.TParams {
			env[n] = c.typeX(targs[i], c.fc)
		}
	}
	return c.callFunc(f, env, recv, args, p, w)
}

func (c *Checker) callFunc(f *FuncDecl, env map[string]*Type, recv *Node, args []Arg, p Pos, w *Type) *Node {
	for _, n := range f.allParams() {
		if env[n] == nil {
			env[n] = c.in.fresh()
		}
	}
	fc := c.declCtx(f, env)
	names := make([]string, len(f.Params))
	types := make([]*Type, len(f.Params))
	for i, q := range f.Params {
		names[i] = q.Name
		if q.Type != nil {
			types[i] = c.typeX(q.Type, fc)
		} else {
			types[i] = env[fmt.Sprintf("$%d", i)]
		}
	}
	isFn := make([]bool, len(f.Params))
	for i, t := range types {
		k := c.in.resolve(t)
		isFn[i] = k.K == KFunc || k.K == KOpt && c.in.resolve(k.E[0]).K == KFunc || f.Params[i].Type == nil
	}
	slots := c.matchArgs(names, args, p, "'"+f.Name+"'", isFn...)
	for i, s := range slots {
		if s == nil && f.Params[i].Def == nil {
			c.fail(p, "'%s' needs a value for '%s'\n%s", f.Name, f.Params[i].Name, c.sigStr(f))
		}
	}
	// the expected result can fix type parameters: let x: User = db.get(1)
	if f.Ret != nil && w != nil && w.K != KVar && w.K != KVoid && len(f.TParams) > 0 {
		used := false
		for _, n := range f.TParams {
			inParam := false
			for _, q := range f.Params {
				if q.Type != nil && mentions(q.Type, n) {
					inParam = true
				}
			}
			if !inParam && c.in.resolve(env[n]).K == KVar {
				used = true
			}
		}
		if used {
			rt := c.in.resolve(c.typeX(f.Ret, fc))
			ww := w
			if rt.K == KOpt && ww.K != KOpt {
				ww = c.in.opt(ww)
			}
			c.in.same(rt, ww)
		}
	}
	nodes := c.elabArgs(types, slots)
	for i := range nodes {
		if nodes[i] == nil {
			// default values are elaborated in the function's own file
			d := f.Params[i].Def
			mc := c.modCtx(f.Mod)
			dc := &fctx{fn: c.fc.fn, mod: f.Mod, env: env, td: f.Owner, narrow: map[string]*Type{}, scope: &scope{up: mc.scope, names: map[string]*Var{}, fn: c.fc.fn}}
			c.withCtx(dc, func() { nodes[i] = c.coerce(c.expr(d, types[i]), types[i], p) })
		}
	}
	n := &Node{Op: OCall, D: f, Env: env, Pos: p, A: nodes}
	if recv != nil {
		n.A = append([]*Node{recv}, nodes...)
	}
	if f.Extern != "" {
		n.Op = OExtern
		if f.Lib != "" {
			c.Libs[f.Lib] = true
		}
		n.T = tVoid
		if f.Ret != nil {
			n.T = c.typeX(f.Ret, fc)
		}
		if f.Ext != nil {
			c.externNeeds(f, recv)
		}
		return n
	}
	if f.Ret != nil {
		n.T = c.typeX(f.Ret, fc)
		from := ""
		if len(c.fromFn) > 0 {
			from = c.fromFn[len(c.fromFn)-1]
		}
		c.pend = append(c.pend, pendCall{n, from})
		return n
	}
	in := c.getInst(f, env, p)
	n.Fn = in
	if in.state == 0 {
		c.elabInst(in)
	}
	if in.retOpen {
		for _, r := range in.rets {
			if len(r.A) > 0 {
				if t := c.in.resolve(r.A[0].T); t.K != KBad {
					n.T = t
				}
			}
		}
		if n.T == nil {
			c.fail(p, "'%s' calls itself before its result type is known\nadd the result type: func %s(...) -> int", f.Name, f.Name)
		}
		return n
	}
	n.T = in.Ret
	return n
}

// externNeeds requests helpers used by the container primitives.
func (c *Checker) externNeeds(f *FuncDecl, recv *Node) {
	if recv == nil {
		return
	}
	t := c.in.resolve(recv.T)
	if t.K == KMap || t.K == KSet {
		c.wantHelper("hash", t.E[0], nil)
		c.wantHelper("eq", t.E[0], nil)
	}
}

func mentions(x TypeX, n string) bool {
	any := func(l []TypeX) bool {
		for _, i := range l {
			if mentions(i, n) {
				return true
			}
		}
		return false
	}
	switch t := x.(type) {
	case *TName:
		return t.Mod == "" && t.Name == n || any(t.Args)
	case *TList:
		return mentions(t.Elem, n)
	case *TSet:
		return mentions(t.Elem, n)
	case *TOpt:
		return mentions(t.Elem, n)
	case *TMap:
		return mentions(t.Key, n) || mentions(t.Val, n)
	case *TTuple:
		return any(t.Items)
	case *TFunc:
		return any(t.Params) || t.Ret != nil && mentions(t.Ret, n)
	}
	return false
}

func (c *Checker) callMethod(obj *Node, f *FuncDecl, args []Arg, targs []TypeX, p Pos, w *Type) *Node {
	t := c.in.resolve(obj.T)
	return c.callFuncT(f, c.methodEnv(f, t), obj, args, targs, p, w)
}

// method calls a method by name on an elaborated value.
func (c *Checker) method(obj *Node, name string, args []Arg, p Pos) *Node {
	return c.methodCall(obj, &EDot{base{p}, nil, name, false, p}, &ECall{base: base{p}, Args: args}, nil)
}

func (c *Checker) methodCall(obj *Node, d *EDot, e *ECall, w *Type) *Node {
	t := c.in.resolve(obj.T)
	p := d.NPos
	if d.Name == completeMark {
		c.completeMembers(t)
	}
	switch t.K {
	case KBad:
		for _, a := range e.Args {
			if !c.deferred(a.X) {
				c.try(func() { c.expr(a.X, nil) })
			}
		}
		return &Node{Op: OBadX, T: tBad, Pos: p}
	case KVar:
		c.fail(p, "the type of this value is not known yet\ngive it a type where it is created")
	case KRecord:
		if t.D.methods[d.Name] == nil {
			for i, f := range c.fieldsOf(t) {
				if f.Name == d.Name { // a field holding a function
					n := &Node{Op: OField, A: one(obj), J: i, T: f.T, Pos: p}
					if d.X != nil {
						n = c.narrowRead(n, c.pathKey(d))
					}
					return c.callValue(n, e, p)
				}
			}
		}
	case KIface:
		for i, m := range c.methodsOf(t) {
			if m.Name == d.Name {
				slots := c.matchArgs(m.PNames, e.Args, p, "'"+m.Name+"'")
				for j, s := range slots {
					if s == nil {
						c.fail(p, "'%s' needs a value for '%s'", m.Name, m.PNames[j])
					}
				}
				n := &Node{Op: OIfaceCall, S: m.Name, J: i, T: m.Ret, Pos: p, A: one(obj)}
				n.A = append(n.A, c.elabArgs(append([]*Type(nil), m.Params...), slots)...)
				return n
			}
		}
	}
	f := c.findMethod(t, d.Name)
	if f == nil {
		if t.K == KOpt {
			c.fail(p, "this value may be none, so '.%s' is not safe\ncheck it first with 'if ... != none', or write '?.%s(...)' or '!.%s(...)'", d.Name, d.Name, d.Name)
		}
		c.noMember(t, d.Name, p)
	}
	if f.Owner != nil {
		c.private(d.Name, f.Owner, p)
	}
	c.addInfo(p, len([]rune(d.Name)), "function", d.Name, c.sigStr(f), f.Doc, f.Pos)
	return c.callMethod(obj, f, e.Args, e.TArgs, p, w)
}
