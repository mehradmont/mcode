package lang

import "fmt"

func (c *Checker) block(body []Stmt) []*Node {
	c.push()
	saved := c.fc.narrow
	c.fc.narrow = copyNarrow(saved)
	var out []*Node
	dead := false
	for _, s := range body {
		s := s
		if dead {
			if _, ok := s.(*SPass); !ok {
				c.report(&Diag{Pos: s.P(), Msg: "this line can never run", Warn: true})
			}
			dead = false
		}
		c.try(func() {
			n := c.stmt(s)
			out = append(out, n...)
			if c.ends(n) {
				dead = true
			}
		})
	}
	// keep only facts that were invalidated inside the block
	after := c.fc.narrow
	c.fc.narrow = map[string]*Type{}
	for k, v := range saved {
		if after[k] == v {
			c.fc.narrow[k] = v
		}
	}
	c.pop()
	return out
}

func copyNarrow(m map[string]*Type) map[string]*Type {
	o := make(map[string]*Type, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}

func (c *Checker) withFacts(f map[string]*Type, body func()) {
	saved := c.fc.narrow
	c.fc.narrow = copyNarrow(saved)
	for k, v := range f {
		c.fc.narrow[k] = v
	}
	body()
	after := c.fc.narrow
	c.fc.narrow = map[string]*Type{}
	for k, v := range saved {
		if a := after[k]; a == v || f[k] != nil && a == f[k] {
			c.fc.narrow[k] = v
		}
	}
}

func (c *Checker) killPath(key string) {
	if key == "" {
		return
	}
	for k := range c.fc.narrow {
		if k == key || len(k) > len(key) && k[:len(key)] == key && k[len(key)] == '.' {
			delete(c.fc.narrow, k)
		}
	}
}

// killAssigned forgets facts about variables that a loop body assigns.
func (c *Checker) killAssigned(body []Stmt) {
	var walk func([]Stmt)
	tgt := func(x Expr) {
		if k := c.pathKey(x); k != "" {
			c.killPath(k)
		}
	}
	walk = func(b []Stmt) {
		for _, s := range b {
			switch s := s.(type) {
			case *SAssign:
				if t, ok := s.Target.(*ETuple); ok {
					for _, i := range t.Items {
						tgt(i)
					}
				} else {
					tgt(s.Target)
				}
			case *SIf:
				walk(s.Then)
				walk(s.Else)
			case *SWhile:
				walk(s.Body)
			case *SRepeat:
				walk(s.Body)
			case *SFor:
				walk(s.Body)
			case *STry:
				walk(s.Body)
				walk(s.Catch)
				walk(s.Finally)
			case *SExpr:
				if m, ok := s.X.(*EMatch); ok {
					for _, a := range m.Arms {
						walk(a.Body)
					}
				}
			}
		}
	}
	walk(body)
}

func one(n *Node) []*Node { return []*Node{n} }

func (c *Checker) decl(v *Var, x *Node) *Node {
	return &Node{Op: SxDecl, V: v, A: []*Node{x}, T: tVoid, Pos: x.Pos}
}

func (c *Checker) ref(v *Var) *Node { return &Node{Op: OVar, V: v, T: v.T, Pos: v.Pos} }

func isIntLit(x Expr) bool {
	switch v := x.(type) {
	case *EInt:
		return true
	case *EUn:
		return v.Op == "-" && isIntLit(v.X)
	}
	return false
}

// newVar declares a variable for "name = value".
func (c *Checker) newVar(name string, p Pos, x Expr, n *Node, mut bool) *Var {
	lit := isIntLit(x)
	if lit && c.widen[p] {
		n2 := c.coerce(n, tFloat, p)
		*n = *n2
		lit = false
	}
	var v *Var
	if s := c.fc.mod.syms[name]; s != nil && s.Kind == symGlobal && c.isTop() && s.Var == nil && s.Mod == c.fc.mod {
		c.varID++
		v = &Var{Name: name, T: n.T, Owner: c.fc.fn, Mut: mut, id: c.varID, Pos: p, Global: true, Mod: c.fc.mod}
		if c.in.resolve(n.T).K == KVoid {
			s.Var = v
			v.T = tBad
			c.fail(p, "'%s' would hold nothing: the right side has no value", name)
		}
		s.Var = v
		c.fc.fn.Locals = append(c.fc.fn.Locals, v)
		c.addInfo(p, len([]rune(name)), "variable", name, name+": "+c.in.str(n.T), "", p)
	} else {
		v = c.declare(name, p, n.T, mut)
	}
	v.IntLit = lit
	return v
}

func (c *Checker) isTop() bool {
	return c.fc.mod.fc == c.fc && c.fc.scope == c.fc.mod.scope
}

func (c *Checker) stmt(s Stmt) []*Node {
	switch s := s.(type) {
	case *SPass:
		return nil
	case *SExpr:
		if m, ok := s.X.(*EMatch); ok {
			return one(c.match(m, nil, true))
		}
		n := c.expr(s.X, tVoid)
		switch x := s.X.(type) {
		case *ECall, *EUnwrap, *ENone:
		case *EDot:
			if n.Op != OCall && n.Op != OIfaceCall && n.Op != OExtern && n.Op != OSeq && n.Op != OCallV {
				c.report(&Diag{Pos: s.Pos, Msg: "this value is never used", Warn: true})
			}
		case *EBin:
			if x.Op == "==" {
				c.fail(x.Pos, "this compares two values and does nothing with the answer\nuse '=' to store a value")
			}
			c.report(&Diag{Pos: s.Pos, Msg: "this value is never used", Warn: true})
		case *EName:
			if t := c.in.resolve(n.T); t.K == KFunc {
				c.fail(s.Pos, "to call '%s', add parentheses: %s()", x.Name, x.Name)
			}
			c.report(&Diag{Pos: s.Pos, Msg: "this value is never used", Warn: true})
		default:
			c.report(&Diag{Pos: s.Pos, Msg: "this value is never used", Warn: true})
		}
		return one(&Node{Op: SxExpr, A: []*Node{n}, T: tVoid, Pos: s.Pos})
	case *SSay:
		n := &Node{Op: SxSay, T: tVoid, Pos: s.Pos}
		for _, a := range s.Args {
			n.A = append(n.A, c.toText(c.expr(a, nil), a.P()))
		}
		return one(n)
	case *SLet:
		return c.let(s)
	case *SAssign:
		return c.assign(s)
	case *SFunc:
		return c.localFunc(s)
	case *SIf:
		cond := c.cond(s.Cond)
		ft, ff := c.facts(s.Cond)
		n := &Node{Op: SxIf, A: []*Node{cond}, T: tVoid, Pos: s.Pos}
		c.withFacts(ft, func() { n.Body = c.block(s.Then) })
		if s.Else != nil {
			c.withFacts(ff, func() { n.Else = c.block(s.Else) })
			if n.Else == nil {
				n.Else = []*Node{}
			}
		}
		if c.ends(n.Body) {
			for k, v := range ff {
				c.fc.narrow[k] = v
			}
		} else if n.Else != nil && c.ends(n.Else) {
			for k, v := range ft {
				c.fc.narrow[k] = v
			}
		}
		return one(n)
	case *SWhile:
		c.killAssigned(s.Body)
		cond := c.cond(s.Cond)
		ft, ff := c.facts(s.Cond)
		n := &Node{Op: SxWhile, A: []*Node{cond}, T: tVoid, Pos: s.Pos}
		if b, ok := s.Cond.(*EBool); ok && b.V {
			n.Flag = true
		}
		c.withFacts(ft, func() { n.Body = c.loopBody(s.Body) })
		if !hasBreak(n.Body) {
			for k, v := range ff {
				c.fc.narrow[k] = v
			}
		}
		return one(n)
	case *SRepeat:
		c.killAssigned(s.Body)
		n := &Node{Op: SxRepeat, T: tVoid, Pos: s.Pos}
		if s.N != nil {
			n.A = []*Node{c.exprTo(s.N, tInt)}
		}
		n.Body = c.loopBody(s.Body)
		return one(n)
	case *SFor:
		c.killAssigned(s.Body)
		return c.forLoop(s.Pos, s.Vars, s.VPos, s.Iter, s.Step, func() []*Node { return c.loopBody(s.Body) })
	case *SBreak, *SContinue:
		op, w := SxBreak, "break"
		if _, ok := s.(*SContinue); ok {
			op, w = SxContinue, "continue"
		}
		if c.fc.loop == 0 {
			c.fail(s.P(), "'%s' only works inside a loop", w)
		}
		return one(&Node{Op: op, T: tVoid, Pos: s.P()})
	case *SReturn:
		return c.ret(s)
	case *SFail:
		x := c.expr(s.X, tText)
		t := c.in.resolve(x.T)
		if t.K != KError {
			if t.K != KText && t.K != KBad {
				c.fail(s.X.P(), "'fail' needs a message (text) or an error, not %s", c.in.str(t))
			}
		}
		return one(&Node{Op: SxFail, A: []*Node{x}, T: tVoid, Pos: s.Pos})
	case *SAssert:
		n := &Node{Op: SxAssert, T: tVoid, Pos: s.Pos, S: s.Text}
		n.A = []*Node{c.cond(s.X)}
		if s.Msg != nil {
			n.A = append(n.A, c.toText(c.expr(s.Msg, tText), s.Msg.P()))
		} else if b, ok := s.X.(*EBin); ok && b.Op == "==" && n.A[0].Op == OEq {
			// show both sides when a comparison fails
			l, r := n.A[0].A[0], n.A[0].A[1]
			if c.printable(l.T) {
				a, d := c.temp(l.T), c.temp(r.T)
				n.Body = []*Node{c.decl(a, l), c.decl(d, r)}
				n.A[0] = &Node{Op: OEq, T: tBool, A: []*Node{c.ref(a), c.ref(d)}, Pos: s.Pos}
				n.Else = []*Node{c.toText(c.ref(a), s.Pos), c.toText(c.ref(d), s.Pos)}
			}
		}
		ft, _ := c.facts(s.X)
		for k, v := range ft {
			c.fc.narrow[k] = v
		}
		return one(n)
	case *STry:
		c.fc.fn.HasTry = true
		n := &Node{Op: SxTry, T: tVoid, Pos: s.Pos, Flag: s.Has}
		c.killAssigned(s.Body)
		n.Body = c.block(s.Body)
		if s.Has {
			c.push()
			c.fc.scope.names = map[string]*Var{}
			v := c.temp(tError)
			if s.Var != "" {
				v = c.declare(s.Var, s.VPos, tError, false)
				v.Used = true
			}
			n.V = v
			n.Else = c.block(s.Catch)
			if n.Else == nil {
				n.Else = []*Node{}
			}
			c.pop()
		}
		if s.Finally != nil {
			c.killAssigned(s.Finally)
			loop := c.fc.loop
			c.fc.loop = 0
			n.Fin = c.block(s.Finally)
			c.fc.loop = loop
			if n.Fin == nil {
				n.Fin = []*Node{}
			}
			if hasReturn(n.Fin) {
				c.fail(s.Pos, "'return' is not allowed inside 'finally'")
			}
		}
		return one(n)
	}
	c.fail(s.P(), "unsupported statement")
	return nil
}

func hasReturn(b []*Node) bool {
	for _, n := range b {
		if n.Op == SxReturn || hasReturn(n.Body) || hasReturn(n.Else) || hasReturn(n.Fin) {
			return true
		}
	}
	return false
}

func (c *Checker) printable(t *Type) bool {
	switch c.in.resolve(t).K {
	case KFunc, KPtr, KVoid, KBad:
		return false
	}
	return true
}

func (c *Checker) loopBody(b []Stmt) []*Node {
	c.fc.loop++
	defer func() { c.fc.loop-- }()
	return c.block(b)
}

func (c *Checker) ret(s *SReturn) []*Node {
	in := c.fc.fn
	if in == c.fc.mod.init {
		if s.X != nil {
			c.fail(s.Pos, "'return' with a value only works inside a function")
		}
		return one(&Node{Op: SxReturn, T: tVoid, Pos: s.Pos})
	}
	n := &Node{Op: SxReturn, T: tVoid, Pos: s.Pos}
	if in.retOpen {
		if s.X != nil {
			var want *Type
			for _, r := range in.rets {
				if len(r.A) > 0 {
					if t := c.in.resolve(r.A[0].T); t.K != KInt {
						want = t
					}
				}
			}
			x := c.expr(s.X, want)
			if c.in.resolve(x.T).K == KVoid {
				return []*Node{{Op: SxExpr, A: []*Node{x}, T: tVoid, Pos: s.Pos}, n}
			}
			n.A = []*Node{x}
			if in.retVar != nil && c.in.resolve(in.retVar).K == KVar {
				c.in.same(in.retVar, x.T)
			}
		}
		in.rets = append(in.rets, n)
		return one(n)
	}
	rt := c.in.resolve(in.Ret)
	if rt.K == KVoid {
		if s.X != nil {
			x := c.expr(s.X, tVoid)
			if in.Decl != nil && c.in.resolve(x.T).K != KVoid {
				c.fail(s.X.P(), "'%s' does not return a value\nadd '-> %s' after its parameters", in.Name, c.in.str(x.T))
			}
			return []*Node{{Op: SxExpr, A: []*Node{x}, T: tVoid, Pos: s.Pos}, n}
		}
		return one(n)
	}
	if s.X == nil {
		if rt.K == KOpt {
			n.A = []*Node{{Op: OOptNone, T: rt, Pos: s.Pos}}
			return one(n)
		}
		c.fail(s.Pos, "this 'return' needs a value of type %s", c.in.str(rt))
	}
	n.A = []*Node{c.exprTo(s.X, rt)}
	return one(n)
}

func (c *Checker) let(s *SLet) []*Node {
	if len(s.Names) > 1 {
		if s.Type != nil {
			c.fail(s.Pos, "a type cannot be written for several names at once")
		}
		n := c.expr(s.X, nil)
		return c.unpack(s.Names, s.NPos, n, s.Mut)
	}
	name, p := s.Names[0], s.NPos[0]
	if c.fc.scope.names[name] != nil && name != "_" {
		c.fail(p, "'%s' already exists here\nto change it, write '%s = ...' without 'let' or 'var'", name, name)
	}
	if s.Type != nil {
		t := c.typeX(s.Type, c.fc)
		var n *Node
		if s.X == nil {
			n = c.zero(t, p)
		} else if ok := c.try(func() { n = c.exprTo(s.X, t) }); !ok {
			n = &Node{Op: OBadX, T: t, Pos: p}
		}
		v := c.newVar(name, p, nil, n, s.Mut)
		v.T = t
		return one(c.decl(v, n))
	}
	var n *Node
	if ok := c.try(func() { n = c.expr(s.X, nil) }); !ok {
		n = &Node{Op: OBadX, T: tBad, Pos: p}
	}
	c.settle(n, p)
	v := c.newVar(name, p, s.X, n, s.Mut)
	return one(c.decl(v, n))
}

// settle turns interface-less none literals into open optionals.
func (c *Checker) settle(n *Node, p Pos) {
	if n.Op == OOptNone && c.in.resolve(n.T).K == KVar {
		n.T = c.in.opt(n.T)
	}
}

func (c *Checker) zero(t *Type, p Pos) *Node {
	t = c.in.resolve(t)
	switch t.K {
	case KInt:
		return &Node{Op: OInt, T: t, Pos: p}
	case KFloat:
		return &Node{Op: OFloat, T: t, Pos: p}
	case KBool:
		return &Node{Op: OBool, T: t, Pos: p}
	case KText:
		return &Node{Op: OText, T: t, Pos: p}
	case KOpt:
		return &Node{Op: OOptNone, T: t, Pos: p}
	case KList:
		return &Node{Op: OList, T: t, Pos: p}
	case KMap:
		return &Node{Op: OMap, T: t, Pos: p}
	case KSet:
		return &Node{Op: OSet, T: t, Pos: p}
	case KAny:
		return &Node{Op: OToAny, T: t, A: []*Node{{Op: OUnit, T: tVoid, Pos: p}}, Pos: p}
	}
	c.fail(p, "this variable needs a starting value")
	return nil
}

func (c *Checker) unpack(names []string, pos []Pos, n *Node, mut bool) []*Node {
	t := c.in.resolve(n.T)
	if t.K != KTuple {
		c.fail(n.Pos, "expected %d values but this is a single %s", len(names), c.in.str(t))
	}
	if len(t.E) != len(names) {
		c.fail(n.Pos, "expected %d values but there are %d", len(names), len(t.E))
	}
	v := c.temp(t)
	out := []*Node{c.decl(v, n)}
	for i, nm := range names {
		if nm == "_" {
			continue
		}
		x := &Node{Op: OTupleGet, A: []*Node{c.ref(v)}, J: i, T: t.E[i], Pos: pos[i]}
		nv := c.newVar(nm, pos[i], nil, x, mut)
		out = append(out, c.decl(nv, x))
	}
	return out
}

func (c *Checker) localFunc(s *SFunc) []*Node {
	f := s.F
	if len(f.TParams) > 0 {
		c.fail(f.Pos, "a function inside a function cannot have type parameters")
	}
	var ps []*Type
	for _, p := range f.Params {
		if p.Type == nil {
			c.fail(p.Pos, "the parameter '%s' needs a type (only top-level functions can leave it out)", p.Name)
		}
		ps = append(ps, c.typeX(p.Type, c.fc))
	}
	r := c.in.fresh()
	if f.Ret != nil {
		r = c.typeX(f.Ret, c.fc)
	}
	v := c.declare(f.Name, f.Pos, c.in.fn(ps, r), false)
	v.Local = f
	l := &ELambda{base: base{f.Pos}, Params: f.Params, Ret: f.Ret, Body: f.Body, Name: f.Name}
	n := c.lambda(l, v.T, r)
	v.T = n.T
	for _, x := range n.Fn.Captures {
		if x == v {
			v.Assigned = true // recursive: needs a box
		}
	}
	return one(c.decl(v, n))
}

// target resolves an assignment target. The returned statements must run
// first; the node may be read and written repeatedly.
func (c *Checker) target(x Expr) (pre []*Node, lv *Node, v *Var) {
	hold := func(n *Node) *Node {
		if n.Op == OVar || n.Op == OInt || n.Op == OText || n.Op == OBool {
			return n
		}
		t := c.temp(n.T)
		pre = append(pre, c.decl(t, n))
		return c.ref(t)
	}
	switch e := x.(type) {
	case *EName:
		v := c.lookupVar(e.Name)
		if v == nil {
			if s := c.lookupSym(e.Name); s != nil {
				if s.Kind != symGlobal {
					c.fail(e.Pos, "'%s' is not a variable and cannot be changed", e.Name)
				}
				v = c.globalVar(s, e.Pos)
			}
		}
		if v == nil {
			return nil, nil, nil
		}
		if !v.Mut {
			hint := "\ndeclare it with 'var' to make it changeable"
			if v.Name == "" || v.T == tError {
				hint = ""
			}
			c.fail(e.Pos, "'%s' was declared with 'let' and cannot be changed%s", e.Name, hint)
		}
		v.Assigned = true
		c.addInfo(e.Pos, len([]rune(e.Name)), "variable", e.Name, e.Name+": "+c.in.str(v.T), "", v.Pos)
		return nil, &Node{Op: OVar, V: v, T: v.T, Pos: e.Pos}, v
	case *EDot:
		obj := c.expr(e.X, nil)
		t := c.in.resolve(obj.T)
		if t.K == KAny {
			o := hold(obj)
			return pre, &Node{Op: OAnyAt, A: []*Node{o, c.coerce(&Node{Op: OText, S: e.Name, T: tText, Pos: e.NPos}, tAny, e.NPos)}, T: tAny, Pos: e.Pos}, nil
		}
		if t.K == KOpt {
			c.fail(e.Pos, "this value may be none, so its field cannot be changed\ncheck it first with 'if ... != none'")
		}
		if t.K != KRecord {
			c.fail(e.Pos, "%s has no field that can be changed", c.in.str(t))
		}
		for i, f := range c.fieldsOf(t) {
			if f.Name == e.Name {
				c.private(e.Name, t.D, e.NPos)
				c.addInfo(e.NPos, len([]rune(e.Name)), "field", e.Name, e.Name+": "+c.in.str(f.T), f.Decl.Doc, f.Decl.Pos)
				return pre, &Node{Op: OField, A: []*Node{hold(obj)}, J: i, T: f.T, Pos: e.Pos}, nil
			}
		}
		c.fail(e.NPos, "'%s' has no field '%s'%s", t.D.Name, e.Name, c.suggest(e.Name, c.fieldNames(t)))
	case *EIndex:
		obj := c.expr(e.X, nil)
		t := c.in.resolve(obj.T)
		o := hold(obj)
		switch t.K {
		case KList:
			i := hold(c.exprTo(e.I, tInt))
			return pre, &Node{Op: OListAt, A: []*Node{o, i}, T: t.E[0], Pos: e.Pos}, nil
		case KBytes:
			i := hold(c.exprTo(e.I, tInt))
			return pre, &Node{Op: OBytesAt, A: []*Node{o, i}, T: tInt, Pos: e.Pos}, nil
		case KMap:
			k := hold(c.exprTo(e.I, t.E[0]))
			c.keyable(t.E[0], e.Pos)
			c.wantHelper("hash", t.E[0], nil)
			c.wantHelper("eq", t.E[0], nil)
			c.wantHelper("str", t.E[0], nil)
			return pre, &Node{Op: OMapAt, A: []*Node{o, k}, T: t.E[1], Pos: e.Pos}, nil
		case KAny:
			k := hold(c.exprTo(e.I, tAny))
			return pre, &Node{Op: OAnyAt, A: []*Node{o, k}, T: tAny, Pos: e.Pos}, nil
		case KRecord:
			if f := c.findMethod(t, "get_at"); f != nil {
				i := hold(c.expr(e.I, nil))
				n := c.callMethod(o, f, []Arg{{X: &eNode{base{e.Pos}, i}, Pos: e.Pos}}, nil, e.Pos, nil)
				return pre, n, nil
			}
		case KText:
			c.fail(e.Pos, "a text cannot be changed in place\nuse .replace(...) or build a new text")
		}
		c.fail(e.Pos, "%s does not support [ ] assignment", c.in.str(t))
	}
	c.fail(x.P(), "this cannot be assigned to")
	return
}

// eNode wraps an already elaborated node as an expression.
type eNode struct {
	base
	N *Node
}

func (c *Checker) store(lv *Node, v *Var, x *Node, p Pos) *Node {
	if v != nil && v.IntLit && c.in.resolve(v.T).K == KInt {
		if xt := c.in.resolve(x.T); xt.K == KFloat {
			c.widen[v.Pos] = true
			c.rewiden = true
			return &Node{Op: SxBlock, T: tVoid, Pos: p}
		}
	}
	if (lv.Op == OCall || lv.Op == OSeq) && lv.D != nil && lv.D.Name == "get_at" {
		// obj[i] = x  ->  obj.set_at(i, x)
		o := lv.A[0]
		f := c.findMethod(o.T, "set_at")
		if f == nil {
			c.fail(p, "%s has no 'set_at' function, so [ ] cannot be assigned", c.in.str(o.T))
		}
		n := c.callMethod(o, f, []Arg{{X: &eNode{base{p}, lv.A[1]}, Pos: p}, {X: &eNode{base{p}, x}, Pos: p}}, nil, p, nil)
		return &Node{Op: SxExpr, A: []*Node{n}, T: tVoid, Pos: p}
	}
	if v != nil && c.in.resolve(x.T).K != KBad && !c.fits(x, v.T) {
		c.fail(p, "'%s' holds %s and cannot be given %s%s", v.Name, c.in.str(v.T), c.article(x.T), c.convHint(x.T, v.T))
	}
	return &Node{Op: SxSet, A: []*Node{lv, c.coerce(x, lv.T, p)}, T: tVoid, Pos: p}
}

func (c *Checker) assign(s *SAssign) []*Node {
	if t, ok := s.Target.(*ETuple); ok {
		return c.assignTuple(s, t)
	}
	op := s.Op[:len(s.Op)-1]
	if n, ok := s.Target.(*EName); ok && op == "" {
		// a new variable?
		if c.lookupVar(n.Name) == nil {
			sy := c.lookupSym(n.Name)
			isNew := sy == nil || sy.Mod == c.core || sy.Mod != c.fc.mod || sy.Kind != symGlobal
			if sy != nil && sy.Mod == c.fc.mod && sy.Kind == symGlobal && sy.Var == nil && c.isTop() {
				isNew = true
			}
			if isNew {
				if primNames[n.Name] != nil {
					c.fail(n.Pos, "'%s' is a built-in type and cannot be used as a variable name", n.Name)
				}
				var x *Node
				if ok := c.try(func() { x = c.expr(s.X, nil) }); !ok {
					x = &Node{Op: OBadX, T: tBad, Pos: n.Pos}
				}
				c.settle(x, n.Pos)
				v := c.newVar(n.Name, n.Pos, s.X, x, true)
				return one(c.decl(v, x))
			}
		}
	}
	pre, lv, v := c.target(s.Target)
	if lv == nil {
		n := s.Target.(*EName)
		c.fail(n.Pos, "'%s' does not exist yet%s", n.Name, c.suggest(n.Name, c.visible()))
	}
	var x *Node
	if op == "" {
		x = c.expr(s.X, lv.T)
	} else {
		cur := *lv
		x = c.arith(op, &cur, s.X, s.Pos)
	}
	c.killPath(c.pathKey(s.Target))
	st := c.store(lv, v, x, s.X.P())
	// x = value  narrows an optional variable
	if op == "" && v != nil {
		if vt := c.in.resolve(v.T); vt.K == KOpt && c.in.resolve(x.T).K != KOpt && x.Op != OOptNone {
			c.fc.narrow[c.pathKey(s.Target)] = vt.E[0]
		}
	}
	return append(pre, st)
}

func (c *Checker) assignTuple(s *SAssign, t *ETuple) []*Node {
	if s.Op != "=" {
		c.fail(s.Pos, "'%s' does not work with several names", s.Op)
	}
	x := c.expr(s.X, nil)
	xt := c.in.resolve(x.T)
	if xt.K != KTuple || len(xt.E) != len(t.Items) {
		c.fail(s.X.P(), "expected %d values but found %s", len(t.Items), c.in.str(xt))
	}
	tv := c.temp(xt)
	out := []*Node{c.decl(tv, x)}
	for i, it := range t.Items {
		get := &Node{Op: OTupleGet, A: []*Node{c.ref(tv)}, J: i, T: xt.E[i], Pos: it.P()}
		if n, ok := it.(*EName); ok {
			if n.Name == "_" {
				continue
			}
			sy := c.lookupSym(n.Name)
			if c.lookupVar(n.Name) == nil && (sy == nil || sy.Mod != c.fc.mod || sy.Kind != symGlobal || sy.Var == nil && c.isTop()) {
				v := c.newVar(n.Name, n.Pos, nil, get, true)
				out = append(out, c.decl(v, get))
				continue
			}
		}
		pre, lv, v := c.target(it)
		if lv == nil {
			c.fail(it.P(), "unknown name")
		}
		out = append(out, pre...)
		c.killPath(c.pathKey(it))
		out = append(out, c.store(lv, v, get, it.P()))
	}
	return out
}

// forLoop lowers all iteration forms. The variables are visible in body.
func (c *Checker) forLoop(p Pos, vars []string, vpos []Pos, it, step Expr, body func() []*Node) []*Node {
	at := func(i int) Pos {
		if i < len(vpos) {
			return vpos[i]
		}
		return p
	}
	c.push()
	defer c.pop()
	if call, ok := it.(*ECall); ok {
		if n, ok := call.Fn.(*EName); ok && n.Name == "range" && c.lookupVar("range") == nil && c.lookupSym("range") != nil && c.lookupSym("range").Mod == c.core {
			a := call.Args
			switch len(a) {
			case 1:
				it = &ERange{base{n.Pos}, &EInt{base{n.Pos}, 0}, a[0].X, true}
			case 2:
				it = &ERange{base{n.Pos}, a[0].X, a[1].X, true}
			case 3:
				it, step = &ERange{base{n.Pos}, a[0].X, a[1].X, true}, a[2].X
			}
		}
	}
	if r, ok := it.(*ERange); ok {
		if len(vars) != 1 {
			c.fail(at(1), "a range gives one value at a time")
		}
		n := &Node{Op: SxForRange, T: tVoid, Pos: p, Flag: r.Excl}
		n.A = []*Node{c.exprTo(r.A, tInt), c.exprTo(r.B, tInt)}
		if step != nil {
			n.A = append(n.A, c.exprTo(step, tInt))
		}
		n.V = c.declare(vars[0], at(0), tInt, true)
		n.Body = body()
		return one(n)
	}
	if step != nil {
		c.fail(step.P(), "'by' only works with a range such as 0..100")
	}
	x := c.expr(it, nil)
	t := c.in.resolve(x.T)
	if t.K == KAny {
		if len(vars) == 2 {
			t = c.in.mapT(tText, tAny)
		} else {
			t = c.in.list(tAny)
		}
		x = c.coerce(x, t, it.P())
	}
	bindTuple := func(et *Type, names []string, off int) (*Var, []*Node) {
		v := c.temp(et)
		var pre []*Node
		for i, nm := range names {
			if nm == "_" {
				continue
			}
			g := &Node{Op: OTupleGet, A: []*Node{c.ref(v)}, J: i, T: et.E[i], Pos: at(i + off)}
			w := c.declare(nm, at(i+off), et.E[i], true)
			pre = append(pre, c.decl(w, g))
		}
		return v, pre
	}
	switch t.K {
	case KList, KBytes:
		n := &Node{Op: SxForList, A: []*Node{x}, T: tVoid, Pos: p}
		et := tInt
		if t.K == KList {
			et = c.in.resolve(t.E[0])
		}
		var pre []*Node
		switch {
		case len(vars) == 1:
			n.V = c.declare(vars[0], at(0), et, true)
			if vars[0] == "_" {
				n.V = c.temp(et)
			}
		case et.K == KTuple && len(et.E) == len(vars):
			n.V, pre = bindTuple(et, vars, 0)
		case len(vars) == 2:
			n.V2 = c.declare(vars[0], at(0), tInt, true)
			n.V = c.declare(vars[1], at(1), et, true)
		case et.K == KTuple && len(et.E) == len(vars)-1:
			n.V2 = c.declare(vars[0], at(0), tInt, true)
			n.V, pre = bindTuple(et, vars[1:], 1)
		default:
			c.fail(at(len(vars)-1), "too many loop variables for %s", c.in.str(t))
		}
		n.Body = append(pre, body()...)
		return one(n)
	case KMap:
		n := &Node{Op: SxForMap, A: []*Node{x}, T: tVoid, Pos: p}
		n.V = c.declare(vars[0], at(0), t.E[0], true)
		if len(vars) == 2 {
			n.V2 = c.declare(vars[1], at(1), t.E[1], true)
		} else if len(vars) > 2 {
			c.fail(at(2), "a map gives a key and a value")
		}
		n.Body = body()
		return one(n)
	case KSet, KText:
		if len(vars) == 2 {
			n := &Node{Op: SxForList, A: []*Node{c.method(x, "to_list", nil, p)}, T: tVoid, Pos: p}
			et := tText
			if t.K == KSet {
				et = t.E[0]
			}
			n.V2 = c.declare(vars[0], at(0), tInt, true)
			n.V = c.declare(vars[1], at(1), et, true)
			n.Body = body()
			return one(n)
		}
		if len(vars) > 2 {
			c.fail(at(2), "too many loop variables")
		}
		n := &Node{Op: SxForMap, A: []*Node{x}, T: tVoid, Pos: p}
		et := t
		if t.K == KText {
			n.Op = SxForText
		} else {
			et = t.E[0]
		}
		n.V = c.declare(vars[0], at(0), et, true)
		n.Body = body()
		return one(n)
	case KRecord, KIface:
		if t.K == KIface || c.findMethod(t, "next") != nil {
			o := c.temp(t)
			out := one(c.decl(o, x))
			call := c.method(c.ref(o), "next", nil, p)
			rt := c.in.resolve(call.T)
			if rt.K != KOpt {
				c.fail(it.P(), "'next' must return an optional such as %s? to be used in a loop", c.in.str(rt))
			}
			tmp := c.temp(rt)
			loop := &Node{Op: SxRepeat, T: tVoid, Pos: p}
			loop.Body = []*Node{c.decl(tmp, call),
				{Op: SxIf, T: tVoid, Pos: p, A: []*Node{{Op: ONot, T: tBool, A: []*Node{{Op: OOptHas, T: tBool, A: []*Node{c.ref(tmp)}}}}}, Body: []*Node{{Op: SxBreak, T: tVoid, Pos: p}}}}
			val := &Node{Op: OOptGet, T: rt.E[0], A: []*Node{c.ref(tmp)}, Pos: p, Flag: true}
			et := c.in.resolve(rt.E[0])
			if len(vars) > 1 && et.K == KTuple && len(et.E) == len(vars) {
				v, pre := bindTuple(et, vars, 0)
				loop.Body = append(append(loop.Body, c.decl(v, val)), pre...)
			} else if len(vars) == 1 {
				v := c.declare(vars[0], at(0), rt.E[0], true)
				loop.Body = append(loop.Body, c.decl(v, val))
			} else {
				c.fail(at(1), "too many loop variables")
			}
			loop.Body = append(loop.Body, body()...)
			return append(out, loop)
		}
		if c.findMethod(t, "items") != nil {
			items := c.method(x, "items", nil, p)
			c.pop()
			defer c.push()
			return c.forLoop(p, vars, vpos, &eNode{base{it.P()}, items}, nil, body)
		}
	case KInt:
		c.fail(it.P(), "an int cannot be looped over\nwrite 'repeat n' or 'for i in 1..n'")
	case KOpt:
		c.fail(it.P(), "this value may be none; check it first with 'if ... != none'")
	case KBad:
		for i, nm := range vars {
			c.declare(nm, at(i), tBad, true)
		}
		body()
		return nil
	}
	c.fail(it.P(), "cannot loop over %s", c.in.str(t))
	return nil
}

func (c *Checker) article(t *Type) string {
	s := c.in.str(t)
	if s == "nothing" {
		return "nothing"
	}
	return fmt.Sprintf("a value of type %s", s)
}
