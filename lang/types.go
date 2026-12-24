package lang

import (
	"fmt"
	"strings"
)

type Kind int

const (
	KBad Kind = iota
	KVoid
	KInt
	KFloat
	KBool
	KText
	KBytes
	KAny
	KPtr
	KError
	KList
	KMap
	KSet
	KOpt
	KTuple
	KFunc
	KRecord
	KChoice
	KIface
	KVar
)

// Type is a semantic type. Types without type variables are interned, so they
// can be compared by pointer after resolve().
type Type struct {
	K     Kind
	E     []*Type // element types, params, type arguments
	R     *Type   // function result
	D     *TypeDecl
	Ref   *Type // binding of a KVar
	Lit   bool  // KVar bound by an int literal argument
	id    int
	hasV  bool
	cname string

	// records
	fields   []*Field
	variants []*Variant
	imeths   []*IMethod
	enum     bool // choice without any payload
	ready    bool
}

type Field struct {
	Name string
	T    *Type
	Decl *FieldDecl
	Def  *Inst // default value function
}

type Variant struct {
	Name   string
	Tag    int
	Fields []*Field
}

type IMethod struct {
	Name   string
	Params []*Type
	PNames []string
	Ret    *Type
}

func prim(k Kind) *Type { return &Type{K: k, id: int(k) + 1} }

var (
	tBad   = prim(KBad)
	tVoid  = prim(KVoid)
	tInt   = prim(KInt)
	tFloat = prim(KFloat)
	tBool  = prim(KBool)
	tText  = prim(KText)
	tBytes = prim(KBytes)
	tAny   = prim(KAny)
	tPtr   = prim(KPtr)
	tError = prim(KError)
)

var primNames = map[string]*Type{
	"int": tInt, "float": tFloat, "bool": tBool, "text": tText, "bytes": tBytes, "any": tAny,
	"ptr": tPtr, "error": tError, "nothing": tVoid, "none": tVoid,
}

type interner struct {
	m    map[string]*Type
	next int
}

func newInterner() *interner { return &interner{m: map[string]*Type{}, next: 100} }

func (in *interner) mk(k Kind, d *TypeDecl, r *Type, e ...*Type) *Type {
	hv := false
	var b strings.Builder
	fmt.Fprintf(&b, "%d|", k)
	if d != nil {
		fmt.Fprintf(&b, "%p|", d)
	}
	for i, x := range e {
		x = in.resolve(x)
		e[i] = x
		if x.hasV || x.K == KVar {
			hv = true
		}
		fmt.Fprintf(&b, "%d,", x.id)
	}
	if r != nil {
		r = in.resolve(r)
		if r.hasV || r.K == KVar {
			hv = true
		}
		fmt.Fprintf(&b, ">%d", r.id)
	}
	if hv {
		return &Type{K: k, D: d, R: r, E: append([]*Type(nil), e...), hasV: true}
	}
	key := b.String()
	if t := in.m[key]; t != nil {
		return t
	}
	in.next++
	t := &Type{K: k, D: d, R: r, E: append([]*Type(nil), e...), id: in.next}
	in.m[key] = t
	return t
}

func (in *interner) fresh() *Type { return &Type{K: KVar} }

func (in *interner) list(e *Type) *Type    { return in.mk(KList, nil, nil, e) }
func (in *interner) opt(e *Type) *Type     { return in.mk(KOpt, nil, nil, e) }
func (in *interner) set(e *Type) *Type     { return in.mk(KSet, nil, nil, e) }
func (in *interner) mapT(k, v *Type) *Type { return in.mk(KMap, nil, nil, k, v) }
func (in *interner) fn(ps []*Type, r *Type) *Type {
	return in.mk(KFunc, nil, r, append([]*Type(nil), ps...)...)
}

// resolve follows variable bindings and re-interns.
func (in *interner) resolve(t *Type) *Type {
	if t == nil {
		return nil
	}
	if t.K == KVar {
		if t.Ref == nil {
			return t
		}
		r := in.resolve(t.Ref)
		t.Ref = r
		return r
	}
	if !t.hasV {
		return t
	}
	return in.mk(t.K, t.D, t.R, append([]*Type(nil), t.E...)...)
}

func (in *interner) isOpen(t *Type) bool {
	t = in.resolve(t)
	return t.K == KVar || t.hasV
}

func (in *interner) occurs(v, t *Type) bool {
	t = in.resolve(t)
	if t == v {
		return true
	}
	if !t.hasV {
		return false
	}
	for _, e := range t.E {
		if in.occurs(v, e) {
			return true
		}
	}
	return t.R != nil && in.occurs(v, t.R)
}

// same unifies two types; variables are bound.
func (in *interner) same(a, b *Type) bool {
	a, b = in.resolve(a), in.resolve(b)
	if a == b {
		return true
	}
	if a.K == KBad || b.K == KBad {
		return true
	}
	if a.K == KVar {
		if in.occurs(a, b) {
			return false
		}
		a.Ref = b
		return true
	}
	if b.K == KVar {
		if in.occurs(b, a) {
			return false
		}
		b.Ref = a
		return true
	}
	if !a.hasV && !b.hasV {
		return false
	}
	if a.K != b.K || a.D != b.D || len(a.E) != len(b.E) {
		return false
	}
	for i := range a.E {
		if !in.same(a.E[i], b.E[i]) {
			return false
		}
	}
	if a.R != nil && b.R != nil {
		return in.same(a.R, b.R)
	}
	return (a.R == nil) == (b.R == nil)
}

