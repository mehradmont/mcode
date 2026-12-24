package lang

import (
	"fmt"
	"strings"
)

type parser struct {
	first    int // where the statement starts
	src      *Source
	toks     []Token
	i        int
	blockEnd bool // the last expression ended with an indented block
	noDo     int
	diags    []*Diag
	noColon  int
}

// Parse parses a source file. Errors are collected in FileAST.Diags.
func Parse(src *Source) *FileAST {
	f := &FileAST{Src: src}
	toks, err := Lex(src)
	if err != nil {
		f.Diags = append(f.Diags, err)
		return f
	}
	p := &parser{src: src, toks: toks}
	p.file(f)
	f.Diags = append(f.Diags, p.diags...)
	return f
}

func (p *parser) cur() *Token { return &p.toks[p.i] }
func (p *parser) peek(n int) *Token {
	if p.i+n < len(p.toks) {
		return &p.toks[p.i+n]
	}
	return &p.toks[len(p.toks)-1]
}
func (p *parser) next() *Token {
	t := &p.toks[p.i]
	if p.i < len(p.toks)-1 {
		p.i++
	}
	p.blockEnd = false
	return t
}
func (p *parser) isOp(s string) bool { t := p.cur(); return t.Kind == TOp && t.Text == s }
func (p *parser) isKw(s string) bool { t := p.cur(); return t.Kind == TKeyword && t.Text == s }
func (p *parser) opAt(n int, s string) bool {
	t := p.peek(n)
	return t.Kind == TOp && t.Text == s
}
func (p *parser) accept(s string) bool {
	t := p.cur()
	if (t.Kind == TOp || t.Kind == TKeyword) && t.Text == s {
		p.next()
		return true
	}
	return false
}

func (p *parser) fail(t *Token, format string, a ...any) {
	m, h, _ := strings.Cut(fmt.Sprintf(format, a...), "\n")
	panic(&Diag{Pos: t.Pos, End: t.End, Syntax: true, Msg: m, Hint: h})
}

func describe(t *Token) string {
	switch t.Kind {
	case TEOF:
		return "the end of the file"
	case TNewline:
		return "the end of the line"
	case TIndent:
		return "an indented block"
	case TDedent:
		return "the end of the block"
	case TStr:
		return "a text"
	case TInt, TFloat:
		return "the number " + t.Text
	}
	return "'" + t.Text + "'"
}

func (p *parser) expect(s, where string) *Token {
	t := p.cur()
	if (t.Kind == TOp || t.Kind == TKeyword) && t.Text == s {
		return p.next()
	}
	p.fail(t, "expected '%s' %s but found %s", s, where, describe(t))
	return nil
}

func (p *parser) ident(what string) *Token {
	t := p.cur()
	if t.Kind == TIdent {
		return p.next()
	}
	if t.Kind == TKeyword {
		p.fail(t, "'%s' is a reserved word and cannot be used as %s", t.Text, what)
	}
	p.fail(t, "expected %s but found %s", what, describe(t))
	return nil
}

// name after a dot may be a keyword
func (p *parser) member() *Token {
	t := p.cur()
	if t.Kind == TIdent || t.Kind == TKeyword {
		return p.next()
	}
	if t.Kind == TInt { // tuple.0
		return p.next()
	}
	p.fail(t, "expected a name after '.' but found %s", describe(t))
	return nil
}

func (p *parser) endStmt() {
	if p.blockEnd {
		p.blockEnd = false
		return
	}
	t := p.cur()
	switch t.Kind {
	case TNewline:
		p.next()
		return
	case TEOF, TDedent:
		return
	}
	if t.Kind == TOp && t.Text == ";" {
		p.fail(t, "Mcode does not need ';' - put each statement on its own line")
	}
	if t.Kind == TOp && t.Text == "=" {
		p.fail(t, "this cannot be given a value with '='")
	}
	if p.i > 0 {
		if b := &p.toks[p.i-1]; b.Kind == TIdent {
			if b.Text == "ask" {
				p.fail(b, "'ask' needs parentheses\nwrite: ask(\"your question\")")
			}
			if h := foreign[b.Text]; h != "" && p.i-1 == p.first {
				p.fail(b, "'%s' is not a word of Mcode\n%s", b.Text, h)
			}
		}
	}
	if t.Kind == TOp && t.Text == "?" {
		p.fail(t, "'?' cannot be used like this\nto choose between two values write: if a then b else c")
	}
	p.fail(t, "did not expect %s here", describe(t))
}

// foreign holds words of other languages and what to write instead.
var foreign = map[string]string{
	"def": "functions start with 'func': func hello(name)", "fun": "functions start with 'func': func hello(name)", "function": "functions start with 'func': func hello(name)", "fn": "functions start with 'func': func hello(name)",
	"class": "write 'type' to describe your own kind of value", "struct": "write 'type' to describe your own kind of value", "enum": "write 'choice' for a value that is one of several", "record": "write 'type' to describe your own kind of value",
	"import": "write 'use' to load a library: use math", "from": "write 'use' to load a library: use math", "include": "write 'use' to load a library: use math", "require": "write 'use' to load a library: use math",
	"print": "write: say \"hello\"", "echo": "write: say \"hello\"", "input": "write: ask(\"your question\")",
	"const": "write 'let' for a value that never changes: let x = 5", "int": "write the name first: var x: int = 5", "float": "write the name first: var x: float = 5", "string": "write the name first: var x: text = \"\"", "text": "write the name first: var x: text = \"\"", "bool": "write the name first: var x: bool = true",
	"raise": "write: fail error(\"what went wrong\")", "throw": "write: fail error(\"what went wrong\")", "switch": "write 'match'", "foreach": "write 'for'", "loop": "write 'while true' or 'repeat 10'", "unless": "write 'if not'", "delete": "lists and maps have the function 'remove'", "async": "use the library 'parallel' to do things at the same time", "await": "use the library 'parallel' to do things at the same time",
}

