package lang

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// gen turns the checked program into C.
type gen struct {
	fails    map[*Inst]bool
	c        *Checker
	in       *interner
	types    strings.Builder // struct definitions
	late     strings.Builder // bodies of pointer types
	impl     strings.Builder // container functions
	protos   strings.Builder
	data     strings.Builder // globals, vtables
	helpers  strings.Builder
	body     strings.Builder
	names    map[*Type]string
	state    map[*Type]int
	lateQ    []*Type
	hdone    map[string]bool
	exts     map[string]bool
	fn       *Inst
	n        int
	clean    []cleanup
	loops    []int // cleanup depth at loop start
	ind      int
	globals  map[*Var]bool
	Warnings []string
}

type cleanup struct {
	try string
	fin []*Node
}

var preTypes = map[string]bool{"L_int": true, "L_float": true, "L_bool": true, "L_text": true, "L_any": true, "L_bytes": true,
	"M_text_any": true, "M_text_text": true, "O_int": true, "O_float": true, "O_bool": true, "O_text": true, "O_any": true}

// Generate produces the C source of the program.
func (c *Checker) Generate() string {
	g := &gen{c: c, in: c.in, names: map[*Type]string{}, state: map[*Type]int{}, hdone: map[string]bool{}, exts: map[string]bool{}, globals: map[*Var]bool{}}
	for _, in := range c.insts {
		if in.Decl != nil && in.Decl.Extern != "" {
			continue
		}
		g.function(in)
	}
	var m strings.Builder
	m.WriteString("int main(int argc, char **argv) {\n  mc_start(argc, argv);\n")
	for _, md := range c.order {
		if md.init != nil && len(md.init.Body) > 0 {
			fmt.Fprintf(&m, "  %s();\n", g.fname(md.init))
		}
	}
	if c.tests {
		m.WriteString("  static void (*fns[])(void) = {")
		for _, t := range c.TestFns {
			fmt.Fprintf(&m, "(void(*)(void))%s, ", g.fname(t))
		}
		m.WriteString("0};\n  static const char *names[] = {")
		for _, n := range c.TestNm {
			fmt.Fprintf(&m, "%s, ", cstr(n))
		}
		fmt.Fprintf(&m, "0};\n  return mc_run_tests(%d, fns, names);\n}\n", len(c.TestFns))
	} else {
		m.WriteString("  mc_finish();\n  return 0;\n}\n")
	}
	for len(g.lateQ) > 0 {
		t := g.lateQ[0]
		g.lateQ = g.lateQ[1:]
		g.lateType(t)
	}
	return "#include \"mcrt.h\"\n" + g.types.String() + g.late.String() + g.protos.String() + g.impl.String() + g.data.String() + g.helpers.String() + g.body.String() + m.String()
}

