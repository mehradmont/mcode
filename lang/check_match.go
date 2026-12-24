package lang

import (
	"sort"
	"strings"
)

func (c *Checker) match(e *EMatch, w *Type, stmt bool) *Node {
	p := e.Pos
	subj := c.expr(e.X, nil)
	c.settle(subj, p)
	st := c.in.resolve(subj.T)
	if st.K == KVoid {
		c.fail(e.X.P(), "this has no value to match")
	}
	v := c.temp(subj.T)
	key := c.pathKey(e.X)
	n := &Node{Op: OMatchX, Pos: p, Body: one(c.decl(v, subj)), T: tVoid}
	if stmt {
		n.Op = SxMatch
	}
	covered := map[int]bool{}
	noneDone, full := false, false
	boolSeen := [2]bool{}
	var results []*Node
	if len(e.Arms) == 0 {
		c.fail(p, "'match' has no cases")
	}
	for _, a := range e.Arms {
		a := a
		if full {
			c.report(&Diag{Pos: a.Pos, Msg: "this case can never be reached", Warn: true})
		}
		arm := &Arm{}
		c.push()
		saved := c.fc.narrow
		c.fc.narrow = copyNarrow(saved)
		ok := c.try(func() {
			if !a.Else {
				var cond *Node
				always := false
				for _, pt := range a.Pats {
					s := c.ref(v)
					if noneDone && st.K == KOpt {
						if _, isB := pt.(*PVariant); isB {
							s = c.nd(OOptGet, st.E[0], p, s)
							s.Flag = true
						}
					}
					cn, binds := c.pattern(pt, s, len(a.Pats) > 1)
					if len(a.Pats) > 1 && len(binds) > 0 {
						c.fail(pt.P(), "several patterns in one case cannot bind names")
					}
					arm.Binds = binds
					if cn == nil {
						always = true
					} else if cond == nil {
						cond = cn
					} else {
						cond = c.nd(OOr, tBool, p, cond, cn)
					}
					if a.Guard == nil {
						c.cover(pt, st, covered, &noneDone, &boolSeen)
					}
					if pv, ok := pt.(*PVariant); ok && len(a.Pats) == 1 && key != "" && (st.K == KIface || st.K == KAny) {
						if nt := c.typeTest(pv, st); nt != nil {
							c.fc.narrow[key] = nt
						}
					}
				}
				if always {
					cond = nil
					if a.Guard == nil {
						full = true
					}
				}
				arm.Cond = cond
			} else {
				full = true
				if noneDone && key != "" && st.K == KOpt {
					c.fc.narrow[key] = st.E[0]
				}
			}
			if a.Guard != nil {
				arm.Guard = c.cond(a.Guard)
			}
			if stmt {
				arm.Body = c.block(a.Body)
			} else if a.X != nil {
				arm.X = c.expr(a.X, w)
				if c.in.resolve(arm.X.T).K == KVoid {
					c.fail(a.X.P(), "this case has no value")
				}
				results = append(results, arm.X)
			} else {
				arm.Body = c.block(a.Body)
				if !c.ends(arm.Body) {
					c.fail(a.Pos, "every case must give a value here\nwrite 'pattern -> value'")
				}
			}
		})
		c.fc.narrow = saved
		c.pop()
		if !ok {
			full = true
		}
		n.Arms = append(n.Arms, arm)
	}
	if !full {
		var miss []string
		switch st.K {
		case KChoice:
			for _, vr := range c.variantsOf(st) {
				if !covered[vr.Tag] {
					miss = append(miss, vr.Name)
				}
			}
			full = len(miss) == 0
		case KBool:
			if !boolSeen[0] {
				miss = append(miss, "false")
			}
			if !boolSeen[1] {
				miss = append(miss, "true")
			}
			full = len(miss) == 0
		case KOpt:
			it := c.in.resolve(st.E[0])
			if it.K == KChoice {
				for _, vr := range c.variantsOf(it) {
					if !covered[vr.Tag] {
						miss = append(miss, vr.Name)
					}
				}
			}
			if !noneDone {
				miss = append(miss, "none")
			}
			full = len(miss) == 0 && it.K == KChoice
		}
		if !full && (st.K == KChoice || !stmt) {
			sort.Strings(miss)
			h := ""
			if len(miss) > 0 {
				h = "\nmissing: " + strings.Join(miss, ", ")
			}
			c.fail(p, "this 'match' does not handle every case; add the missing ones or an 'else'%s", h)
		}
	}
	n.Flag = full
	if stmt {
		return n
	}
	t := w
	if t == nil || t.K == KVar || t.K == KVoid {
		t = nil
		for _, r := range results {
			if t == nil {
				t = r.T
				continue
			}
			j := c.join(t, r.T)
			if j == nil {
				c.fail(r.Pos, "the cases give different types: %s and %s", c.in.str(t), c.in.str(r.T))
			}
			t = j
		}
	}
	if t == nil {
		t = tVoid
	}
	for _, a := range n.Arms {
		if a.X != nil {
			a.X = c.coerce(a.X, t, a.X.Pos)
		}
	}
	n.T = t
	return n
}