// recoverTo skips past the broken statement.
func (p *parser) skipStmt(start int) {
	if p.i < start {
		p.i = start
	}
	depth := 0
	// when the error happened inside nested blocks, compute the depth
	for j := start; j < p.i; j++ {
		switch p.toks[j].Kind {
		case TIndent:
			depth++
		case TDedent:
			depth--
		}
	}
	if depth < 0 {
		depth = 0
	}
	for {
		t := p.cur()
		if t.Kind == TEOF {
			return
		}
		if t.Kind == TIndent {
			depth++
		}
		if t.Kind == TDedent {
			if depth == 0 {
				return
			}
			depth--
			p.i++
			if depth == 0 {
				return
			}
			continue
		}
		if t.Kind == TNewline && depth == 0 {
			p.i++
			if p.cur().Kind != TIndent {
				return
			}
			continue
		}
		p.i++
	}
}

func (p *parser) guard(f func()) {
	start := p.i
	defer func() {
		if r := recover(); r != nil {
			d, ok := r.(*Diag)
			if !ok {
				panic(r)
			}
			p.diags = append(p.diags, d)
			p.noColon, p.noDo, p.blockEnd = 0, 0, false
			p.skipStmt(start)
			if p.i == start && p.cur().Kind != TEOF && p.cur().Kind != TDedent {
				p.i++
			}
		}
	}()
	f()
}

func (p *parser) file(f *FileAST) {
	for p.cur().Kind != TEOF && len(p.diags) < 50 {
		if p.cur().Kind == TNewline || p.cur().Kind == TDedent {
			p.next()
			continue
		}
		p.guard(func() {
			t := p.cur()
			if t.Kind == TIndent {
				p.fail(p.peek(1), "unexpected indentation")
			}
			doc := t.Doc
			if t.Kind == TKeyword {
				switch t.Text {
				case "use":
					f.Uses = append(f.Uses, p.useDecl()...)
					return
				case "func":
					if p.peek(1).Kind == TIdent {
						fd := p.funcDecl(false)
						fd.Doc = doc
						f.Funcs = append(f.Funcs, fd)
						return
					}
				case "extern":
					fd := p.externDecl()
					fd.Doc = doc
					f.Funcs = append(f.Funcs, fd)
					return
				case "type", "choice", "interface":
					td := p.typeDecl()
					td.Doc = doc
					f.Types = append(f.Types, td)
					return
				case "extend":
					f.Exts = append(f.Exts, p.extDecl())
					return
				}
			}
			if t.Kind == TIdent && t.Text == "test" && p.peek(1).Kind == TStr {
				p.next()
				n := p.next()
				name := ""
				for _, s := range n.Parts {
					name += s.Lit
				}
				f.Tests = append(f.Tests, &TestDecl{Pos: t.Pos, Name: name, Body: p.block("test")})
				return
			}
			f.Body = append(f.Body, p.stmt())
		})
	}
}

func (p *parser) useDecl() []*UseDecl {
	p.next()
	var out []*UseDecl
	for {
		t := p.cur()
		u := &UseDecl{Pos: t.Pos}
		if t.Kind == TStr {
			p.next()
			for _, s := range t.Parts {
				u.Path += s.Lit
			}
			u.Local = true
			u.Path = strings.TrimSuffix(u.Path, ".mcode")
			parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' || r == '\\' })
			if len(parts) == 0 {
				p.fail(t, "empty module path")
			}
			u.As = parts[len(parts)-1]
		} else {
			u.Path = p.ident("a library name").Text
			u.As = u.Path
		}
		if p.accept("as") {
			u.As = p.ident("a name").Text
		}
		out = append(out, u)
		if p.accept(":") {
			for {
				n := p.ident("a name")
				u.Names = append(u.Names, n.Text)
				u.NPos = append(u.NPos, n.Pos)
				if !p.accept(",") {
					break
				}
			}
			break
		}
		if !p.accept(",") {
			break
		}
	}
	p.endStmt()
	return out
}

func (p *parser) tparams() []string {
	var out []string
	if p.accept("<") {
		for {
			out = append(out, p.ident("a type parameter").Text)
			if !p.accept(",") {
				break
			}
		}
		p.expect(">", "after the type parameters")
	}
	return out
}

func (p *parser) params() []*Param {
	var out []*Param
	p.expect("(", "before the parameters")
	for !p.isOp(")") {
		n := p.ident("a parameter name")
		pr := &Param{Name: n.Text, Pos: n.Pos}
		if p.accept(":") {
			pr.Type = p.typeX()
		}
		if p.accept("=") {
			pr.Def = p.expr()
		}
		out = append(out, pr)
		if !p.accept(",") {
			break
		}
	}
	p.expect(")", "after the parameters")
	return out
}

func (p *parser) funcHead() *FuncDecl {
	p.expect("func", "")
	t := p.cur()
	name := ""
	if t.Kind == TIdent || t.Kind == TKeyword && p.opAt(1, "(") {
		p.next()
		name = t.Text
	} else {
		p.fail(t, "expected a function name but found %s", describe(t))
	}
	f := &FuncDecl{Name: name, Pos: t.Pos}
	f.TParams = p.tparams()
	f.Params = p.params()
	if p.accept("->") {
		f.Ret = p.typeX()
	}
	return f
}

func (p *parser) funcDecl(static bool) *FuncDecl {
	f := p.funcHead()
	f.Static = static
	if p.accept("=") {
		x := p.expr()
		f.Body = []Stmt{&SReturn{base{x.P()}, x}}
		p.endStmt()
		return f
	}
	f.Body = p.block("func")
	return f
}

func (p *parser) externDecl() *FuncDecl {
	p.next()
	f := p.funcHead()
	f.Extern = f.Name
	if p.accept("=") {
		t := p.next()
		if t.Kind != TStr || len(t.Parts) != 1 {
			p.fail(t, "expected the native name in quotes")
		}
		f.Extern = t.Parts[0].Lit
	}
	if t := p.cur(); t.Kind == TIdent && t.Text == "from" {
		p.fail(t, "write the name of the library after 'in': ... in \"user32\"")
	}
	if p.accept("in") {
		t := p.next()
		if t.Kind != TStr || len(t.Parts) != 1 {
			p.fail(t, "expected the library name in quotes")
		}
		f.Lib = strings.TrimSuffix(t.Parts[0].Lit, ".dll")
	}
	p.endStmt()
	return f
}

