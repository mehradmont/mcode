package lang

type Expr interface{ P() Pos }
type Stmt interface{ P() Pos }

type base struct{ Pos Pos }

func (b base) P() Pos { return b.Pos }

type (
	EInt struct {
		base
		V int64
	}
	EFloat struct {
		base
		V float64
	}
	EPart struct {
		Lit string
		X   Expr
		Fmt string
	}
	EStr struct {
		base
		Parts []EPart
	}
	EBool struct {
		base
		V bool
	}
	ENone struct{ base }
	EName struct {
		base
		Name string
	}
	EMe   struct{ base }
	EList struct {
		base
		Items []Expr
	}
	EMap struct {
		base
		Keys, Vals []Expr
	}
	ESet struct {
		base
		Items []Expr
	}
	ETuple struct {
		base
		Items []Expr
	}
	Arg struct {
		Name string
		X    Expr
		Pos  Pos
	}
	ECall struct {
		base
		Fn    Expr
		TArgs []TypeX
		Args  []Arg
	}
	EDot struct {
		base
		X    Expr
		Name string
		Safe bool
		NPos Pos
	}
	EIndex struct {
		base
		X, I Expr
	}
	ESlice struct {
		base
		X, A, B Expr
	}
	EUn struct {
		base
		Op string
		X  Expr
	}
	EBin struct {
		base
		Op   string
		L, R Expr
	}
	EChain struct {
		base
		Ops []string
		Xs  []Expr
	}
	ELambda struct {
		base
		Params []*Param
		Ret    TypeX
		X      Expr   // expression body
		Body   []Stmt // block body
		Name   string
	}
	EIf struct {
		base
		C, A, B Expr
	}
	EMatch struct {
		base
		X    Expr
		Arms []*MatchArm
	}
	MatchArm struct {
		Pos   Pos
		Pats  []Pattern
		Guard Expr
		X     Expr
		Body  []Stmt
		Else  bool
	}
	CompFor struct {
		Pos  Pos
		Vars []string
		Iter Expr
		Cond Expr
	}
	EComp struct {
		base
		Key, Elem Expr
		Fors      []CompFor
	}
	EUnwrap struct {
		base
		X Expr
	}
	ERange struct {
		base
		A, B Expr
		Excl bool
	}
	EIs struct {
		base
		X   Expr
		Pat Pattern
		Not bool
	}
	EAs struct {
		base
		X Expr
		T TypeX
	}
)

// Patterns
type Pattern interface{ P() Pos }
type (
	PWild struct{ base }
	PLit  struct {
		base
		X Expr
	}
	PRange struct {
		base
		A, B Expr
		Excl bool
	}
	PVariant struct {
		base
		Name string
		Mod  string
		Subs []Pattern
		Has  bool
	}
	PBind struct {
		base
		Name string
	}
	PNone  struct{ base }
	PTuple struct {
		base
		Subs []Pattern
	}
)

// Type expressions
type TypeX interface{ P() Pos }
type (
	TName struct {
		base
		Mod, Name string
		Args      []TypeX
	}
	TList struct {
		base
		Elem TypeX
	}
	TMap struct {
		base
		Key, Val TypeX
	}
	TSet struct {
		base
		Elem TypeX
	}
	TOpt struct {
		base
		Elem TypeX
	}
	TTuple struct {
		base
		Items []TypeX
	}
	TFunc struct {
		base
		Params []TypeX
		Ret    TypeX
	}
)

// Statements
type (
	SExpr struct {
		base
		X Expr
	}
	SAssign struct {
		base
		Target Expr
		Op     string
		X      Expr
		Doc    string
	}
	SLet struct {
		base
		Names []string
		NPos  []Pos
		Type  TypeX
		X     Expr
		Mut   bool
		Doc   string
	}
	SSay struct {
		base
		Args []Expr
	}
	SIf struct {
		base
		Cond Expr
		Then []Stmt
		Else []Stmt
	}
	SWhile struct {
		base
		Cond Expr
		Body []Stmt
	}
	SRepeat struct {
		base
		N    Expr
		Body []Stmt
	}
	SFor struct {
		base
		Vars []string
		VPos []Pos
		Iter Expr
		Step Expr
		Body []Stmt
	}
	SReturn struct {
		base
		X Expr
	}
	SBreak    struct{ base }
	SContinue struct{ base }
	STry      struct {
		base
		Body    []Stmt
		Var     string
		VPos    Pos
		Catch   []Stmt
		Has     bool
		Finally []Stmt
	}
	SFail struct {
		base
		X Expr
	}
	SAssert struct {
		base
		X    Expr
		Msg  Expr
		Text string
	}
	SFunc struct {
		base
		F *FuncDecl
	}
	SPass struct{ base }
)

type Param struct {
	Name string
	Pos  Pos
	Type TypeX
	Def  Expr
}

type FuncDecl struct {
	Name    string
	Pos     Pos
	TParams []string
	Params  []*Param
	Ret     TypeX
	Body    []Stmt
	Doc     string
	Static  bool
	// extern
	Extern string
	Lib    string

	Mod   *Module
	Owner *TypeDecl
	Ext   *ExtDecl
	// Insts caches the instances by key.
	insts map[string]*Inst
	impl  []string // implicit type params
}

type FieldDecl struct {
	Name string
	Pos  Pos
	Type TypeX
	Def  Expr
	Doc  string
}

type VariantDecl struct {
	Name   string
	Pos    Pos
	Fields []*FieldDecl
	Doc    string
}

type TypeDecl struct {
	Kind     string // "type", "choice", "interface", "alias"
	Name     string
	Pos      Pos
	TParams  []string
	Fields   []*FieldDecl
	Variants []*VariantDecl
	Methods  []*FuncDecl
	Is       []TypeX
	Alias    TypeX
	Doc      string
	Mod      *Module
	methods  map[string]*FuncDecl
}

type ExtDecl struct {
	Pos     Pos
	TParams []string
	Target  TypeX
	Methods []*FuncDecl
	Mod     *Module
}

type UseDecl struct {
	Pos   Pos
	Path  string
	Local bool // quoted path
	As    string
	Names []string
	NPos  []Pos
}

type TestDecl struct {
	Pos  Pos
	Name string
	Body []Stmt
}

type FileAST struct {
	Src     *Source
	Uses    []*UseDecl
	Funcs   []*FuncDecl
	Types   []*TypeDecl
	Exts    []*ExtDecl
	Tests   []*TestDecl
	Body    []Stmt
	Doc     string
	Diags   []*Diag
	HasRoot bool
}