func (c *Checker) cover(pt Pattern, st *Type, cov map[int]bool, none *bool, bs *[2]bool) {
	switch q := pt.(type) {
	case *PNone:
		*none = true
	case *PLit:
		if b, ok := q.X.(*EBool); ok {
			if b.V {
				bs[1] = true
			} else {
				bs[0] = true
			}
		}
	case *PVariant:
		if st.K == KOpt {
			st = c.in.resolve(st.E[0])
		}
		if st.K != KChoice {
			return
		}
		for _, s := range q.Subs {
			if !c.irrefutable(s) {
				return
			}
		}
		for _, v := range c.variantsOf(st) {
			if v.Name == q.Name {
				// sub patterns naming variants are refutable
				for i, s := range q.Subs {
					if pv, ok := s.(*PVariant); ok && i < len(v.Fields) {
						ft := c.in.resolve(v.Fields[i].T)
						if ft.K == KOpt {
							return
						}
						if ft.K == KChoice {
							for _, u := range c.variantsOf(ft) {
								if u.Name == pv.Name {
									return
								}
							}
						}
					}
				}
				cov[v.Tag] = true
			}
		}
	}
}

func (c *Checker) irrefutable(p Pattern) bool {
	switch q := p.(type) {
	case *PWild:
		return true
	case *PVariant:
		return !q.Has && q.Mod == ""
	}
	return false
}