func (p *parser) typeDecl() *TypeDecl {
	k := p.next()
	n := p.ident("a type name")
	td := &TypeDecl{Kind: k.Text, Name: n.Text, Pos: n.Pos}
	td.TParams = p.tparams()
	if k.Text == "type" && p.accept("=") {
		td.Kind = "alias"
		td.Alias = p.typeX()
		p.endStmt()
		return td
	}
	if k.Text == "type" && p.isOp("(") {
		for _, pr := range p.params() {
			td.Fields = append(td.Fields, &FieldDecl{Name: pr.Name, Pos: pr.Pos, Type: pr.Type, Def: pr.Def})
		}
	}
	if p.accept("is") {
		for {
			td.Is = append(td.Is, p.typeX())
			if !p.accept(",") {
				break
			}
		}
	}
	if k.Text == "choice" && p.accept("=") {
		for {
			td.Variants = append(td.Variants, p.variant())
			if !p.accept(",") && !p.accept("|") {
				break
			}
		}
		p.endStmt()
		return td
	}
	p.accept(":")
	if p.cur().Kind != TNewline || p.peek(1).Kind != TIndent {
		if len(td.Fields) > 0 || k.Text == "type" {
			p.endStmt()
			return td
		}
		p.fail(p.cur(), "expected an indented block after '%s %s'", k.Text, n.Text)
	}
	p.next()
	p.next()
	for p.cur().Kind != TDedent && p.cur().Kind != TEOF {
		p.guard(func() { p.typeMember(td) })
	}
	if p.cur().Kind == TDedent {
		p.next()
	}
	return td
}

func (p *parser) variant() *VariantDecl {
	t := p.ident("a variant name")
	v := &VariantDecl{Name: t.Text, Pos: t.Pos, Doc: t.Doc}
	if p.accept("(") {
		for !p.isOp(")") {
			n := p.cur()
			if n.Kind == TIdent && p.opAt(1, ":") {
				p.next()
				p.next()
				v.Fields = append(v.Fields, &FieldDecl{Name: n.Text, Pos: n.Pos, Type: p.typeX()})
			} else {
				v.Fields = append(v.Fields, &FieldDecl{Name: fmt.Sprintf("_%d", len(v.Fields)), Pos: n.Pos, Type: p.typeX()})
			}
			if !p.accept(",") {
				break
			}
		}
		p.expect(")", "after the variant's values")
	}
	return v
}

func (p *parser) typeMember(td *TypeDecl) {
	t := p.cur()
	doc := t.Doc
	if t.Kind == TNewline {
		p.next()
		return
	}
	if t.Kind == TKeyword && t.Text == "pass" {
		p.next()
		p.endStmt()
		return
	}
	static := false
	if t.Kind == TKeyword && t.Text == "static" {
		p.next()
		static = true
	}
	if p.isKw("func") {
		var f *FuncDecl
		if td.Kind == "interface" {
			f = p.funcHead()
			p.endStmt()
		} else {
			f = p.funcDecl(static)
		}
		f.Doc = doc
		f.Owner = td
		td.Methods = append(td.Methods, f)
		return
	}
	if td.Kind == "choice" {
		for {
			v := p.variant()
			td.Variants = append(td.Variants, v)
			if !p.accept(",") {
				break
			}
		}
		p.endStmt()
		return
	}
	if td.Kind == "interface" {
		p.fail(t, "an interface can only contain 'func' signatures")
	}
	if t.Kind == TKeyword && (p.opAt(1, ":") || p.opAt(1, "=")) && t.Text != "me" && t.Text != "my" {
		p.next()
	} else {
		p.ident("a field name")
	}
	fd := &FieldDecl{Name: t.Text, Pos: t.Pos, Doc: doc}
	if p.accept(":") {
		fd.Type = p.typeX()
	}
	if p.accept("=") {
		fd.Def = p.expr()
	}
	if fd.Type == nil && fd.Def == nil {
		p.fail(t, "field '%s' needs a type, for example '%s: text'", t.Text, t.Text)
	}
	td.Fields = append(td.Fields, fd)
	p.endStmt()
}

func (p *parser) extDecl() *ExtDecl {
	t := p.next()
	e := &ExtDecl{Pos: t.Pos}
	e.TParams = p.tparams()
	e.Target = p.typeX()
	p.accept(":")
	if p.cur().Kind != TNewline || p.peek(1).Kind != TIndent {
		p.fail(p.cur(), "expected an indented block of functions after 'extend'")
	}
	p.next()
	p.next()
	for p.cur().Kind != TDedent && p.cur().Kind != TEOF {
		p.guard(func() {
			t := p.cur()
			var f *FuncDecl
			if t.Kind == TKeyword && t.Text == "extern" {
				f = p.externDecl()
			} else if t.Kind == TKeyword && t.Text == "static" {
				p.next()
				f = p.funcDecl(true)
			} else {
				f = p.funcDecl(false)
			}
			f.Doc = t.Doc
			f.Ext = e
			e.Methods = append(e.Methods, f)
		})
	}
	if p.cur().Kind == TDedent {
		p.next()
	}
	return e
}

// ---------------------------------------------------------------- types