func cstr(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '"' || ch == '\\':
			b.WriteByte('\\')
			b.WriteByte(ch)
		case ch == '\n':
			b.WriteString("\\n")
		case ch == '?':
			b.WriteString("\\?")
		case ch < 32 || ch >= 127:
			fmt.Fprintf(&b, "\\%03o", ch)
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func (g *gen) lit(s string) string {
	return fmt.Sprintf("MC_T(%s,%d,%d)", cstr(s), len(s), utf8.RuneCountInString(s))
}

func isStd(s *Source) bool { return strings.HasPrefix(s.Path, "std:") }

func (g *gen) loc(p Pos) string {
	if p.File == nil || isStd(p.File) {
		return "\"\""
	}
	return cstr(fmt.Sprintf("%s:%d", filepath.Base(p.File.Name), p.Line))
}

// ------------------------------------------------------------------ types

func (g *gen) res(t *Type) *Type {
	t = g.in.resolve(t)
	if t.K == KVar || t.hasV {
		g.c.bindOpen(t)
		t = g.in.resolve(t)
	}
	return t
}

// tn is the mangled name of a type.
func (g *gen) tn(t *Type) string {
	t = g.res(t)
	if n := g.names[t]; n != "" {
		return n
	}
	n := ""
	sfx := func(e *Type) string {
		s := g.tn(e)
		if len(s) > 24 {
			return fmt.Sprintf("t%d", g.res(e).id)
		}
		return s
	}
	switch t.K {
	case KBad:
		n = "int"
	case KVoid:
		n = "unit"
	case KInt:
		n = "int"
	case KFloat:
		n = "float"
	case KBool:
		n = "bool"
	case KText:
		n = "text"
	case KBytes:
		n = "bytes"
	case KAny:
		n = "any"
	case KPtr:
		n = "ptr"
	case KError:
		n = "err"
	case KFunc:
		n = fmt.Sprintf("fn%d", t.id)
	case KIface:
		n = fmt.Sprintf("I%d_%s", t.id, cIdent(t.D.Name))
	case KList:
		n = "L_" + sfx(t.E[0])
	case KMap:
		n = "M_" + sfx(t.E[0]) + "_" + sfx(t.E[1])
	case KSet:
		n = "S_" + sfx(t.E[0])
	case KOpt:
		n = "O_" + sfx(t.E[0])
	case KTuple:
		n = fmt.Sprintf("T%d", t.id)
	case KRecord:
		n = fmt.Sprintf("R%d_%s", t.id, cIdent(t.D.Name))
	case KChoice:
		n = fmt.Sprintf("C%d_%s", t.id, cIdent(t.D.Name))
	}
	g.names[t] = n
	return n
}

func (g *gen) refOpt(t *Type) bool { return g.res(t.E[0]).isRefT(g) }

func (t *Type) isRefT(g *gen) bool {
	if t.K == KChoice {
		g.c.variantsOf(t)
	}
	return t.isRef()
}

// ct is the C type of a value.
func (g *gen) ct(t *Type) string {
	t = g.res(t)
	switch t.K {
	case KBad, KInt:
		return "i64"
	case KVoid:
		return "mc_unit"
	case KFloat:
		return "f64"
	case KBool:
		return "bool"
	case KText:
		return "mc_text"
	case KBytes:
		return "mc_bytes*"
	case KAny:
		return "mc_any"
	case KPtr:
		return "void*"
	case KError:
		return "mc_error*"
	case KFunc:
		return "mc_fn"
	case KIface:
		return "mc_iface"
	}
	g.declare(t)
	switch t.K {
	case KList, KMap, KSet, KRecord:
		return g.tn(t) + "*"
	case KChoice:
		if t.enum {
			return "i32"
		}
		return g.tn(t) + "*"
	case KOpt:
		if g.refOpt(t) {
			return g.ct(t.E[0])
		}
	}
	return g.tn(t)
}

func (g *gen) atomic(t *Type) bool {
	t = g.res(t)
	switch t.K {
	case KInt, KFloat, KBool, KVoid, KBad:
		return true
	case KChoice:
		g.c.variantsOf(t)
		return t.enum
	case KTuple:
		for _, e := range t.E {
			if !g.atomic(e) {
				return false
			}
		}
		return true
	case KOpt:
		return g.atomic(t.E[0])
	}
	return false
}

func (g *gen) alloc(atomic bool) string {
	if atomic {
		return "mc_alloc_atomic"
	}
	return "mc_alloc"
}

func (g *gen) declare(t *Type) {
	if g.state[t] != 0 {
		return
	}
	g.state[t] = 1
	n := g.tn(t)
	switch t.K {
	case KOpt:
		if g.refOpt(t) {
			g.ct(t.E[0])
			return
		}
		e := g.ct(t.E[0])
		if !preTypes[n] {
			fmt.Fprintf(&g.types, "typedef struct { bool has; %s v; } %s;\n", e, n)
		}
	case KTuple:
		var f strings.Builder
		for i, e := range t.E {
			fmt.Fprintf(&f, "%s f%d; ", g.ct(e), i)
		}
		fmt.Fprintf(&g.types, "typedef struct { %s} %s;\n", f.String(), n)
	case KChoice:
		g.c.variantsOf(t)
		if t.enum {
			return
		}
		fmt.Fprintf(&g.types, "typedef struct %s %s;\n", n, n)
		g.lateQ = append(g.lateQ, t)
	case KList, KMap, KSet, KRecord:
		if !preTypes[n] {
			fmt.Fprintf(&g.types, "typedef struct %s %s;\n", n, n)
			g.lateQ = append(g.lateQ, t)
		}
	}
}

func (g *gen) lateType(t *Type) {
	n := g.tn(t)
	switch t.K {
	case KRecord:
		var f strings.Builder
		for _, x := range g.c.fieldsOf(t) {
			fmt.Fprintf(&f, "  %s f_%s;\n", g.ct(x.T), cIdent(x.Name))
		}
		if len(g.c.fieldsOf(t)) == 0 {
			f.WriteString("  i64 unused;\n")
		}
		fmt.Fprintf(&g.late, "struct %s {\n%s};\n", n, f.String())
	case KChoice:
		var f strings.Builder
		for _, v := range t.variants {
			if len(v.Fields) == 0 {
				continue
			}
			f.WriteString("    struct { ")
			for j, x := range v.Fields {
				fmt.Fprintf(&f, "%s f%d; ", g.ct(x.T), j)
			}
			fmt.Fprintf(&f, "} v%d;\n", v.Tag)
		}
		fmt.Fprintf(&g.late, "struct %s {\n  i64 tag;\n  union {\n%s  };\n};\n", n, f.String())
	case KList:
		e := g.ct(t.E[0])
		fmt.Fprintf(&g.late, "MC_LIST_DECL(%s,%s)\n", n, e)
		fmt.Fprintf(&g.impl, "MC_LIST_IMPL(%s,%s,%s)\n", n, e, g.alloc(g.atomic(t.E[0])))
	case KMap, KSet:
		k, v := g.ct(t.E[0]), "mc_unit"
		at := g.atomic(t.E[0])
		if t.K == KMap {
			v = g.ct(t.E[1])
			at = at && g.atomic(t.E[1])
		}
		fmt.Fprintf(&g.late, "MC_MAP_DECL(%s,%s,%s)\n", n, k, v)
		fmt.Fprintf(&g.impl, "MC_MAP_IMPL(%s,%s,%s,%s,%s,%s)\n", n, k, v, g.alloc(at), g.hash(t.E[0]), g.eqf(t.E[0]))
	}
}

// ------------------------------------------------------------------ helper functions

func (g *gen) helper(kind string, t *Type, sig func(name string) string, body func(name string) string) string {
	name := kind + "_" + g.tn(t)
	if g.hdone[name] {
		return name
	}
	g.hdone[name] = true
	s := sig(name)
	b := body(name)
	fmt.Fprintf(&g.protos, "%s;\n", s)
	fmt.Fprintf(&g.helpers, "%s {\n%s}\n", s, b)
	return name
}

func (g *gen) hash(t *Type) string {
	t = g.res(t)
	switch t.K {
	case KInt, KBool, KBad:
		return "mc_hash_int"
	case KFloat:
		return "mc_hash_float"
	case KText:
		return "mc_hash_text"
	case KChoice:
		g.c.variantsOf(t)
		if t.enum {
			return "mc_hash_int"
		}
	}
	ct := g.ct(t)
	return g.helper("hash", t, func(n string) string { return fmt.Sprintf("static u64 %s(%s a)", n, ct) }, func(string) string {
		var b strings.Builder
		if in := g.c.methodInst(t, "hash"); in != nil {
			fmt.Fprintf(&b, "  return mc_hash_int(%s(a));\n", g.fname(in))
			return b.String()
		}
		b.WriteString("  u64 h = 7;\n")
		mix := func(x string, ft *Type) string { return fmt.Sprintf("h = mc_mix(h ^ %s(%s)) + 0x9e37;", g.hash(ft), x) }
		switch t.K {
		case KTuple:
			for i, e := range t.E {
				fmt.Fprintf(&b, "  %s\n", mix(fmt.Sprintf("a.f%d", i), e))
			}
		case KRecord:
			for _, f := range g.c.fieldsOf(t) {
				fmt.Fprintf(&b, "  %s\n", mix("a->f_"+cIdent(f.Name), f.T))
			}
		case KChoice:
			b.WriteString("  h = mc_mix(a->tag);\n")
			for _, v := range t.variants {
				if len(v.Fields) > 0 {
					fmt.Fprintf(&b, "  if (a->tag == %d) {", v.Tag)
					for j, f := range v.Fields {
						fmt.Fprintf(&b, " %s", mix(fmt.Sprintf("a->v%d.f%d", v.Tag, j), f.T))
					}
					b.WriteString(" }\n")
				}
			}
		case KOpt:
			fmt.Fprintf(&b, "  if (%s) { %s }\n", g.has(t, "a"), mix(g.get(t, "a"), t.E[0]))
		case KList:
			fmt.Fprintf(&b, "  for (i64 i = 0; i < a->len; i++) { %s }\n", mix("a->data[i]", t.E[0]))
		}
		b.WriteString("  return h;\n")
		return b.String()
	})
}

func (g *gen) has(t *Type, x string) string {
	if g.refOpt(t) {
		return "(" + x + " != NULL)"
	}
	return "(" + x + ").has"
}

func (g *gen) get(t *Type, x string) string {
	if g.refOpt(t) {
		return x
	}
	return "(" + x + ").v"
}

func (g *gen) eqf(t *Type) string {
	t = g.res(t)
	switch t.K {
	case KText:
		return "mc_text_eq"
	case KAny:
		return "mc_any_eq"
	case KBytes:
		return "mc_bytes_eq"
	}
	ct := g.ct(t)
	return g.helper("eq", t, func(n string) string { return fmt.Sprintf("static bool %s(%s a, %s b)", n, ct, ct) }, func(string) string {
		var b strings.Builder
		if in := g.c.methodInst(t, "equals"); in != nil {
			return fmt.Sprintf("  return a == b || %s(a, b);\n", g.fname(in))
		}
		ne := func(x, y string, ft *Type) string {
			return fmt.Sprintf("if (!%s(%s, %s)) return false;", g.eqf(ft), x, y)
		}
		switch t.K {
		case KTuple:
			for i, e := range t.E {
				fmt.Fprintf(&b, "  %s\n", ne(fmt.Sprintf("a.f%d", i), fmt.Sprintf("b.f%d", i), e))
			}
		case KRecord:
			b.WriteString("  if (a == b) return true;\n")
			for _, f := range g.c.fieldsOf(t) {
				if k := g.res(f.T).K; k == KFunc {
					continue
				}
				n := cIdent(f.Name)
				fmt.Fprintf(&b, "  %s\n", ne("a->f_"+n, "b->f_"+n, f.T))
			}
		case KChoice:
			if t.enum {
				return "  return a == b;\n"
			}
			b.WriteString("  if (a == b) return true;\n  if (a->tag != b->tag) return false;\n")
			for _, v := range t.variants {
				if len(v.Fields) > 0 {
					fmt.Fprintf(&b, "  if (a->tag == %d) {", v.Tag)
					for j, f := range v.Fields {
						fmt.Fprintf(&b, " %s", ne(fmt.Sprintf("a->v%d.f%d", v.Tag, j), fmt.Sprintf("b->v%d.f%d", v.Tag, j), f.T))
					}
					b.WriteString(" }\n")
				}
			}
		case KOpt:
			fmt.Fprintf(&b, "  if (%s != %s) return false;\n  if (%s) { %s }\n", g.has(t, "a"), g.has(t, "b"), g.has(t, "a"), ne(g.get(t, "a"), g.get(t, "b"), t.E[0]))
		case KList:
			fmt.Fprintf(&b, "  if (a == b) return true;\n  if (a->len != b->len) return false;\n  for (i64 i = 0; i < a->len; i++) { %s }\n", ne("a->data[i]", "b->data[i]", t.E[0]))
		case KMap, KSet:
			n := g.tn(t)
			fmt.Fprintf(&b, "  if (a == b) return true;\n  if (a->len != b->len) return false;\n  for (i64 i = 0; i < a->n; i++) if (a->e[i].h) { i64 j = %s_find(b, a->e[i].k); if (j < 0) return false;", n)
			if t.K == KMap {
				b.WriteString(" " + ne("a->e[i].v", "b->e[j].v", t.E[1]))
			}
			b.WriteString(" }\n")
		case KIface:
			return "  return a.self == b.self;\n"
		case KFunc:
			return "  return a.fn == b.fn && a.env == b.env;\n"
		case KError:
			return "  return a == b || mc_text_eq(a->message, b->message);\n"
		default:
			return "  return a == b;\n"
		}
		b.WriteString("  return true;\n")
		return b.String()
	})
}

func (g *gen) cmpf(t *Type) string {
	t = g.res(t)
	if t.K == KText {
		return "mc_text_cmp"
	}
	ct := g.ct(t)
	return g.helper("cmp", t, func(n string) string { return fmt.Sprintf("static int %s(%s a, %s b)", n, ct, ct) }, func(string) string {
		var b strings.Builder
		if in := g.c.methodInst(t, "compare"); in != nil {
			return fmt.Sprintf("  i64 r = %s(a, b); return r < 0 ? -1 : r > 0;\n", g.fname(in))
		}
		switch t.K {
		case KTuple:
			b.WriteString("  int r;\n")
			for i, e := range t.E {
				fmt.Fprintf(&b, "  if ((r = %s(a.f%d, b.f%d)) != 0) return r;\n", g.cmpf(e), i, i)
			}
			b.WriteString("  return 0;\n")
		case KList:
			fmt.Fprintf(&b, "  for (i64 i = 0; i < a->len && i < b->len; i++) { int r = %s(a->data[i], b->data[i]); if (r) return r; }\n  return a->len < b->len ? -1 : a->len > b->len;\n", g.cmpf(t.E[0]))
		case KAny:
			b.WriteString("  return mc_any_cmp(a, b, NULL);\n")
		default:
			b.WriteString("  return a < b ? -1 : a > b;\n")
		}
		return b.String()
	})
}

// str converts a value to text; repr is used inside collections.
func (g *gen) str(t *Type, x string, repr bool) string {
	t = g.res(t)
	switch t.K {
	case KText:
		if repr {
			return "mc_quote(" + x + ")"
		}
		return x
	case KInt, KBad:
		return "mc_str_int(" + x + ")"
	case KFloat:
		return "mc_str_float(" + x + ")"
	case KBool:
		return "mc_str_bool(" + x + ")"
	case KBytes:
		return "mc_str_bytes(" + x + ")"
	case KPtr:
		return "mc_str_ptr(" + x + ")"
	case KError:
		return "mc_str_error(" + x + ")"
	case KVoid:
		return "((void)(" + x + "), MC_LIT(\"none\"))"
	case KFunc:
		return "((void)(" + x + "), MC_LIT(\"function\"))"
	case KAny:
		if repr {
			return "mc_repr_any(" + x + ")"
		}
		return "mc_str_any(" + x + ")"
	case KIface:
		return "({ mc_iface i_ = " + x + "; ((mc_text(*)(void*))i_.vt[1])(i_.self); })"
	case KOpt:
		if !repr && g.res(t.E[0]).K == KText {
			return "({ O_text o_ = " + x + "; o_.has ? o_.v : MC_LIT(\"none\"); })"
		}
	}
	return g.strf(t) + "(" + x + ")"
}

func (g *gen) strf(t *Type) string {
	t = g.res(t)
	ct := g.ct(t)
	return g.helper("str", t, func(n string) string { return fmt.Sprintf("static mc_text %s(%s a)", n, ct) }, func(string) string {
		var b strings.Builder
		if in := g.c.methodInst(t, "to_text"); in != nil {
			return fmt.Sprintf("  return %s(a);\n", g.fname(in))
		}
		add := func(x string, e *Type) string { return "mc_buf_add(&b, " + g.str(e, x, true) + ");" }
		raw := func(s string) string { return fmt.Sprintf("mc_buf_raw(&b, %s, %d);", cstr(s), len(s)) }
		switch t.K {
		case KTuple:
			b.WriteString("  mc_buf b = {0}; mc_buf_ch(&b, '(');\n")
			for i, e := range t.E {
				if i > 0 {
					fmt.Fprintf(&b, "  %s\n", raw(", "))
				}
				fmt.Fprintf(&b, "  %s\n", add(fmt.Sprintf("a.f%d", i), e))
			}
			b.WriteString("  mc_buf_ch(&b, ')'); return mc_buf_done(&b);\n")
		case KOpt:
			fmt.Fprintf(&b, "  if (!%s) return MC_LIT(\"none\");\n  return %s;\n", g.has(t, "a"), g.str(t.E[0], g.get(t, "a"), true))
		case KList:
			fmt.Fprintf(&b, "  if (mc_depth > 30) return MC_LIT(\"[...]\");\n  mc_depth++; mc_buf b = {0}; mc_buf_ch(&b, '[');\n  for (i64 i = 0; i < a->len; i++) { if (i) %s %s }\n  mc_buf_ch(&b, ']'); mc_depth--; return mc_buf_done(&b);\n", raw(", "), add("a->data[i]", t.E[0]))
		case KMap, KSet:
			v := ""
			if t.K == KMap {
				v = raw(": ") + " " + add("a->e[i].v", t.E[1])
			}
			fmt.Fprintf(&b, "  if (mc_depth > 30) return MC_LIT(\"{...}\");\n  mc_depth++; mc_buf b = {0}; bool f = false; mc_buf_ch(&b, '{');\n  for (i64 i = 0; i < a->n; i++) if (a->e[i].h) { if (f) %s f = true; %s %s }\n  mc_buf_ch(&b, '}'); mc_depth--; return mc_buf_done(&b);\n", raw(", "), add("a->e[i].k", t.E[0]), v)
		case KRecord:
			fmt.Fprintf(&b, "  if (mc_depth > 5) return %s;\n  mc_depth++; mc_buf b = {0}; %s\n", g.lit(t.D.Name+"(...)"), raw(t.D.Name+"("))
			for i, f := range g.c.fieldsOf(t) {
				p := f.Name + ": "
				if i > 0 {
					p = ", " + p
				}
				fmt.Fprintf(&b, "  %s %s\n", raw(p), add("a->f_"+cIdent(f.Name), f.T))
			}
			b.WriteString("  mc_buf_ch(&b, ')'); mc_depth--; return mc_buf_done(&b);\n")
		case KChoice:
			tag := "a"
			if !t.enum {
				tag = "a->tag"
			}
			fmt.Fprintf(&b, "  switch (%s) {\n", tag)
			for _, v := range t.variants {
				if len(v.Fields) == 0 {
					fmt.Fprintf(&b, "  case %d: return %s;\n", v.Tag, g.lit(v.Name))
					continue
				}
				fmt.Fprintf(&b, "  case %d: { if (mc_depth > 30) return %s; mc_depth++; mc_buf b = {0}; %s\n", v.Tag, g.lit(v.Name+"(...)"), raw(v.Name+"("))
				for j, f := range v.Fields {
					if j > 0 {
						fmt.Fprintf(&b, "    %s\n", raw(", "))
					}
					fmt.Fprintf(&b, "    %s\n", add(fmt.Sprintf("a->v%d.f%d", v.Tag, j), f.T))
				}
				b.WriteString("    mc_buf_ch(&b, ')'); mc_depth--; return mc_buf_done(&b); }\n")
			}
			b.WriteString("  }\n  return MC_LIT(\"?\");\n")
		default:
			b.WriteString("  return MC_LIT(\"?\");\n")
		}
		return b.String()
	})
}

func (g *gen) toAny(t *Type, x string) string {
	t = g.res(t)
	switch t.K {
	case KVoid:
		return "mc_any_none()"
	case KInt, KBad:
		return "mc_any_int(" + x + ")"
	case KFloat:
		return "mc_any_float(" + x + ")"
	case KBool:
		return "mc_any_bool(" + x + ")"
	case KText:
		return "mc_any_text(" + x + ")"
	case KBytes:
		return "mc_any_bytes(" + x + ")"
	case KAny:
		return x
	case KError:
		return "mc_any_text((" + x + ")->message)"
	}
	if t.K == KList && g.res(t.E[0]).K == KAny {
		return "mc_any_list(" + x + ")"
	}
	if t.K == KMap && g.res(t.E[0]).K == KText && g.res(t.E[1]).K == KAny {
		return "mc_any_map(" + x + ")"
	}
	if t.K == KRecord && t.D.Name == "Html" && t.D.Mod != nil && t.D.Mod.Std && t.D.Mod.Name == "html" {
		return "mc_any_html((" + x + ")->f_code)"
	}
	ct := g.ct(t)
	f := g.helper("any", t, func(n string) string { return fmt.Sprintf("static mc_any %s(%s a)", n, ct) }, func(string) string {
		var b strings.Builder
		key := func(s string) string { return g.lit(s) }
		switch t.K {
		case KOpt:
			fmt.Fprintf(&b, "  if (!%s) return mc_any_none();\n  return %s;\n", g.has(t, "a"), g.toAny(t.E[0], g.get(t, "a")))
		case KList:
			fmt.Fprintf(&b, "  L_any *l = L_any_new(a->len); for (i64 i = 0; i < a->len; i++) L_any_add(l, %s);\n  return mc_any_list(l);\n", g.toAny(t.E[0], "a->data[i]"))
		case KSet:
			fmt.Fprintf(&b, "  L_any *l = L_any_new(a->len); for (i64 i = 0; i < a->n; i++) if (a->e[i].h) L_any_add(l, %s);\n  return mc_any_list(l);\n", g.toAny(t.E[0], "a->e[i].k"))
		case KMap:
			fmt.Fprintf(&b, "  M_text_any *m = M_text_any_new(a->len); for (i64 i = 0; i < a->n; i++) if (a->e[i].h) M_text_any_put(m, %s, %s);\n  return mc_any_map(m);\n", g.str(t.E[0], "a->e[i].k", false), g.toAny(t.E[1], "a->e[i].v"))
		case KTuple:
			fmt.Fprintf(&b, "  L_any *l = L_any_new(%d);\n", len(t.E))
			for i, e := range t.E {
				fmt.Fprintf(&b, "  L_any_add(l, %s);\n", g.toAny(e, fmt.Sprintf("a.f%d", i)))
			}
			b.WriteString("  return mc_any_list(l);\n")
		case KRecord:
			fs := g.c.fieldsOf(t)
			fmt.Fprintf(&b, "  M_text_any *m = M_text_any_new(%d);\n", len(fs))
			for _, f := range fs {
				if g.c.anyable(f.T) && !strings.HasPrefix(f.Name, "_") {
					fmt.Fprintf(&b, "  M_text_any_put(m, %s, %s);\n", key(f.Name), g.toAny(f.T, "a->f_"+cIdent(f.Name)))
				}
			}
			b.WriteString("  return mc_any_map(m);\n")
		case KChoice:
			if t.enum {
				fmt.Fprintf(&b, "  return mc_any_text(%s);\n", g.str(t, "a", false))
				break
			}
			b.WriteString("  M_text_any *m = M_text_any_new(4);\n  switch (a->tag) {\n")
			for _, v := range t.variants {
				if len(v.Fields) == 0 {
					fmt.Fprintf(&b, "  case %d: return mc_any_text(%s);\n", v.Tag, g.lit(v.Name))
					continue
				}
				fmt.Fprintf(&b, "  case %d: M_text_any_put(m, %s, mc_any_text(%s));", v.Tag, key("case"), g.lit(v.Name))
				for j, f := range v.Fields {
					fmt.Fprintf(&b, " M_text_any_put(m, %s, %s);", key(strings.TrimPrefix(f.Name, "_")), g.toAny(f.T, fmt.Sprintf("a->v%d.f%d", v.Tag, j)))
				}
				b.WriteString(" break;\n")
			}
			b.WriteString("  }\n  return mc_any_map(m);\n")
		default:
			b.WriteString("  return mc_any_none();\n")
		}
		return b.String()
	})
	return f + "(" + x + ")"
}

func (g *gen) fromAny(t *Type, x, ctx, loc string) string {
	t = g.res(t)
	switch t.K {
	case KInt, KBad:
		return "mc_from_int(" + x + ", " + ctx + ", " + loc + ")"
	case KFloat:
		return "mc_from_float(" + x + ", " + ctx + ", " + loc + ")"
	case KBool:
		return "mc_from_bool(" + x + ", " + ctx + ", " + loc + ")"
	case KText:
		return "mc_from_text(" + x + ", " + ctx + ", " + loc + ")"
	case KBytes:
		return "mc_from_bytes(" + x + ", " + ctx + ", " + loc + ")"
	case KAny:
		return x
	}
	ct := g.ct(t)
	f := g.helper("from", t, func(n string) string {
		return fmt.Sprintf("static %s %s(mc_any a, const char *ctx, const char *loc)", ct, n)
	}, func(string) string {
		var b strings.Builder
		n := g.tn(t)
		switch t.K {
		case KOpt:
			fmt.Fprintf(&b, "  if (a.tag == MC_NONE) return %s;\n  return %s;\n", g.none(t), g.some(t, g.fromAny(t.E[0], "a", "ctx", "loc")))
		case KList:
			if g.res(t.E[0]).K == KAny {
				b.WriteString("  if (a.tag == MC_LIST) return (L_any*)a.p;\n  mc_any_bad(a, \"list\", ctx, loc);\n")
				break
			}
			fmt.Fprintf(&b, "  if (a.tag != MC_LIST) mc_any_bad(a, \"list\", ctx, loc);\n  L_any *s = a.p; %s *l = %s_new(s->len); for (i64 i = 0; i < s->len; i++) %s_add(l, %s);\n  return l;\n", n, n, n, g.fromAny(t.E[0], "s->data[i]", "ctx", "loc"))
		case KSet:
			fmt.Fprintf(&b, "  if (a.tag != MC_LIST) mc_any_bad(a, \"list\", ctx, loc);\n  L_any *s = a.p; %s *l = %s_new(s->len); for (i64 i = 0; i < s->len; i++) %s_put(l, %s, 0);\n  return l;\n", n, n, n, g.fromAny(t.E[0], "s->data[i]", "ctx", "loc"))
		case KMap:
			k := g.res(t.E[0])
			if k.K == KText && g.res(t.E[1]).K == KAny {
				b.WriteString("  if (a.tag == MC_MAP) return (M_text_any*)a.p;\n  mc_any_bad(a, \"map\", ctx, loc);\n")
				break
			}
			kx := "s->e[i].k"
			switch k.K {
			case KInt:
				kx = "mc_t2i(s->e[i].k, loc)"
			case KFloat:
				kx = "mc_t2f(s->e[i].k, loc)"
			case KBool:
				kx = "mc_t2b(s->e[i].k, loc)"
			case KText:
			default:
				kx = g.fromAny(k, "mc_any_text(s->e[i].k)", "ctx", "loc")
			}
			fmt.Fprintf(&b, "  if (a.tag != MC_MAP) mc_any_bad(a, \"map\", ctx, loc);\n  M_text_any *s = a.p; %s *l = %s_new(s->len); for (i64 i = 0; i < s->n; i++) if (s->e[i].h) %s_put(l, %s, %s);\n  return l;\n", n, n, n, kx, g.fromAny(t.E[1], "s->e[i].v", "ctx", "loc"))
		case KTuple:
			fmt.Fprintf(&b, "  if (a.tag != MC_LIST) mc_any_bad(a, \"list\", ctx, loc);\n  L_any *s = a.p; if (s->len != %d) mc_fail_kind(\"type\", loc, \"expected %d values but found %%lld\", s->len);\n  %s r;\n", len(t.E), len(t.E), n)
			for i, e := range t.E {
				fmt.Fprintf(&b, "  r.f%d = %s;\n", i, g.fromAny(e, fmt.Sprintf("s->data[%d]", i), "ctx", "loc"))
			}
			b.WriteString("  return r;\n")
		case KRecord:
			fmt.Fprintf(&b, "  %s *r = MC_NEW(%s); mc_any f;\n", n, n)
			for _, f := range g.c.fieldsOf(t) {
				fn := "r->f_" + cIdent(f.Name)
				els := fmt.Sprintf("mc_fail_kind(\"data\", loc, %s);", cstr(fmt.Sprintf("'%s' is missing the field '%s'", t.D.Name, f.Name)))
				if f.Decl.Def != nil {
					els = fmt.Sprintf("%s = %s();", fn, g.fname(f.Def))
				} else if g.res(f.T).K == KOpt {
					els = fmt.Sprintf("%s = %s;", fn, g.none(g.res(f.T)))
				}
				if !g.c.anyable(f.T) {
					fmt.Fprintf(&b, "  %s\n", els)
					continue
				}
				fmt.Fprintf(&b, "  if (mc_any_field(a, %s, &f, ctx, loc)) %s = %s; else %s\n", cstr(f.Name), fn, g.fromAny(f.T, "f", cstr(f.Name), "loc"), els)
			}
			if in := g.c.methodInst(t, "init"); in != nil {
				fmt.Fprintf(&b, "  %s(r);\n", g.fname(in))
			}
			b.WriteString("  return r;\n")
		case KChoice:
			b.WriteString("  mc_text nm; if (a.tag == MC_TEXT) nm = a.t; else { mc_any f; if (!mc_any_field(a, \"case\", &f, ctx, loc)) mc_any_bad(a, \"a choice\", ctx, loc); nm = mc_from_text(f, ctx, loc); }\n")
			for _, v := range t.variants {
				fmt.Fprintf(&b, "  if (mc_text_eq(nm, %s)) {", g.lit(v.Name))
				if len(v.Fields) == 0 {
					fmt.Fprintf(&b, " return %s; }\n", g.variant(t, v.Tag, nil))
					continue
				}
				fmt.Fprintf(&b, " %s *r = MC_NEW(%s); r->tag = %d; mc_any f = mc_any_none();", n, n, v.Tag)
				for j, f := range v.Fields {
					nm := strings.TrimPrefix(f.Name, "_")
					fmt.Fprintf(&b, " f = mc_any_none(); mc_any_field(a, %s, &f, ctx, loc); r->v%d.f%d = %s;", cstr(nm), v.Tag, j, g.fromAny(f.T, "f", cstr(nm), "loc"))
				}
				b.WriteString(" return r; }\n")
			}
			fmt.Fprintf(&b, "  mc_fail_kind(\"type\", loc, \"'%%.*s' is not a case of %s\", nm.n, nm.p);\n", t.D.Name)
		default:
			b.WriteString("  mc_any_bad(a, \"another type\", ctx, loc);\n")
		}
		return b.String()
	})
	return f + "(" + x + ", " + ctx + ", " + loc + ")"
}

func (g *gen) none(t *Type) string {
	t = g.res(t)
	if g.refOpt(t) {
		return "NULL"
	}
	return "(" + g.ct(t) + "){0}"
}

func (g *gen) some(t *Type, x string) string {
	t = g.res(t)
	if g.refOpt(t) {
		return x
	}
	return "(" + g.ct(t) + "){true, " + x + "}"
}

func (g *gen) variant(t *Type, tag int, args []string) string {
	if t.enum {
		return fmt.Sprint(tag)
	}
	n := g.tn(t)
	g.ct(t)
	if len(args) == 0 {
		k := fmt.Sprintf("k%d_%s", tag, n)
		if !g.hdone[k] {
			g.hdone[k] = true
			fmt.Fprintf(&g.data, "static const struct { i64 tag; i64 pad[4]; } %s = {%d};\n", k, tag)
		}
		return "((" + n + "*)&" + k + ")"
	}
	s := fmt.Sprintf("({ %s *r_ = MC_NEW(%s); r_->tag = %d;", n, n, tag)
	for i, a := range args {
		s += fmt.Sprintf(" r_->v%d.f%d = %s;", tag, i, a)
	}
	return s + " r_; })"
}

func (g *gen) typeID(t *Type) string {
	k := "ti_" + g.tn(t)
	if !g.hdone[k] {
		g.hdone[k] = true
		fmt.Fprintf(&g.protos, "static const char %s[] = %s;\n", k, cstr(t.D.Name))
	}
	return k
}

func (g *gen) vtable(t, it *Type) string {
	k := "vt_" + g.tn(t) + "_" + fmt.Sprint(it.id)
	if g.hdone[k] {
		return k
	}
	g.hdone[k] = true
	id := g.typeID(t)
	sf := g.strf(t)
	var fs []string
	for _, m := range g.c.methodsOf(it) {
		in := g.c.methodInst(t, m.Name)
		if in == nil {
			fs = append(fs, "NULL")
			continue
		}
		fs = append(fs, "(void*)"+g.fname(in))
	}
	fmt.Fprintf(&g.protos, "static const void *const %s[];\n", k)
	fmt.Fprintf(&g.helpers, "static const void *const %s[] = {%s, (void*)%s, %s};\n", k, id, sf, strings.Join(append(fs, "NULL"), ", "))
	return k
}

// ------------------------------------------------------------------ functions

func (g *gen) fname(in *Inst) string {
	if in.cname == "" {
		in.cname = fmt.Sprintf("m%d_%s", in.id, strings.ReplaceAll(cIdent(strings.ReplaceAll(in.Name, ".", "_")), "u20", "_"))
	}
	return in.cname
}

func (g *gen) proto(in *Inst) string {
	var ps []string
	if in.Parent != nil {
		ps = append(ps, "void *env_")
	}
	if in.Me != nil {
		ps = append(ps, g.ct(in.Me.T)+" p_me")
	}
	for i, p := range in.Params {
		ps = append(ps, fmt.Sprintf("%s p%d", g.ct(p.T), i))
	}
	if len(ps) == 0 {
		ps = []string{"void"}
	}
	return fmt.Sprintf("static %s %s(%s)", g.ct(in.Ret), g.fname(in), strings.Join(ps, ", "))
}

func (g *gen) isLocal(v *Var) bool { return !v.Global || !v.InFunc }
func (g *gen) boxed(v *Var) bool   { return !v.Global && v.Captured && v.Assigned }

func (g *gen) vname(v *Var) string {
	if v.Name != "" {
		return fmt.Sprintf("v%d_%s", v.id, cIdent(v.Name))
	}
	return fmt.Sprintf("v%d", v.id)
}

// slot is the C lvalue of the variable's storage (the box pointer when boxed).
func (g *gen) slot(v *Var) string {
	if v.Global && v.InFunc {
		return "g_" + g.vname(v)
	}
	if v.Owner != g.fn && !v.Global {
		return "E->" + g.vname(v)
	}
	if g.fn.HasTry {
		return "F." + g.vname(v)
	}
	return g.vname(v)
}

func (g *gen) varRef(v *Var) string {
	if v.Global && v.InFunc && !g.globals[v] {
		g.globals[v] = true
		fmt.Fprintf(&g.data, "static %s g_%s;\n", g.ct(v.T), g.vname(v))
	}
	if g.boxed(v) {
		return "(*" + g.slot(v) + ")"
	}
	return g.slot(v)
}

func (g *gen) envName(in *Inst) string { return fmt.Sprintf("env%d", in.id) }

func (g *gen) line(format string, a ...any) {
	g.body.WriteString(strings.Repeat("  ", g.ind))
	fmt.Fprintf(&g.body, format, a...)
	g.body.WriteByte('\n')
}

func (g *gen) function(in *Inst) {
	g.fn = in
	g.clean = nil
	g.loops = nil
	pr := g.proto(in)
	fmt.Fprintf(&g.protos, "%s;\n", pr)
	if in.Parent != nil && len(in.Captures) > 0 {
		var f strings.Builder
		for _, v := range in.Captures {
			star := ""
			if g.boxed(v) {
				star = "*"
			}
			fmt.Fprintf(&f, "%s %s%s; ", g.ct(v.T), star, g.vname(v))
		}
		fmt.Fprintf(&g.late, "") // keep order: env structs follow all types
		fmt.Fprintf(&g.protos, "struct %s { %s};\n", g.envName(in), f.String())
	}
	g.body.WriteString(pr + " {\n")
	g.ind = 1
	if in.Parent != nil && len(in.Captures) > 0 {
		g.line("struct %s *E = env_;", g.envName(in))
	}
	if in.HasTry {
		var f strings.Builder
		for _, v := range in.Locals {
			if v.Global && v.InFunc {
				continue
			}
			star := ""
			if g.boxed(v) {
				star = "*"
			}
			fmt.Fprintf(&f, "%s %s%s; ", g.ct(v.T), star, g.vname(v))
		}
		g.line("struct { %sint unused; } F; mc_keep(&F);", f.String())
	}
	param := func(v *Var, p string) {
		if g.boxed(v) {
			if !in.HasTry {
				g.line("%s *%s;", g.ct(v.T), g.vname(v))
			}
			g.line("%s = %s; %s = %s;", g.slot(v), g.box(v), g.varRef(v), p)
		} else if in.HasTry {
			g.line("%s = %s;", g.slot(v), p)
		} else {
			g.line("%s %s = %s;", g.ct(v.T), g.vname(v), p)
		}
	}
	if in.Me != nil {
		param(in.Me, "p_me")
	}
	for i, p := range in.Params {
		param(p, fmt.Sprintf("p%d", i))
	}
	g.stmts(in.Body)
	if g.res(in.Ret).K == KVoid {
		g.line("return 0;")
	} else {
		g.line("__builtin_unreachable();")
	}
	g.ind = 0
	g.body.WriteString("}\n")
}

func (g *gen) box(v *Var) string {
	return fmt.Sprintf("(%s*)%s(sizeof(%s))", g.ct(v.T), g.alloc(g.atomic(v.T)), g.ct(v.T))
}

func (g *gen) stmts(b []*Node) {
	for _, n := range b {
		g.stmt(n)
	}
}

func (g *gen) block(b []*Node) {
	g.ind++
	g.stmts(b)
	g.ind--
}

func (g *gen) tmp() string { g.n++; return fmt.Sprintf("t%d", g.n) }

// unwind emits the cleanups above depth d, innermost first.
func (g *gen) unwind(d int) {
	saved := g.clean
	for i := len(saved) - 1; i >= d; i-- {
		g.clean = saved[:i]
		if saved[i].try != "" {
			g.line("mc_try_pop(&%s);", saved[i].try)
		}
		if saved[i].fin != nil {
			g.line("{")
			g.block(saved[i].fin)
			g.line("}")
		}
	}
	g.clean = saved
}

func (g *gen) loop(b []*Node) {
	g.loops = append(g.loops, len(g.clean))
	g.block(b)
	g.loops = g.loops[:len(g.loops)-1]
}

func (g *gen) declVar(v *Var, init string) {
	if v.Name == "_" {
		g.line("(void)(%s);", init)
		return
	}
	if g.boxed(v) {
		if !g.fn.HasTry {
			g.line("%s *%s = %s;", g.ct(v.T), g.vname(v), g.box(v))
		} else {
			g.line("%s = %s;", g.slot(v), g.box(v))
		}
		g.line("%s = %s;", g.varRef(v), init)
		return
	}
	if v.Global && v.InFunc || g.fn.HasTry {
		g.line("%s = %s;", g.varRef(v), init)
		return
	}
	g.line("%s %s = %s;", g.ct(v.T), g.vname(v), init)
}

// mayFail tells whether calling library function in can raise an error.
func (g *gen) mayFail(in *Inst) bool {
	if v, ok := g.fails[in]; ok {
		return v
	}
	if g.fails == nil {
		g.fails = map[*Inst]bool{}
	}
	g.fails[in] = false
	v := false
	for _, n := range in.Body {
		v = v || g.nodeFails(n, true)
	}
	g.fails[in] = v
	return v
}

var safeExtern = map[string]bool{"sqrt": true, "sin": true, "cos": true, "tan": true, "asin": true, "acos": true, "atan": true, "atan2": true, "exp": true, "log": true, "log2": true, "log10": true, "pow": true, "floor": true, "ceil": true, "fabs": true, "fmod": true, "hypot": true, "cbrt": true, "sinh": true, "cosh": true, "tanh": true}

// nodeFails looks for things that can raise an error. inside = in a library.
func (g *gen) nodeFails(n *Node, inside bool) bool {
	if n == nil {
		return false
	}
	switch n.Op {
	case OClosure:
		return inside && n.Fn != nil && g.mayFail(n.Fn)
	case OCall:
		if n.Fn != nil && n.Fn.Mod != nil && n.Fn.Mod.Std && g.mayFail(n.Fn) {
			return true
		}
	case OCallV, OIfaceCall:
		if inside {
			return true
		}
	case OExtern:
		// a "!" marks functions that get the place themselves
		x := n.D.Extern
		if strings.HasSuffix(x, "!") {
			if inside {
				return true
			}
		} else if !safeExtern[x] && x[0] != '@' && !strings.HasPrefix(x, "ma_") && !strings.HasPrefix(x, "mc_") {
			return true
		}
	case SxFail:
		return inside
	default:
		if inside && (n.Op == OListAt || n.Op == OMapAt || n.Op == OTextAt || n.Op == OBytesAt || n.Op == OAnyAt || n.Op == OOptGet || n.Op == OFromAny) {
			return true
		}
	}
	for _, a := range n.A {
		if g.nodeFails(a, inside) {
			return true
		}
	}
	if !inside {
		if n.Op == OSeq {
			for _, a := range n.Body {
				if g.nodeFails(a, inside) {
					return true
				}
			}
		}
		return false
	}
	for _, l := range [][]*Node{n.Body, n.Else, n.Fin} {
		for _, a := range l {
			if g.nodeFails(a, inside) {
				return true
			}
		}
	}
	for _, m := range n.Arms {
		for _, a := range m.Body {
			if g.nodeFails(a, inside) {
				return true
			}
		}
	}
	return false
}

func (g *gen) stmt(n *Node) {
	// remember the line of the user's program for errors inside libraries
	if n.Pos.File != nil && !isStd(n.Pos.File) {
		for _, a := range n.A {
			if g.nodeFails(a, false) {
				g.line("mc_here = %s;", g.loc(n.Pos))
				break
			}
		}
	}
	switch n.Op {
	case SxExpr:
		g.line("%s;", g.expr(n.A[0]))
	case SxDecl:
		g.declVar(n.V, g.expr(n.A[0]))
	case SxSet:
		g.assign(n)
	case SxBlock:
		g.line("{")
		g.block(n.Body)
		g.line("}")
	case SxIf:
		g.line("if (%s) {", g.expr(n.A[0]))
		g.block(n.Body)
		if n.Else != nil {
			g.line("} else {")
			g.block(n.Else)
		}
		g.line("}")
	case SxWhile:
		g.line("while (%s) {", g.expr(n.A[0]))
		g.loop(n.Body)
		g.line("}")
	case SxRepeat:
		if len(n.A) == 0 {
			g.line("for (;;) {")
		} else {
			t := g.tmp()
			g.line("for (i64 %s = %s; %s > 0; %s--) {", t, g.expr(n.A[0]), t, t)
		}
		g.loop(n.Body)
		g.line("}")
	case SxForRange:
		g.forRange(n)
	case SxForList:
		l, i := g.tmp(), g.tmp()
		t := g.res(n.A[0].T)
		g.line("{ %s %s = %s;", g.ct(t), l, g.expr(n.A[0]))
		g.line("for (i64 %s = 0; %s < %s->len; %s++) {", i, i, l, i)
		g.ind++
		if n.V2 != nil {
			g.declVar(n.V2, i)
		}
		g.declVar(n.V, fmt.Sprintf("%s->data[%s]", l, i))
		g.ind--
		g.loop(n.Body)
		g.line("} }")
	case SxForMap:
		l, i := g.tmp(), g.tmp()
		t := g.res(n.A[0].T)
		g.line("{ %s %s = %s;", g.ct(t), l, g.expr(n.A[0]))
		g.line("for (i64 %s = 0; %s < %s->n; %s++) { if (!%s->e[%s].h) continue;", i, i, l, i, l, i)
		g.ind++
		g.declVar(n.V, fmt.Sprintf("%s->e[%s].k", l, i))
		if n.V2 != nil {
			g.declVar(n.V2, fmt.Sprintf("%s->e[%s].v", l, i))
		}
		g.ind--
		g.loop(n.Body)
		g.line("} }")
	case SxForText:
		l, i, k := g.tmp(), g.tmp(), g.tmp()
		g.line("{ mc_text %s = %s; i32 %s;", l, g.expr(n.A[0]), k)
		g.line("for (i64 %s = 0; %s < %s.n; %s += %s) { %s = mc_chlen(%s.p + %s);", i, i, l, i, k, k, l, i)
		g.ind++
		g.declVar(n.V, fmt.Sprintf("MC_T(%s.p + %s, %s, 1)", l, i, k))
		g.ind--
		g.loop(n.Body)
		g.line("} }")
	case SxBreak, SxContinue:
		w := "break"
		if n.Op == SxContinue {
			w = "continue"
		}
		d := g.loops[len(g.loops)-1]
		if len(g.clean) > d {
			g.line("{")
			g.ind++
			g.unwind(d)
			g.line("%s;", w)
			g.ind--
			g.line("}")
			return
		}
		g.line("%s;", w)
	case SxReturn:
		x := "0"
		if len(n.A) > 0 {
			x = g.expr(n.A[0])
		}
		if len(g.clean) > 0 {
			t := g.tmp()
			g.line("{ %s %s = %s;", g.ct(g.fn.Ret), t, x)
			g.ind++
			g.unwind(0)
			g.line("return %s; }", t)
			g.ind--
			return
		}
		g.line("return %s;", x)
	case SxFail:
		x := g.expr(n.A[0])
		if g.res(n.A[0].T).K == KError {
			t := g.tmp()
			g.line("{ mc_error *%s = %s; if (!%s->place.n) %s->place = mc_cs(%s); mc_raise(%s); }", t, x, t, t, g.loc(n.Pos), t)
			return
		}
		g.line("mc_fail_text(%s, %s);", x, g.loc(n.Pos))
	case SxAssert:
		g.line("{")
		g.ind++
		g.stmts(n.Body)
		ok := g.tmp()
		g.line("bool %s = %s;", ok, g.expr(n.A[0]))
		extra := "MC_T(\"\",0,0)"
		if len(n.A) > 1 {
			extra = g.expr(n.A[1])
		} else if len(n.Else) == 2 {
			extra = fmt.Sprintf("mc_concat((mc_text[]){MC_LIT(\"left:  \"), %s, MC_LIT(\"\\n        right: \"), %s}, 4)", g.expr(n.Else[0]), g.expr(n.Else[1]))
		}
		g.line("if (MC_UNLIKELY(!%s)) mc_assert(false, %s, %s, %s);", ok, cstr(n.S), extra, g.loc(n.Pos))
		g.ind--
		g.line("}")
	case SxSay:
		if len(n.A) == 0 {
			g.line("mc_say((mc_text[]){MC_T(\"\",0,0)}, 1);")
			return
		}
		pre, xs := g.args(n.A)
		g.line("{ %smc_say((mc_text[]){%s}, %d); }", pre, strings.Join(xs, ", "), len(xs))
	case SxTry:
		g.try(n)
	case SxMatch:
		g.match(n, "")
	default:
		panic(fmt.Sprintf("cgen: statement %d", n.Op))
	}
}

func (g *gen) forRange(n *Node) {
	a, b, i := g.tmp(), g.tmp(), g.tmp()
	g.line("{ i64 %s = %s; i64 %s = %s;", a, g.expr(n.A[0]), b, g.expr(n.A[1]))
	op := "<="
	if n.Flag {
		op = "<"
	}
	if len(n.A) == 2 {
		if n.Flag {
			g.line("for (i64 %s = %s; %s < %s; %s++) {", i, a, i, b, i)
		} else {
			// avoids overflow when b is the largest int
			g.line("if (%s <= %s) for (i64 %s = %s;; %s++) { if (%s > %s) break;", a, b, i, a, i, i, b)
		}
	} else if n.A[2].Op == OInt && n.A[2].I != 0 {
		o := op
		if n.A[2].I < 0 {
			o = strings.Replace(op, "<", ">", 1)
		}
		g.line("for (i64 %s = %s; %s %s %s; %s += %d) {", i, a, i, o, b, i, n.A[2].I)
	} else {
		s := g.tmp()
		g.line("i64 %s = %s; if (%s == 0) mc_fail(%s, \"the step of a range cannot be 0\");", s, g.expr(n.A[2]), s, g.loc(n.Pos))
		g.line("for (i64 %s = %s; %s > 0 ? %s %s %s : %s %s %s; %s += %s) {", i, a, s, i, op, b, i, strings.Replace(op, "<", ">", 1), b, i, s)
	}
	g.ind++
	g.declVar(n.V, i)
	g.ind--
	g.loop(n.Body)
	g.line("} }")
}

func (g *gen) assign(n *Node) {
	lv, x := n.A[0], n.A[1]
	switch lv.Op {
	case OVar:
		g.line("%s = %s;", g.varRef(lv.V), g.expr(x))
	case OField:
		pre, a := g.args([]*Node{lv.A[0], x})
		g.line("{ %s%s->f_%s = %s; }", pre, a[0], g.fieldName(lv), a[1])
	case OListAt:
		pre, a := g.args([]*Node{lv.A[0], lv.A[1], x})
		t := g.tmp()
		g.line("{ %s%s %s = %s; *%s_ref(%s, %s, %s) = %s; }", pre, g.ct(x.T), t, a[2], g.tn(lv.A[0].T), a[0], a[1], g.loc(lv.Pos), t)
	case OBytesAt:
		pre, a := g.args([]*Node{lv.A[0], lv.A[1], x})
		g.line("{ %smc_bytes *b_ = %s; i64 x_ = %s; b_->data[mc_at(%s, b_->len, %s)] = (u8)x_; }", pre, a[0], a[2], a[1], g.loc(lv.Pos))
	case OMapAt:
		pre, a := g.args([]*Node{lv.A[0], lv.A[1], x})
		g.ct(lv.A[0].T)
		g.line("{ %s%s_put(%s, %s, %s); }", pre, g.tn(lv.A[0].T), a[0], a[1], a[2])
	case OAnyAt:
		pre, a := g.args([]*Node{lv.A[0], lv.A[1], x})
		g.line("{ %smc_any_put(%s, %s, %s, %s); }", pre, a[0], a[1], a[2], g.loc(lv.Pos))
	default:
		panic("cgen: assignment target")
	}
}

func (g *gen) fieldName(n *Node) string {
	return cIdent(g.c.fieldsOf(g.res(n.A[0].T))[n.J].Name)
}

func (g *gen) try(n *Node) {
	g.line("{")
	g.ind++
	outer := ""
	if n.Fin != nil {
		outer = g.tmp()
		g.line("mc_try %s; mc_try_push(&%s);", outer, outer)
		g.line("if (__builtin_setjmp(%s.jb) == 0) {", outer)
		g.ind++
		g.clean = append(g.clean, cleanup{try: outer, fin: n.Fin})
	}
	if n.Flag {
		t := g.tmp()
		g.line("mc_try %s; mc_try_push(&%s);", t, t)
		g.line("if (__builtin_setjmp(%s.jb) == 0) {", t)
		g.clean = append(g.clean, cleanup{try: t})
		g.block(n.Body)
		g.clean = g.clean[:len(g.clean)-1]
		g.ind++
		g.line("mc_try_pop(&%s);", t)
		g.ind--
		g.line("} else {")
		g.ind++
		g.declVar(n.V, t+".err")
		g.ind--
		g.block(n.Else)
		g.line("}")
	} else {
		g.stmts(n.Body)
	}
	if n.Fin != nil {
		g.clean = g.clean[:len(g.clean)-1]
		g.line("mc_try_pop(&%s);", outer)
		g.ind--
		g.line("} else { %s.pend = %s.err; }", outer, outer)
		g.stmts(n.Fin)
		g.line("if (%s.pend) mc_raise(%s.pend);", outer, outer)
	}
	g.ind--
	g.line("}")
}

func (g *gen) match(n *Node, res string) {
	end := fmt.Sprintf("Lm%s", g.tmp())
	g.line("{")
	g.ind++
	g.stmts(n.Body)
	for _, a := range n.Arms {
		if a.Cond != nil {
			g.line("if (%s) {", g.expr(a.Cond))
		} else {
			g.line("{")
		}
		g.ind++
		g.stmts(a.Binds)
		if a.Guard != nil {
			g.line("if (%s) {", g.expr(a.Guard))
			g.ind++
		}
		if a.X != nil {
			if res != "" {
				g.line("%s = %s;", res, g.expr(a.X))
			} else {
				g.line("%s;", g.expr(a.X))
			}
		}
		g.stmts(a.Body)
		g.line("goto %s;", end)
		if a.Guard != nil {
			g.ind--
			g.line("}")
		}
		g.ind--
		g.line("}")
	}
	if n.Flag {
		g.line("__builtin_unreachable();")
	}
	g.line("%s:;", end)
	g.ind--
	g.line("}")
}

// capture emits statements into a string.
func (g *gen) sub(f func()) string {
	saved := g.body
	g.body = strings.Builder{}
	ind := g.ind
	g.ind = 0
	f()
	s := g.body.String()
	g.body = saved
	g.ind = ind
	return strings.TrimRight(s, "\n")
}

// ------------------------------------------------------------------ expressions

// weight: 0 constant or stable local, 1 reads memory, 2 has effects.
func (g *gen) weight(n *Node) int {
	w := 0
	switch n.Op {
	case OInt, OFloat, OText, OBool, OUnit, OOptNone, OBadX, OEmbed:
		return 0
	case OVar:
		if n.V.Global && n.V.InFunc || g.boxed(n.V) {
			return 1
		}
		return 0
	case OCall, OCallV, OExtern, OIfaceCall, OSeq, OMatchX, OClosure, OFromAny:
		return 2
	case OField, OPayload, OListAt, OMapAt, OAnyAt, OTextAt, OBytesAt, OErrField:
		w = 1
	case OVariant:
		if len(n.A) == 0 {
			return 0
		}
	}
	for _, a := range n.A {
		w = max(w, g.weight(a))
	}
	return w
}

// args evaluates operands left to right, using temporaries when needed.
func (g *gen) args(ns []*Node) (string, []string) {
	out := make([]string, len(ns))
	eff, heavy := false, 0
	for _, n := range ns {
		w := g.weight(n)
		if w == 2 {
			eff = true
		}
		if w > 0 {
			heavy++
		}
	}
	if !eff || heavy < 2 {
		for i, n := range ns {
			out[i] = g.expr(n)
		}
		return "", out
	}
	var pre strings.Builder
	for i, n := range ns {
		if g.weight(n) == 0 {
			out[i] = g.expr(n)
			continue
		}
		t := g.tmp()
		fmt.Fprintf(&pre, "%s %s = %s; ", g.ct(n.T), t, g.expr(n))
		out[i] = t
	}
	return pre.String(), out
}

func wrap(pre, x string) string {
	if pre == "" {
		return x
	}
	return "({ " + pre + x + "; })"
}

func fnum(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return "__builtin_inf()"
	case math.IsInf(f, -1):
		return "(-__builtin_inf())"
	}
	s := strconv.FormatFloat(f, 'g', 17, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	if f < 0 {
		return "(" + s + ")"
	}
	return s
}

func (g *gen) bin(op string, t *Type, p Pos, a, b string) string {
	if t.K == KAny {
		ch := op
		switch op {
		case "//":
			ch = "q"
		case "**":
			ch = "p"
		}
		return fmt.Sprintf("mc_any_op('%s', %s, %s, %s)", ch, a, b, g.loc(p))
	}
	if t.K == KFloat {
		switch op {
		case "/":
			return fmt.Sprintf("mc_fdiv(%s, %s, %s)", a, b, g.loc(p))
		case "//":
			return fmt.Sprintf("floor(mc_fdiv(%s, %s, %s))", a, b, g.loc(p))
		case "%":
			return fmt.Sprintf("mc_fmodp(%s, %s, %s)", a, b, g.loc(p))
		case "**":
			return fmt.Sprintf("pow(%s, %s)", a, b)
		}
		return "(" + a + " " + op + " " + b + ")"
	}
	switch op {
	case "//":
		return fmt.Sprintf("mc_idiv(%s, %s, %s)", a, b, g.loc(p))
	case "%":
		return fmt.Sprintf("mc_imod(%s, %s, %s)", a, b, g.loc(p))
	case "**":
		return fmt.Sprintf("mc_ipow(%s, %s, %s)", a, b, g.loc(p))
	case "<<":
		return fmt.Sprintf("mc_shl(%s, %s)", a, b)
	case ">>":
		return fmt.Sprintf("mc_shr(%s, %s)", a, b)
	}
	return "(" + a + " " + op + " " + b + ")"
}

func (g *gen) expr(n *Node) string {
	switch n.Op {
	case OBadX:
		return "0"
	case OUnit:
		return "((mc_unit)0)"
	case OInt:
		if n.I == math.MinInt64 {
			return "(-9223372036854775807ll-1)"
		}
		if n.I < 0 {
			return fmt.Sprintf("(%dll)", n.I)
		}
		return fmt.Sprintf("%dll", n.I)
	case OFloat:
		return fnum(n.F)
	case OBool:
		if n.I != 0 {
			return "true"
		}
		return "false"
	case OText:
		return g.lit(n.S)
	case OVar:
		return g.varRef(n.V)
	case OOptNone:
		t := g.res(n.T)
		if t.K != KOpt {
			t = g.in.opt(t)
		}
		return g.none(t)
	case OOptSome:
		return g.some(n.T, g.expr(n.A[0]))
	case OOptHas:
		return g.has(g.res(n.A[0].T), g.expr(n.A[0]))
	case OOptGet:
		t := g.res(n.A[0].T)
		a := n.A[0]
		if n.Flag && a.Op == OVar && !(a.V.Captured && a.V.Assigned) && !(a.V.Global && a.V.InFunc) {
			return g.get(t, g.expr(a))
		}
		x := g.tmp()
		return fmt.Sprintf("({ %s %s = %s; if (MC_UNLIKELY(!%s)) mc_fail_none(%s); %s; })", g.ct(t), x, g.expr(a), g.has(t, x), g.loc(n.Pos), g.get(t, x))
	case OField:
		return g.expr(n.A[0]) + "->f_" + g.fieldName(n)
	case OPayload:
		return fmt.Sprintf("%s->v%d.f%d", g.expr(n.A[0]), n.I, n.J)
	case OTag:
		t := g.res(n.A[0].T)
		g.ct(t)
		if t.enum {
			return fmt.Sprintf("(%s == %d)", g.expr(n.A[0]), n.I)
		}
		return fmt.Sprintf("(%s->tag == %d)", g.expr(n.A[0]), n.I)
	case OTupleGet:
		return fmt.Sprintf("(%s).f%d", g.expr(n.A[0]), n.J)
	case OTuple:
		pre, a := g.args(n.A)
		return wrap(pre, "("+g.ct(n.T)+"){"+strings.Join(a, ", ")+"}")
	case ONew:
		return g.newRecord(n)
	case OVariant:
		t := g.res(n.T)
		g.c.variantsOf(t)
		pre, a := g.args(n.A)
		return wrap(pre, g.variant(t, int(n.I), a))
	case OList:
		g.ct(n.T)
		tn := g.tn(n.T)
		if len(n.A) == 0 {
			return tn + "_new(0)"
		}
		x := g.tmp()
		var b strings.Builder
		fmt.Fprintf(&b, "({ %s *%s = %s_new(%d);", tn, x, tn, len(n.A))
		for i, a := range n.A {
			fmt.Fprintf(&b, " %s->data[%d] = %s;", x, i, g.expr(a))
			if (i+1)%8 == 0 {
				b.WriteString("\n")
			}
		}
		fmt.Fprintf(&b, " %s->len = %d; %s; })", x, len(n.A), x)
		return b.String()
	case OMap, OSet:
		g.ct(n.T)
		tn := g.tn(n.T)
		if len(n.A) == 0 {
			return tn + "_new(0)"
		}
		x := g.tmp()
		var b strings.Builder
		fmt.Fprintf(&b, "({ %s *%s = %s_new(%d);", tn, x, tn, len(n.A))
		if n.Op == OMap {
			for i := 0; i < len(n.A); i += 2 {
				pre, a := g.args(n.A[i : i+2])
				if pre != "" {
					fmt.Fprintf(&b, " { %s%s_put(%s, %s, %s); }", pre, tn, x, a[0], a[1])
				} else {
					fmt.Fprintf(&b, " %s_put(%s, %s, %s);", tn, x, a[0], a[1])
				}
			}
		} else {
			for _, a := range n.A {
				fmt.Fprintf(&b, " %s_put(%s, %s, 0);", tn, x, g.expr(a))
			}
		}
		fmt.Fprintf(&b, " %s; })", x)
		return b.String()
	case OListAt:
		pre, a := g.args(n.A)
		return wrap(pre, fmt.Sprintf("%s_get(%s, %s, %s)", g.tn(n.A[0].T), a[0], a[1], g.loc(n.Pos)))
	case OTextAt:
		pre, a := g.args(n.A)
		return wrap(pre, fmt.Sprintf("mc_text_at(%s, %s, %s)", a[0], a[1], g.loc(n.Pos)))
	case OBytesAt:
		pre, a := g.args(n.A)
		return wrap(pre, fmt.Sprintf("({ mc_bytes *b_ = %s; (i64)b_->data[mc_at(%s, b_->len, %s)]; })", a[0], a[1], g.loc(n.Pos)))
	case OMapAt:
		pre, a := g.args(n.A)
		t := g.res(n.A[0].T)
		tn := g.tn(t)
		g.ct(t)
		m, k, i := g.tmp(), g.tmp(), g.tmp()
		return wrap(pre, fmt.Sprintf("({ %s *%s = %s; %s %s = %s; i64 %s = %s_find(%s, %s); if (MC_UNLIKELY(%s < 0)) mc_fail_key(%s, %s); %s->e[%s].v; })",
			tn, m, a[0], g.ct(t.E[0]), k, a[1], i, tn, m, k, i, g.str(t.E[0], k, true), g.loc(n.Pos), m, i))
	case OAnyAt:
		pre, a := g.args(n.A)
		return wrap(pre, fmt.Sprintf("mc_any_at(%s, %s, %s)", a[0], a[1], g.loc(n.Pos)))
	case OCall:
		return g.call(n)
	case OExtern:
		return g.extern(n)
	case OCallV:
		pre, a := g.args(n.A)
		t := g.res(n.A[0].T)
		sig := []string{"void*"}
		for _, e := range t.E {
			sig = append(sig, g.ct(e))
		}
		f := g.tmp()
		return fmt.Sprintf("({ %smc_fn %s = %s; ((%s(*)(%s))%s.fn)(%s); })", pre, f, a[0], g.ct(t.R), strings.Join(sig, ", "), f, strings.Join(append([]string{f + ".env"}, a[1:]...), ", "))
	case OClosure:
		in := n.Fn
		if len(in.Captures) == 0 {
			return fmt.Sprintf("(mc_fn){(void*)%s, NULL}", g.fname(in))
		}
		x := g.tmp()
		var b strings.Builder
		fmt.Fprintf(&b, "({ struct %s *%s = MC_NEW(struct %s);", g.envName(in), x, g.envName(in))
		for _, v := range in.Captures {
			fmt.Fprintf(&b, " %s->%s = %s;", x, g.vname(v), g.slot(v))
		}
		fmt.Fprintf(&b, " (mc_fn){(void*)%s, %s}; })", g.fname(in), x)
		return b.String()
	case OBin:
		t := g.res(n.A[0].T)
		if n.S == "!=" {
			return "(" + g.expr(n.A[0]) + " != " + g.expr(n.A[1]) + ")"
		}
		if g.res(n.T).K == KAny {
			t = tAny
		}
		pre, a := g.args(n.A)
		return wrap(pre, g.bin(n.S, t, n.Pos, a[0], a[1]))
	case OUn:
		return g.unary(n)
	case OAnd:
		return "(" + g.expr(n.A[0]) + " && " + g.expr(n.A[1]) + ")"
	case OOr:
		return "(" + g.expr(n.A[0]) + " || " + g.expr(n.A[1]) + ")"
	case ONot:
		return "(!" + g.expr(n.A[0]) + ")"
	case OCond:
		return "(" + g.expr(n.A[0]) + " ? " + g.expr(n.A[1]) + " : " + g.expr(n.A[2]) + ")"
	case OI2F:
		return "((f64)" + g.expr(n.A[0]) + ")"
	case OToText:
		return g.str(n.A[0].T, g.expr(n.A[0]), false)
	case OEmbed: // the file itself is read by the assembler
		name := fmt.Sprintf("emb%d", n.I)
		if !g.exts[name] {
			sec := ".section .rodata"
			if g.c.Windows {
				sec = ".section .rdata,\\\"dr\\\""
			}
			g.proto1(name, fmt.Sprintf("extern const u8 %s[], %s_end[];\n__asm__(\"%s\\n.balign 16\\n.globl %s\\n%s: .incbin \\\"%s.bin\\\"\\n.globl %s_end\\n%s_end: .byte 0\\n.text\\n\");\nmc_bytes *mc_embedded(const u8*, const u8*);", name, name, sec, name, name, name, name, name))
		}
		return fmt.Sprintf("mc_embedded(%s, %s_end)", name, name)
	case OToAny:
		return g.toAny(n.A[0].T, g.expr(n.A[0]))
	case OFromAny:
		return g.fromAny(n.T, g.expr(n.A[0]), "\"\"", g.loc(n.Pos))
	case OIface:
		return fmt.Sprintf("(mc_iface){%s, %s}", g.expr(n.A[0]), g.vtable(g.res(n.A[0].T), g.res(n.T)))
	case OIfaceCall:
		pre, a := g.args(n.A)
		t := g.res(n.A[0].T)
		m := g.c.methodsOf(t)[n.J]
		sig := []string{"void*"}
		for _, e := range m.Params {
			sig = append(sig, g.ct(e))
		}
		f := g.tmp()
		return fmt.Sprintf("({ %smc_iface %s = %s; ((%s(*)(%s))%s.vt[%d])(%s); })", pre, f, a[0], g.ct(m.Ret), strings.Join(sig, ", "), f, n.J+2, strings.Join(append([]string{f + ".self"}, a[1:]...), ", "))
	case OIfaceIs:
		return fmt.Sprintf("((%s).vt[0] == %s)", g.expr(n.A[0]), g.typeID(g.res(n.Env["t"])))
	case OIfaceGet:
		return fmt.Sprintf("((%s)(%s).self)", g.ct(n.T), g.expr(n.A[0]))
	case OAnyIs:
		x := g.expr(n.A[0])
		switch n.S {
		case "truthy":
			return "mc_any_truthy(" + x + ")"
		case "some":
			return "((" + x + ").tag != MC_NONE)"
		case "none":
			return "((" + x + ").tag == MC_NONE)"
		}
		return fmt.Sprintf("((%s).tag == MC_%s)", x, strings.ToUpper(n.S))
	case OEq:
		t := g.res(n.A[0].T)
		pre, a := g.args(n.A)
		switch t.K {
		case KInt, KFloat, KBool, KPtr:
			return wrap(pre, "("+a[0]+" == "+a[1]+")")
		case KChoice:
			g.ct(t)
			if t.enum {
				return wrap(pre, "("+a[0]+" == "+a[1]+")")
			}
		}
		return wrap(pre, g.eqf(t)+"("+a[0]+", "+a[1]+")")
	case OCmp:
		t := g.res(n.A[0].T)
		pre, a := g.args(n.A)
		switch t.K {
		case KInt, KFloat, KBool:
			return wrap(pre, "("+a[0]+" "+n.S+" "+a[1]+")")
		case KAny:
			return wrap(pre, "(mc_any_cmp("+a[0]+", "+a[1]+", "+g.loc(n.Pos)+") "+n.S+" 0)")
		}
		return wrap(pre, "("+g.cmpf(t)+"("+a[0]+", "+a[1]+") "+n.S+" 0)")
	case OConcat:
		pre, a := g.args(n.A)
		if len(a) == 1 {
			return wrap(pre, a[0])
		}
		return wrap(pre, fmt.Sprintf("mc_concat((mc_text[]){%s}, %d)", strings.Join(a, ", "), len(a)))
	case OFmt:
		s, _ := ParseFmt(n.S)
		f := "text"
		switch g.res(n.A[0].T).K {
		case KInt:
			f = "int"
		case KFloat:
			f = "float"
		}
		cm := 0
		if s.Comma {
			cm = 1
		}
		return fmt.Sprintf("mc_fmt_%s(%s, %d, %d, %d, %d, %d, %d)", f, g.expr(n.A[0]), s.Fill, s.Align, s.Width, cm, s.Prec, s.Verb)
	case OSeq:
		var x string
		pre := g.sub(func() {
			g.stmts(n.Body)
			x = g.expr(n.A[0])
		})
		return "({ " + pre + " " + x + "; })"
	case OMatchX:
		r := g.tmp()
		pre := g.sub(func() { g.match(n, r) })
		return fmt.Sprintf("({ %s %s;\n%s\n%s; })", g.ct(n.T), r, pre, r)
	case OErrField:
		return g.expr(n.A[0]) + "->" + n.S
	}
	panic(fmt.Sprintf("cgen: expression %d", n.Op))
}

func (g *gen) newRecord(n *Node) string {
	t := g.res(n.T)
	g.ct(t)
	tn := g.tn(t)
	at := true
	for _, f := range g.c.fieldsOf(t) {
		if !g.atomic(f.T) {
			at = false
		}
	}
	x := g.tmp()
	var b strings.Builder
	pre, a := g.args(n.A)
	fmt.Fprintf(&b, "({ %s%s *%s = (%s*)%s(sizeof(%s));", pre, tn, x, tn, g.alloc(at), tn)
	for i, f := range g.c.fieldsOf(t) {
		fmt.Fprintf(&b, " %s->f_%s = %s;", x, cIdent(f.Name), a[i])
	}
	fmt.Fprintf(&b, " %s; })", x)
	return b.String()
}

func (g *gen) call(n *Node) string {
	if n.Fn == nil {
		return "0"
	}
	pre, a := g.args(n.A)
	return wrap(pre, g.fname(n.Fn)+"("+strings.Join(a, ", ")+")")
}

func (g *gen) unary(n *Node) string {
	x := g.expr(n.A[0])
	switch n.S {
	case "-":
		return "(-" + x + ")"
	case "~":
		return "(~" + x + ")"
	case "b2i", "e2i":
		return "((i64)" + x + ")"
	case "f2i":
		return "mc_f2i(" + x + ", " + g.loc(n.Pos) + ")"
	case "t2i", "t2f", "t2b", "a2i", "a2f":
		return "mc_" + n.S + "(" + x + ", " + g.loc(n.Pos) + ")"
	case "bytes2text", "text2bytes", "list2bytes":
		return "mc_" + n.S + "(" + x + ")"
	}
	panic("cgen: unary " + n.S)
}

func (g *gen) extern(n *Node) string {
	f := n.D
	pre, a := g.args(n.A)
	name := f.Extern
	void := g.res(n.T).K == KVoid
	if strings.HasSuffix(name, "!") {
		name = strings.TrimSuffix(name, "!")
		a = append(a, g.loc(n.Pos))
	}
	if strings.HasPrefix(name, "@") { // container primitive
		g.ct(n.A[0].T)
		return wrap(pre, g.tn(n.A[0].T)+"_"+name[1:]+"("+strings.Join(a, ", ")+")")
	}
	var sig []string
	if f.Ext != nil && !f.Static {
		sig = append(sig, g.ct(n.A[0].T))
	}
	off := len(sig)
	for i, p := range f.Params {
		ct := g.ct(n.A[i+off].T)
		if tx, ok := p.Type.(*TName); ok {
			switch tx.Name {
			case "int32":
				ct = "i32"
			case "uint32":
				ct = "u32"
			}
		}
		if f.Lib != "" && g.res(n.A[i+off].T).K == KText { // C libraries take char*
			if strings.HasSuffix(name, "W") {
				ct = "const unsigned short*"
				a[i+off] = "mc_wide(" + a[i+off] + ")"
				g.proto1("mc_wide", "extern const unsigned short *mc_wide(mc_text);")
			} else {
				ct = "const char*"
				a[i+off] = "mc_cstr(" + a[i+off] + ")"
			}
		}
		if f.Lib != "" && g.res(n.A[i+off].T).K == KBytes {
			ct = "void*"
			a[i+off] = "(" + a[i+off] + ")->data"
		}
		if f.Lib != "" && g.res(n.A[i+off].T).K == KBool {
			ct = "i32"
		}
		if g.isOptPtr(n.A[i+off].T) {
			t := g.tmp()
			a[i+off] = fmt.Sprintf("({ %s %s = %s; %s.has ? %s.v : (void*)0; })", ct, t, a[i+off], t, t)
			ct = "void*"
		}
		sig = append(sig, ct)
	}
	if strings.HasSuffix(f.Extern, "!") {
		sig = append(sig, "const char*")
	}
	if len(sig) == 0 {
		sig = []string{"void"}
	}
	rt := g.ct(n.T)
	if void {
		rt = "void"
	}
	post := ""
	if tx, ok := f.Ret.(*TName); ok {
		switch tx.Name {
		case "int32":
			rt = "i32"
		case "uint32":
			rt = "u32"
		}
	}
	if g.isOptPtr(n.T) { // NULL becomes none
		t, ot := g.tmp(), rt
		rt = "void*"
		g.proto1(name, fmt.Sprintf("extern void *%s(%s);", name, strings.Join(sig, ", ")))
		return wrap(pre, fmt.Sprintf("({ void *%s = %s(%s); (%s){.has = %s != 0, .v = %s}; })", t, name, strings.Join(a, ", "), ot, t, t))
	}
	if f.Lib != "" {
		if g.res(n.T).K == KText {
			rt = "const char*"
			post = "mc_cs"
		}
		if g.res(n.T).K == KBool {
			rt = "i32"
		}
	}
	g.proto1(name, fmt.Sprintf("extern %s %s(%s);", rt, name, strings.Join(sig, ", ")))
	call := name + "(" + strings.Join(a, ", ") + ")"
	if post != "" {
		call = post + "(" + call + ")"
	}
	if f.Lib != "" && g.res(n.T).K == KBool {
		call = "(" + call + " != 0)"
	}
	if rt == "i32" || rt == "u32" {
		call = "((i64)" + call + ")"
	}
	if void {
		return "({ " + pre + call + "; (mc_unit)0; })"
	}
	return wrap(pre, call)
}

func (g *gen) isOptPtr(t *Type) bool {
	t = g.res(t)
	return t.K == KOpt && g.res(t.E[0]).K == KPtr
}

func (g *gen) proto1(name, decl string) {
	if !g.exts[name] {
		g.exts[name] = true
		g.protos.WriteString(decl + "\n")
	}
}

// ExternLibs lists DLLs named by extern declarations.
func (c *Checker) ExternLibs() []string {
	var out []string
	for l := range c.Libs {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}