// pattern returns the test for a pattern (nil when it always matches) and
// the declarations of the names it binds.
func (c *Checker) pattern(pt Pattern, s *Node, noBind bool) (*Node, []*Node) {
	t := c.in.resolve(s.T)
	p := pt.P()
	if t.K == KBad {
		return nil, nil
	}
	and := func(a, b *Node) *Node {
		if a == nil {
			return b
		}
		if b == nil {
			return a
		}
		return c.nd(OAnd, tBool, p, a, b)
	}
	// a non-none pattern on an optional looks inside
	if t.K == KOpt {
		switch q := pt.(type) {
		case *PWild:
			return nil, nil
		case *PNone:
			return c.nd(ONot, tBool, p, c.nd(OOptHas, tBool, p, s)), nil
		case *PVariant:
			it := c.in.resolve(t.E[0])
			isV := q.Has
			if it.K == KChoice {
				for _, v := range c.variantsOf(it) {
					if v.Name == q.Name {
						isV = true
					}
				}
			}
			if !isV {
				return nil, c.bind(q, s, noBind)
			}
		}
		g := c.nd(OOptGet, t.E[0], p, s)
		g.Flag = true
		cn, b := c.pattern(pt, g, noBind)
		return and(c.nd(OOptHas, tBool, p, s), cn), b
	}
	switch q := pt.(type) {
	case *PWild:
		return nil, nil
	case *PNone:
		if t.K == KAny {
			n := c.nd(OAnyIs, tBool, p, s)
			n.S = "none"
			return n, nil
		}
		c.fail(p, "%s is never none", c.in.str(t))
	case *PLit:
		return c.eq(s, c.expr(q.X, t), p), nil
	case *PRange:
		op := "<="
		if q.Excl {
			op = "<"
		}
		return and(c.compare(">=", s, c.expr(q.A, t), p), c.compare(op, s, c.expr(q.B, t), p)), nil
	case *PTuple:
		if t.K != KTuple || len(t.E) != len(q.Subs) {
			c.fail(p, "this pattern does not fit %s", c.in.str(t))
		}
		var cond *Node
		var binds []*Node
		for i, sp := range q.Subs {
			cn, b := c.pattern(sp, &Node{Op: OTupleGet, A: one(s), J: i, T: t.E[i], Pos: p}, noBind)
			cond = and(cond, cn)
			binds = append(binds, b...)
		}
		return cond, binds
	case *PVariant:
		if t.K == KChoice {
			for i, v := range c.variantsOf(t) {
				if v.Name != q.Name || q.Mod != "" && !strings.HasSuffix(q.Mod, t.D.Name) && c.fc.mod.uses[q.Mod] == nil {
					continue
				}
				c.addInfo(p, len([]rune(q.Name)), "variant", v.Name, t.D.Name+"."+v.Name, "", t.D.Variants[i].Pos)
				cond := &Node{Op: OTag, T: tBool, I: int64(i), A: one(s), Pos: p}
				if !q.Has {
					return cond, nil
				}
				if len(q.Subs) != len(v.Fields) {
					c.fail(p, "'%s' holds %d value(s) but the pattern has %d", v.Name, len(v.Fields), len(q.Subs))
				}
				var binds []*Node
				res := cond
				for j, sp := range q.Subs {
					f := &Node{Op: OPayload, A: one(s), I: int64(i), J: j, T: v.Fields[j].T, Pos: p}
					cn, b := c.pattern(sp, f, noBind)
					res = and(res, cn)
					binds = append(binds, b...)
				}
				return res, binds
			}
			if q.Has || q.Mod != "" || strings.ToUpper(q.Name[:1]) == q.Name[:1] && q.Name[0] < 128 {
				var names []string
				for _, v := range t.variants {
					names = append(names, v.Name)
				}
				c.fail(p, "'%s' has no case '%s'%s", t.D.Name, q.Name, c.suggest(q.Name, names))
			}
			return nil, c.bind(q, s, noBind)
		}
		if t.K == KIface || t.K == KAny {
			if nt := c.typeTest(q, t); nt != nil {
				var cn, val *Node
				if t.K == KAny {
					cn = c.nd(OAnyIs, tBool, p, s)
					cn.S = q.Name
					val = c.coerce(s, nt, p)
				} else {
					cn = &Node{Op: OIfaceIs, A: one(s), T: tBool, Pos: p, V: nil, Env: map[string]*Type{"t": nt}}
					c.checkIface(nt, t, p)
					c.wantHelper("vt", nt, t)
					val = c.nd(OIfaceGet, nt, p, s)
				}
				if len(q.Subs) > 1 {
					c.fail(p, "a type pattern binds one name: %s(x)", q.Name)
				}
				if len(q.Subs) == 1 {
					_, b := c.pattern(q.Subs[0], val, noBind)
					return cn, b
				}
				return cn, nil
			}
			if q.Has {
				c.fail(p, "'%s' is not a type that can be tested here", q.Name)
			}
		}
		if q.Has {
			c.fail(p, "'%s(...)' does not fit a value of type %s", q.Name, c.in.str(t))
		}
		if q.Mod != "" {
			return c.eq(s, c.expr(&EDot{base{p}, &EName{base{p}, q.Mod}, q.Name, false, p}, t), p), nil
		}
		// a known constant is compared; anything else is a new name
		if sy := c.fc.mod.syms[q.Name]; sy != nil && sy.Kind == symGlobal && c.lookupVar(q.Name) == nil {
			gv := c.globalVar(sy, p)
			if !gv.Mut {
				return c.eq(s, c.ref2(gv, p), p), nil
			}
		}
		return nil, c.bind(q, s, noBind)
	}
	c.fail(p, "unsupported pattern")
	return nil, nil
}

func (c *Checker) bind(q *PVariant, s *Node, noBind bool) []*Node {
	if noBind {
		c.fail(q.Pos, "'%s' is not a known case or constant", q.Name)
	}
	v := c.declare(q.Name, q.Pos, s.T, true)
	return one(c.decl(v, s))
}