func (p *parser) typeX() TypeX {
	t := p.cur()
	var x TypeX
	switch {
	case t.Kind == TOp && t.Text == "[":
		p.next()
		e := p.typeX()
		p.expect("]", "after the list's element type")
		x = &TList{base{t.Pos}, e}
	case t.Kind == TOp && t.Text == "{":
		p.next()
		k := p.typeX()
		if p.accept(":") {
			v := p.typeX()
			x = &TMap{base{t.Pos}, k, v}
		} else {
			x = &TSet{base{t.Pos}, k}
		}
		p.expect("}", "after the type")
	case t.Kind == TOp && t.Text == "(" || t.Kind == TKeyword && t.Text == "func":
		if t.Kind == TKeyword {
			p.next()
		}
		p.expect("(", "in the type")
		var items []TypeX
		for !p.isOp(")") {
			items = append(items, p.typeX())
			if !p.accept(",") {
				break
			}
		}
		p.expect(")", "after the types")
		if p.accept("->") {
			x = &TFunc{base{t.Pos}, items, p.typeX()}
			return x
		}
		if t.Kind == TKeyword {
			x = &TFunc{base{t.Pos}, items, nil}
		} else if len(items) == 1 {
			x = items[0]
		} else {
			x = &TTuple{base{t.Pos}, items}
		}
	case t.Kind == TIdent || t.Kind == TKeyword && t.Text == "none":
		p.next()
		n := &TName{base: base{t.Pos}, Name: t.Text}
		if p.isOp(".") && p.peek(1).Kind == TIdent {
			p.next()
			n.Mod = n.Name
			n.Name = p.next().Text
		}
		if p.isOp("<") {
			p.next()
			for {
				n.Args = append(n.Args, p.typeX())
				if !p.accept(",") {
					break
				}
			}
			if p.isOp(">>") { // split
				p.toks[p.i].Text = ">"
			} else {
				p.expect(">", "after the type arguments")
			}
		}
		x = n
	default:
		p.fail(t, "expected a type but found %s", describe(t))
	}
	for p.isOp("?") {
		p.next()
		x = &TOpt{base{t.Pos}, x}
	}
	return x
}

// ---------------------------------------------------------------- statements

func (p *parser) block(what string) []Stmt {
	t := p.cur()
	colon := p.accept(":")
	if !colon {
		colon = p.accept("then") || p.accept("do")
	}
	if p.cur().Kind == TNewline {
		if p.peek(1).Kind != TIndent {
			p.fail(t, "expected an indented block after '%s'", what)
		}
		p.next()
		p.next()
		var out []Stmt
		for p.cur().Kind != TDedent && p.cur().Kind != TEOF {
			if p.cur().Kind == TNewline {
				p.next()
				continue
			}
			p.guard(func() { out = append(out, p.stmt()) })
		}
		if p.cur().Kind == TDedent {
			p.next()
		}
		p.blockEnd = true
		return out
	}
	if !colon {
		if p.isOp("=") {
			p.fail(p.cur(), "'=' stores a value and cannot be used in a condition\nwrite '==' to compare")
		}
		if p.isOp("{") {
			p.fail(p.cur(), "Mcode has no { } around blocks\nput the block on new lines that start further to the right")
		}
		if p.cur().Kind == TIdent && (p.cur().Text == "then") {
			p.fail(p.cur(), "'then' is only for the short form: x = if a then b else c")
		}
		p.fail(t, "expected a new indented line after '%s' but found %s", what, describe(p.cur()))
	}
	return []Stmt{p.simple()}
}

// stmt parses a statement including its line end.
func (p *parser) stmt() Stmt {
	t := p.cur()
	p.first = p.i
	if t.Kind == TIndent {
		p.fail(p.peek(1), "unexpected indentation")
	}
	s := p.simple()
	p.endStmt()
	return s
}

func (p *parser) cond() Expr {
	p.noColon++
	p.noDo++
	x := p.expr()
	p.noColon--
	p.noDo--
	return x
}

func (p *parser) ifStmt() Stmt {
	t := p.next()
	c := p.cond()
	s := &SIf{base: base{t.Pos}, Cond: c}
	s.Then = p.block("if")
	blk := p.blockEnd
	// "else"/"elif" may follow on a new line
	if !blk && p.cur().Kind == TNewline && p.peek(1).Kind == TKeyword && (p.peek(1).Text == "else" || p.peek(1).Text == "elif") {
		p.next()
	}
	if p.isKw("elif") {
		s.Else = []Stmt{p.ifStmt()}
	} else if p.isKw("else") {
		p.next()
		if p.isKw("if") {
			s.Else = []Stmt{p.ifStmt()}
		} else if p.cur().Kind == TNewline || p.isOp(":") {
			s.Else = p.block("else")
		} else {
			s.Else = []Stmt{p.simple()}
		}
	} else {
		p.blockEnd = blk
	}
	return s
}

func (p *parser) names() (names []string, pos []Pos) {
	paren := p.accept("(")
	for {
		n := p.ident("a variable name")
		names = append(names, n.Text)
		pos = append(pos, n.Pos)
		if !p.accept(",") {
			break
		}
	}
	if paren {
		p.expect(")", "after the names")
	}
	return
}

// nested reads loop variables that may be split further: for (i, (a, b)) in pairs.
// The inner parts become 'let' lines at the start of the loop.
func (p *parser) nested() (names []string, pos []Pos, parts []Stmt) {
	paren := p.accept("(")
	for {
		if t := p.cur(); p.isOp("(") {
			hidden := fmt.Sprintf("$part%d_%d", t.Pos.Line, t.Pos.Col)
			names = append(names, hidden)
			pos = append(pos, t.Pos)
			in, ip, more := p.nested()
			parts = append(parts, &SLet{base: base{t.Pos}, Names: in, NPos: ip, X: &EName{base{t.Pos}, hidden}})
			parts = append(parts, more...)
		} else {
			n := p.ident("a variable name")
			names = append(names, n.Text)
			pos = append(pos, n.Pos)
		}
		if !p.accept(",") {
			break
		}
	}
	if paren {
		p.expect(")", "after the names")
	}
	return
}