func (in *interner) str(t *Type) string {
	t = in.resolve(t)
	switch t.K {
	case KBad:
		return "?"
	case KVoid:
		return "nothing"
	case KInt:
		return "int"
	case KFloat:
		return "float"
	case KBool:
		return "bool"
	case KText:
		return "text"
	case KBytes:
		return "bytes"
	case KAny:
		return "any"
	case KPtr:
		return "ptr"
	case KError:
		return "error"
	case KVar:
		return "?"
	case KList:
		return "[" + in.str(t.E[0]) + "]"
	case KSet:
		return "{" + in.str(t.E[0]) + "}"
	case KMap:
		return "{" + in.str(t.E[0]) + ": " + in.str(t.E[1]) + "}"
	case KOpt:
		return in.str(t.E[0]) + "?"
	case KTuple, KFunc:
		var s []string
		for _, e := range t.E {
			s = append(s, in.str(e))
		}
		r := "(" + strings.Join(s, ", ") + ")"
		if t.K == KFunc {
			if t.R != nil && in.resolve(t.R).K != KVoid {
				r += " -> " + in.str(t.R)
			} else {
				r = "func" + r
			}
		}
		return r
	}
	if t.D != nil {
		r := t.D.Name
		if len(t.E) > 0 {
			var s []string
			for _, e := range t.E {
				s = append(s, in.str(e))
			}
			r += "<" + strings.Join(s, ", ") + ">"
		}
		return r
	}
	return "?"
}

func isNum(t *Type) bool { return t.K == KInt || t.K == KFloat }

// isRef reports whether the C value is a plain non-null pointer.
func (t *Type) isRef() bool {
	switch t.K {
	case KBytes, KError, KList, KMap, KSet, KRecord:
		return true
	case KChoice:
		return !t.enum
	}
	return false
}

// ------------------------------------------------------------------ IR

type Op int

const (
	OBadX Op = iota
	OInt
	OFloat
	OText
	OBool
	OUnit
	OOptNone
	OOptSome
	OOptHas
	OOptGet // checked
	OVar
	OField
	OPayload // choice payload: I = variant tag, J = field
	OTag
	OTupleGet
	OTuple
	ONew
	OVariant
	OList
	OMap
	OSet
	OListAt
	OMapAt
	OTextAt
	OBytesAt
	OAnyAt
	OCall
	OCallV
	OExtern
	OClosure
	OBin
	OUn
	OAnd
	OOr
	ONot
	OCond
	OI2F
	OToText
	OToAny
	OEmbed
	OFromAny
	OIface
	OIfaceCall
	OIfaceIs
	OIfaceGet
	OAnyIs
	OEq
	OCmp // A[0] ? A[1]; S = operator
	OConcat
	OFmt
	OSeq // Body then A[0]
	OMatchX
	OErrField

	// statements
	SxExpr
	SxDecl
	SxSet
	SxIf
	SxWhile
	SxRepeat
	SxForRange
	SxForList
	SxForMap
	SxForText
	SxForNext
	SxReturn
	SxBreak
	SxContinue
	SxTry
	SxFail
	SxAssert
	SxBlock
	SxSay
	SxMatch
)

// Node is a typed expression or statement.
type Node struct {
	Op   Op
	T    *Type
	A    []*Node
	S    string
	I    int64
	J    int
	F    float64
	V    *Var
	V2   *Var
	V3   *Var
	Fn   *Inst
	D    *FuncDecl
	Env  map[string]*Type
	Body []*Node
	Else []*Node
	Fin  []*Node
	Arms []*Arm
	Pos  Pos
	Flag bool
}

// Arm is one lowered match case.
type Arm struct {
	Cond  *Node // nil = always
	Binds []*Node
	Guard *Node
	Body  []*Node
	X     *Node
}

// Var is a local or global variable.
type Var struct {
	Name     string
	T        *Type
	Owner    *Inst
	Mut      bool
	Global   bool
	Assigned bool // assigned after its declaration
	Captured bool
	InFunc   bool // global that is used inside a function
	Mod      *Module
	Pos      Pos
	id       int
	IntLit   bool // un-annotated variable initialised with an int literal
	Used     bool
	Param    bool
	Local    *FuncDecl // the function this variable was declared with
}

// Inst is a function instance: a declaration plus concrete type arguments,
// a closure, a module initialiser or a default value.
type Inst struct {
	Name     string
	Decl     *FuncDecl
	Env      map[string]*Type
	Params   []*Var
	Me       *Var
	Ret      *Type
	Body     []*Node
	Parent   *Inst
	Captures []*Var
	HasTry   bool
	Locals   []*Var
	id       int
	state    int // 0 new, 1 running, 2 done
	retOpen  bool
	retVar   *Type
	rets     []*Node
	Pos      Pos
	from     string
	cname    string
	Mod      *Module
}