func (p *parser) simple() Stmt {
	t := p.cur()
	b := base{t.Pos}
	if t.Kind == TKeyword {
		switch t.Text {
		case "let", "var":
			p.next()
			s := &SLet{base: b, Mut: t.Text == "var", Doc: t.Doc}
			s.Names, s.NPos = p.names()
			if p.accept(":") {
				s.Type = p.typeX()
			}
			if p.accept("=") {
				s.X = p.expr()
			} else if s.Type == nil || !s.Mut {
				p.fail(p.cur(), "expected '= value' after '%s %s'\nevery variable starts with a value, for example 0, \"\" or []", t.Text, s.Names[0])
			}
			return s
		case "say":
			p.next()
			s := &SSay{base: b}
			for p.cur().Kind != TNewline && p.cur().Kind != TEOF && p.cur().Kind != TDedent && !p.isKw("else") {
				s.Args = append(s.Args, p.expr())
				if !p.accept(",") {
					break
				}
			}
			return s
		case "if":
			return p.ifStmt()
		case "while":
			p.next()
			c := p.cond()
			return &SWhile{b, c, p.block("while")}
		case "repeat":
			p.next()
			var n Expr
			if p.cur().Kind != TNewline && !p.isOp(":") {
				n = p.cond()
				if t := p.cur(); t.Kind == TIdent && t.Text == "times" {
					p.next()
				}
			}
			return &SRepeat{b, n, p.block("repeat")}
		case "for":
			p.next()
			s := &SFor{base: b}
			var parts []Stmt
			s.Vars, s.VPos, parts = p.nested()
			p.expect("in", "after the loop variable")
			s.Iter = p.cond()
			if t := p.cur(); t.Kind == TIdent && t.Text == "by" {
				p.next()
				s.Step = p.cond()
			}
			s.Body = append(parts, p.block("for")...)
			return s
		case "match":
			x := p.matchExpr(true)
			return &SExpr{b, x}
		case "return":
			p.next()
			s := &SReturn{base: b}
			if k := p.cur().Kind; k != TNewline && k != TEOF && k != TDedent && !p.isKw("else") {
				s.X = p.exprTuple()
			}
			return s
		case "break":
			p.next()
			return &SBreak{b}
		case "continue":
			p.next()
			return &SContinue{b}
		case "pass":
			p.next()
			return &SPass{b}
		case "fail":
			p.next()
			return &SFail{b, p.expr()}
		case "assert":
			p.next()
			s := &SAssert{base: b}
			start := p.i
			s.X = p.expr()
			s.Text = p.srcText(start, p.i)
			if p.accept(",") {
				s.Msg = p.expr()
			}
			return s
		case "try":
			p.next()
			s := &STry{base: b}
			s.Body = p.block("try")
			if p.cur().Kind == TNewline && p.peek(1).Kind == TKeyword && (p.peek(1).Text == "catch" || p.peek(1).Text == "finally") {
				p.next()
			}
			if p.accept("catch") {
				s.Has = true
				if p.cur().Kind == TIdent {
					n := p.next()
					s.Var, s.VPos = n.Text, n.Pos
				}
				s.Catch = p.block("catch")
			}
			if p.isKw("finally") {
				p.next()
				s.Finally = p.block("finally")
			}
			if !s.Has && s.Finally == nil {
				p.fail(t, "'try' needs a 'catch' or 'finally' block")
			}
			p.blockEnd = true
			return s
		case "func":
			if p.peek(1).Kind == TIdent {
				f := p.funcDecl(false)
				p.blockEnd = true
				return &SFunc{b, f}
			}
		case "else", "elif":
			if t.Text == "elif" {
				p.fail(t, "'elif' is written 'else if' in Mcode")
			}
			p.fail(t, "'%s' without a matching 'if' (check the indentation)", t.Text)
		case "catch", "finally":
			p.fail(t, "'%s' without a matching 'try' (check the indentation)", t.Text)
		case "use", "type", "choice", "interface", "extend", "extern":
			p.fail(t, "'%s' is only allowed at the top level of a file", t.Text)
		}
	}
	x := p.expr()
	if p.isOp(",") { // a, b = b, a
		items := []Expr{x}
		for p.accept(",") {
			items = append(items, p.expr())
		}
		x = &ETuple{b, items}
		if !p.isOp("=") {
			p.fail(p.cur(), "expected '=' after the list of names")
		}
	}
	if p.isOp(":") && p.noColon == 0 {
		if n, ok := x.(*EName); ok { // name: type = value
			p.next()
			s := &SLet{base: b, Names: []string{n.Name}, NPos: []Pos{n.Pos}, Mut: true, Doc: t.Doc}
			s.Type = p.typeX()
			if p.accept("=") {
				s.X = p.expr()
			}
			return s
		}
	}
	o := p.cur()
	if o.Kind == TOp {
		switch o.Text {
		case "=", "+=", "-=", "*=", "/=", "//=", "%=", "**=", "<<=", ">>=":
			switch x.(type) {
			case *EName, *EDot, *EIndex, *ETuple:
			default:
				p.fail(t, "this cannot be assigned to")
			}
			p.next()
			return &SAssign{b, x, o.Text, p.exprTuple(), t.Doc}
		}
	}
	return &SExpr{b, x}
}

func (p *parser) srcText(a, b int) string {
	if a >= b {
		return ""
	}
	s, e := p.toks[a], p.toks[b-1]
	lines := strings.Split(strings.ReplaceAll(p.src.Text, "\r\n", "\n"), "\n")
	if s.Pos.Line != e.Pos.Line || s.Pos.Line > len(lines) {
		return "condition"
	}
	r := []rune(lines[s.Pos.Line-1])
	from, to := s.Pos.Col-1, e.End-1
	if from < 0 || to > len(r) || from > to {
		return "condition"
	}
	return string(r[from:to])
}

func (p *parser) exprTuple() Expr {
	x := p.expr()
	if p.isOp(",") {
		items := []Expr{x}
		for p.accept(",") {
			items = append(items, p.expr())
		}
		return &ETuple{base{x.P()}, items}
	}
	return x
}

// ---------------------------------------------------------------- expressions

func (p *parser) expr() Expr {
	x := p.orExpr()
	for p.isOp("|>") {
		o := p.next()
		f := p.orExpr()
		if c, ok := f.(*ECall); ok {
			c.Args = append([]Arg{{X: x, Pos: x.P()}}, c.Args...)
			x = c
		} else {
			x = &ECall{base: base{o.Pos}, Fn: f, Args: []Arg{{X: x, Pos: x.P()}}}
		}
	}
	return x
}

func (p *parser) orExpr() Expr {
	x := p.andExpr()
	for p.isKw("or") {
		o := p.next()
		x = &EBin{base{o.Pos}, "or", x, p.andExpr()}
	}
	return x
}

func (p *parser) andExpr() Expr {
	x := p.notExpr()
	for p.isKw("and") {
		o := p.next()
		x = &EBin{base{o.Pos}, "and", x, p.notExpr()}
	}
	return x
}

func (p *parser) notExpr() Expr {
	if p.isKw("not") {
		o := p.next()
		return &EUn{base{o.Pos}, "not", p.notExpr()}
	}
	return p.cmpExpr()
}

func (p *parser) cmpExpr() Expr {
	x := p.rangeExpr()
	var ops []string
	xs := []Expr{x}
	var first Pos
	for {
		t := p.cur()
		if t.Kind == TOp {
			switch t.Text {
			case "==", "!=", "<", ">", "<=", ">=":
				p.next()
				if len(ops) == 0 {
					first = t.Pos
				}
				ops = append(ops, t.Text)
				xs = append(xs, p.rangeExpr())
				continue
			}
		}
		if t.Kind == TKeyword && t.Text == "in" || t.Kind == TKeyword && t.Text == "not" && p.peek(1).Kind == TKeyword && p.peek(1).Text == "in" {
			not := t.Text == "not"
			p.next()
			if not {
				p.next()
			}
			x = p.joinCmp(first, ops, xs)
			var r Expr = &EBin{base{t.Pos}, "in", x, p.rangeExpr()}
			if not {
				r = &EUn{base{t.Pos}, "not", r}
			}
			xs, ops = []Expr{r}, nil
			continue
		}
		if t.Kind == TKeyword && t.Text == "is" {
			p.next()
			not := p.accept("not")
			x = p.joinCmp(first, ops, xs)
			r := &EIs{base{t.Pos}, x, p.pattern(), not}
			xs, ops = []Expr{r}, nil
			continue
		}
		break
	}
	return p.joinCmp(first, ops, xs)
}

func (p *parser) joinCmp(pos Pos, ops []string, xs []Expr) Expr {
	switch len(ops) {
	case 0:
		return xs[0]
	case 1:
		return &EBin{base{pos}, ops[0], xs[0], xs[1]}
	}
	return &EChain{base{pos}, ops, xs}
}

func (p *parser) rangeExpr() Expr {
	x := p.binary(0)
	if p.isOp("..") || p.isOp("..<") {
		o := p.next()
		return &ERange{base{o.Pos}, x, p.binary(0), o.Text == "..<"}
	}
	return x
}

var binPrec = map[string]int{"|": 1, "^": 2, "&": 3, "<<": 4, ">>": 4, "+": 5, "-": 5, "*": 6, "/": 6, "//": 6, "%": 6}

func (p *parser) binary(min int) Expr {
	x := p.unary()
	for {
		t := p.cur()
		pr, ok := binPrec[t.Text]
		if t.Kind != TOp || !ok || pr <= min {
			return x
		}
		p.next()
		r := p.binary(pr)
		x = &EBin{base{t.Pos}, t.Text, x, r}
	}
}

func (p *parser) unary() Expr {
	t := p.cur()
	if t.Kind == TOp && (t.Text == "-" || t.Text == "~" || t.Text == "+") {
		p.next()
		x := p.unary()
		if t.Text == "+" {
			return x
		}
		if t.Text == "-" {
			switch v := x.(type) {
			case *EInt:
				return &EInt{base{t.Pos}, -v.V}
			case *EFloat:
				return &EFloat{base{t.Pos}, -v.V}
			}
		}
		return &EUn{base{t.Pos}, t.Text, x}
	}
	if t.Kind == TOp && t.Text == "!" {
		p.fail(t, "Mcode uses the word 'not' instead of '!'")
	}
	x := p.postfix(p.primary())
	if p.isOp("**") {
		o := p.next()
		return &EBin{base{o.Pos}, "**", x, p.unary()}
	}
	return x
}

func (p *parser) args(end string) []Arg {
	var out []Arg
	save, saveDo := p.noColon, p.noDo
	p.noColon, p.noDo = 0, 0
	for !p.isOp(end) {
		t := p.cur()
		a := Arg{Pos: t.Pos}
		if (t.Kind == TIdent || t.Kind == TKeyword) && (p.opAt(1, ":") || p.opAt(1, "=")) {
			p.next()
			p.next()
			a.Name = t.Text
		}
		a.X = p.expr()
		out = append(out, a)
		if !p.accept(",") {
			break
		}
	}
	p.noColon, p.noDo = save, saveDo
	p.expect(end, "to close the arguments")
	return out
}

func (p *parser) postfix(x Expr) Expr {
	for {
		t := p.cur()
		if t.Kind == TKeyword {
			if t.Text == "as" {
				p.next()
				x = &EAs{base{t.Pos}, x, p.typeX()}
				continue
			}
			if t.Text == "do" && p.noDo == 0 {
				var c *ECall
				switch v := x.(type) {
				case *ECall:
					c = v
				case *EName, *EDot:
					c = &ECall{base: base{x.P()}, Fn: x}
				default:
					return x
				}
				p.next()
				l := &ELambda{base: base{t.Pos}}
				if p.cur().Kind == TIdent {
					for {
						n := p.ident("a parameter name")
						pr := &Param{Name: n.Text, Pos: n.Pos}
						if p.isOp(":") && p.peek(1).Kind != TNewline {
							p.next()
							pr.Type = p.typeX()
						}
						l.Params = append(l.Params, pr)
						if !p.accept(",") {
							break
						}
					}
				}
				if p.cur().Kind != TNewline && !p.isOp(":") {
					p.fail(p.cur(), "expected a new indented line after 'do'\ninside (...) use a short function such as x -> ..., or store the 'do' block in a variable first")
				}
				l.Body = p.block("do")
				c.Args = append(c.Args, Arg{X: l, Pos: t.Pos})
				return c
			}
			return x
		}
		if t.Kind != TOp {
			return x
		}
		switch t.Text {
		case "(":
			p.next()
			x = &ECall{base: base{x.P()}, Fn: x, Args: p.args(")")}
		case "[":
			if t.Space && p.noColon == 0 && false {
				return x
			}
			p.next()
			save, saveDo := p.noColon, p.noDo
			p.noColon, p.noDo = 1, 0
			var a, b Expr
			if !p.isOp(":") {
				a = p.expr()
			}
			if p.accept(":") {
				if !p.isOp("]") {
					b = p.expr()
				}
				x = &ESlice{base{t.Pos}, x, a, b}
			} else {
				x = &EIndex{base{t.Pos}, x, a}
			}
			p.noColon, p.noDo = save, saveDo
			p.expect("]", "after the index")
		case ".", "?.":
			p.next()
			n := p.member()
			if n.Kind == TFloat {
				p.fail(n, "use separate steps for nested tuple access")
			}
			x = &EDot{base{t.Pos}, x, n.Text, t.Text == "?.", n.Pos}
		case "!":
			p.next()
			x = &EUnwrap{base{t.Pos}, x}
		case "<":
			// Name<int>(...) : generic arguments
			switch x.(type) {
			case *EName, *EDot:
			default:
				return x
			}
			if t.Space {
				return x
			}
			save := p.i
			var targs []TypeX
			ok := func() (ok bool) {
				defer func() {
					if r := recover(); r != nil {
						if _, isD := r.(*Diag); !isD {
							panic(r)
						}
						ok = false
					}
				}()
				p.next()
				for {
					targs = append(targs, p.typeX())
					if !p.accept(",") {
						break
					}
				}
				return p.accept(">") && p.isOp("(")
			}()
			if !ok {
				p.i = save
				return x
			}
			p.next()
			x = &ECall{base: base{x.P()}, Fn: x, TArgs: targs, Args: p.args(")")}
		default:
			return x
		}
	}
}

// lambdaAhead checks for "(a, b) ->" starting at "(".
func (p *parser) lambdaAhead() bool {
	d := 0
	for j := p.i; j < len(p.toks); j++ {
		t := &p.toks[j]
		if t.Kind == TOp {
			switch t.Text {
			case "(", "[", "{":
				d++
			case ")", "]", "}":
				d--
				if d == 0 {
					n := &p.toks[j+1]
					return n.Kind == TOp && n.Text == "->"
				}
			}
		}
		if t.Kind == TNewline || t.Kind == TEOF {
			return false
		}
	}
	return false
}

func (p *parser) lambdaBody(l *ELambda) Expr {
	if p.cur().Kind == TNewline && p.peek(1).Kind == TIndent {
		l.Body = p.block("->")
		return l
	}
	l.X = p.expr()
	if o := p.cur(); o.Kind == TOp && (o.Text == "=" || len(o.Text) > 1 && o.Text[len(o.Text)-1] == '=' && o.Text[0] != '=' && o.Text[0] != '!' && o.Text != "<=" && o.Text != ">=") {
		p.next()
		l.Body = []Stmt{&SAssign{base{o.Pos}, l.X, o.Text, p.expr(), ""}}
		l.X = nil
	}
	return l
}

func (p *parser) primary() Expr {
	t := p.cur()
	b := base{t.Pos}
	switch t.Kind {
	case TInt:
		p.next()
		return &EInt{b, t.Int}
	case TFloat:
		p.next()
		return &EFloat{b, t.Flt}
	case TStr:
		p.next()
		return p.strExpr(t)
	case TIdent:
		p.next()
		if p.isOp("->") {
			p.next()
			return p.lambdaBody(&ELambda{base: b, Params: []*Param{{Name: t.Text, Pos: t.Pos}}})
		}
		return &EName{b, t.Text}
	case TKeyword:
		switch t.Text {
		case "true", "false":
			p.next()
			return &EBool{b, t.Text == "true"}
		case "none":
			p.next()
			return &ENone{b}
		case "me":
			p.next()
			return &EMe{b}
		case "my":
			p.next()
			if !p.isOp(".") {
				p.fail(p.cur(), "'my' is followed by a field, like 'my.name' (use 'me' for the whole object)")
			}
			return &EMe{b}
		case "if":
			p.next()
			c := p.expr()
			p.expect("then", "in the 'if' expression")
			a := p.expr()
			if p.cur().Kind == TNewline {
				p.fail(p.cur(), "an 'if' expression needs 'else'")
			}
			p.expect("else", "in the 'if' expression")
			return &EIf{b, c, a, p.expr()}
		case "match":
			return p.matchExpr(false)
		case "not":
			return p.notExpr()
		case "func":
			p.next()
			l := &ELambda{base: b, Params: p.params()}
			if p.accept("->") {
				l.Ret = p.typeX()
			}
			l.Body = p.block("func")
			return l
		}
		p.fail(t, "did not expect the word '%s' here", t.Text)
	case TOp:
		switch t.Text {
		case "(":
			if p.lambdaAhead() {
				l := &ELambda{base: b, Params: p.params()}
				p.expect("->", "")
				return p.lambdaBody(l)
			}
			p.next()
			save, saveDo := p.noColon, p.noDo
			p.noColon, p.noDo = 0, 0
			if p.isOp(")") {
				p.fail(p.cur(), "empty parentheses have no value")
			}
			x := p.expr()
			if p.isOp(",") {
				items := []Expr{x}
				for p.accept(",") {
					if p.isOp(")") {
						break
					}
					items = append(items, p.expr())
				}
				x = &ETuple{b, items}
			}
			p.noColon, p.noDo = save, saveDo
			p.expect(")", "to close the parentheses")
			if r, ok := x.(*ERange); ok {
				return r
			}
			return x
		case "[":
			return p.listLit()
		case "{":
			return p.mapLit()
		}
	}
	p.fail(t, "expected a value but found %s", describe(t))
	return nil
}

func (p *parser) compFors() []CompFor {
	var out []CompFor
	for p.isKw("for") {
		t := p.next()
		c := CompFor{Pos: t.Pos}
		for {
			c.Vars = append(c.Vars, p.ident("a variable name").Text)
			if !p.accept(",") {
				break
			}
		}
		p.expect("in", "after the loop variable")
		c.Iter = p.orExpr()
		if p.accept("if") {
			c.Cond = p.orExpr()
		}
		out = append(out, c)
	}
	return out
}

func (p *parser) listLit() Expr {
	t := p.next()
	b := base{t.Pos}
	save, saveDo := p.noColon, p.noDo
	p.noColon, p.noDo = 0, 0
	defer func() { p.noColon, p.noDo = save, saveDo }()
	l := &EList{base: b}
	for !p.isOp("]") {
		x := p.expr()
		if p.isKw("for") && len(l.Items) == 0 {
			f := p.compFors()
			p.expect("]", "to close the list")
			return &EComp{base: b, Elem: x, Fors: f}
		}
		l.Items = append(l.Items, x)
		if !p.accept(",") {
			break
		}
	}
	p.expect("]", "to close the list")
	return l
}

func (p *parser) mapLit() Expr {
	t := p.next()
	b := base{t.Pos}
	save, saveDo := p.noColon, p.noDo
	p.noColon, p.noDo = 0, 0
	defer func() { p.noColon, p.noDo = save, saveDo }()
	m := &EMap{base: b}
	if p.accept(":") {
		p.expect("}", "")
		return m
	}
	first := true
	for !p.isOp("}") {
		k := p.expr()
		if first && !p.isOp(":") { // a set
			if p.isKw("for") {
				f := p.compFors()
				p.expect("}", "to close the set")
				c := &EComp{base: b, Elem: k, Fors: f}
				return &ECall{base: b, Fn: &EName{b, "to_set"}, Args: []Arg{{X: c, Pos: t.Pos}}}
			}
			s := &ESet{base: b, Items: []Expr{k}}
			for p.accept(",") {
				if p.isOp("}") {
					break
				}
				s.Items = append(s.Items, p.expr())
			}
			p.expect("}", "to close the set")
			return s
		}
		p.expect(":", "between the key and the value")
		v := p.expr()
		if first && p.isKw("for") {
			f := p.compFors()
			p.expect("}", "to close the map")
			return &EComp{base: b, Key: k, Elem: v, Fors: f}
		}
		first = false
		m.Keys = append(m.Keys, k)
		m.Vals = append(m.Vals, v)
		if !p.accept(",") {
			break
		}
	}
	p.expect("}", "to close the map")
	return m
}

func (p *parser) strExpr(t *Token) Expr {
	s := &EStr{base: base{t.Pos}}
	for _, part := range t.Parts {
		if !part.IsEx {
			s.Parts = append(s.Parts, EPart{Lit: part.Lit})
			continue
		}
		sub := &parser{src: p.src, toks: lexSub(p.src, part.Expr, part.Pos)}
		x := sub.expr()
		if sub.cur().Kind != TEOF {
			p.fail(sub.cur(), "did not expect %s inside {...} (write {{ for a literal brace)", describe(sub.cur()))
		}
		s.Parts = append(s.Parts, EPart{X: x, Fmt: part.Fmt})
	}
	return s
}

func (p *parser) matchExpr(stmt bool) Expr {
	t := p.next()
	m := &EMatch{base: base{t.Pos}, X: p.cond()}
	p.accept(":")
	if p.cur().Kind != TNewline || p.peek(1).Kind != TIndent {
		p.fail(p.cur(), "expected indented cases after 'match'")
	}
	p.next()
	p.next()
	for p.cur().Kind != TDedent && p.cur().Kind != TEOF {
		if p.cur().Kind == TNewline {
			p.next()
			continue
		}
		p.guard(func() {
			a := &MatchArm{Pos: p.cur().Pos}
			if p.isKw("else") {
				p.next()
				a.Else = true
			} else {
				for {
					a.Pats = append(a.Pats, p.pattern())
					if !p.accept(",") {
						break
					}
				}
				if p.accept("if") {
					p.noColon++
					a.Guard = p.expr()
					p.noColon--
				}
			}
			m.Arms = append(m.Arms, a)
			if p.isOp("->") || p.isOp(":") || p.isOp("=>") {
				p.next()
				if p.cur().Kind == TNewline {
					if p.peek(1).Kind != TIndent {
						p.fail(p.cur(), "expected something after '->'")
					}
					p.i--
					p.toks[p.i].Text = ":"
					a.Body = p.block("->")
					p.endStmt()
					return
				}
				if stmt {
					a.Body = []Stmt{p.simple()}
				} else {
					if p.isKw("fail") || p.isKw("return") {
						a.Body = []Stmt{p.simple()}
					} else {
						a.X = p.expr()
					}
				}
				p.endStmt()
				return
			}
			if p.cur().Kind == TNewline && p.peek(1).Kind == TIndent {
				a.Body = p.block("match case")
				p.endStmt()
				return
			}
			p.fail(p.cur(), "expected '->' after the pattern but found %s", describe(p.cur()))
		})
	}
	if p.cur().Kind == TDedent {
		p.next()
	}
	p.blockEnd = true
	return m
}

func (p *parser) pattern() Pattern {
	t := p.cur()
	b := base{t.Pos}
	switch t.Kind {
	case TInt, TFloat, TStr:
		x := p.primary()
		return p.patRange(b, x)
	case TOp:
		if t.Text == "-" {
			x := p.unary()
			return p.patRange(b, x)
		}
		if t.Text == "(" {
			p.next()
			pt := &PTuple{base: b}
			for !p.isOp(")") {
				pt.Subs = append(pt.Subs, p.pattern())
				if !p.accept(",") {
					break
				}
			}
			p.expect(")", "after the pattern")
			return pt
		}
	case TKeyword:
		switch t.Text {
		case "none":
			p.next()
			return &PNone{b}
		case "true", "false":
			return &PLit{b, p.primary()}
		}
	case TIdent:
		p.next()
		if t.Text == "_" {
			return &PWild{b}
		}
		v := &PVariant{base: b, Name: t.Text}
		for p.isOp(".") {
			p.next()
			if v.Mod != "" {
				v.Mod += "."
			}
			v.Mod += v.Name
			v.Name = p.ident("a variant name").Text
		}
		if p.accept("(") {
			v.Has = true
			for !p.isOp(")") {
				v.Subs = append(v.Subs, p.pattern())
				if !p.accept(",") {
					break
				}
			}
			p.expect(")", "after the pattern")
		}
		return v
	}
	p.fail(t, "expected a pattern but found %s", describe(t))
	return nil
}

func (p *parser) patRange(b base, x Expr) Pattern {
	if p.isOp("..") || p.isOp("..<") {
		o := p.next()
		var y Expr
		if p.isOp("-") {
			y = p.unary()
		} else {
			y = p.primary()
		}
		return &PRange{b, x, y, o.Text == "..<"}
	}
	return &PLit{b, x}
}
