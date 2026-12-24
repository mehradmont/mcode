// Package lang implements the Mcode front end (lexer, parser, type
// elaboration) and the C code generator.
package lang

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Tok int

const (
	TEOF Tok = iota
	TNewline
	TIndent
	TDedent
	TIdent
	TKeyword
	TInt
	TFloat
	TStr
	TOp
)

// Pos is a source position.
type Pos struct {
	File *Source
	Line int
	Col  int
}

func (p Pos) String() string {
	if p.File == nil {
		return "?"
	}
	return fmt.Sprintf("%s:%d:%d", p.File.Name, p.Line, p.Col)
}

// Source is one source file.
type Source struct {
	Name string // display name
	Path string // absolute path, or "std:name"
	Text string
}

// Diag is a compile error or warning.
type Diag struct {
	Pos  Pos
	End  int // end column (exclusive), 0 if unknown
	Msg  string
	Hint string
	Warn bool
	// Syntax marks a mistake in the writing; later errors may only follow from it.
	Syntax bool
}

func (d *Diag) Error() string { return d.Pos.String() + ": " + d.Msg }

// StrPart is a literal piece or an interpolated expression of a string.
type StrPart struct {
	Lit  string
	Expr string // source text of the expression
	Fmt  string
	Pos  Pos
	IsEx bool
}

type Token struct {
	Kind  Tok
	Text  string
	Pos   Pos
	End   int
	Int   int64
	Flt   float64
	Parts []StrPart
	Space bool // preceded by whitespace
	Doc   string
}

var keywords = map[string]bool{
	"use": true, "as": true, "let": true, "var": true, "func": true, "type": true,
	"choice": true, "interface": true, "extend": true, "extern": true, "if": true, "elif": true,
	"else": true, "then": true, "for": true, "in": true, "while": true, "repeat": true,
	"match": true, "return": true, "break": true, "continue": true, "try": true, "catch": true,
	"finally": true, "fail": true, "and": true, "or": true, "not": true, "is": true, "do": true,
	"true": true, "false": true, "none": true, "say": true, "me": true, "my": true,
	"static": true, "assert": true, "pass": true,
}

type lexer struct {
	src    *Source
	s      string
	i      int
	line   int
	lineAt int // byte offset of current line start
	colOff int
	depth  int
	ind    []int
	toks   []Token
	doc    []string
	sub    bool
}

func lexFail(p Pos, format string, a ...any) {
	panic(&Diag{Pos: p, Syntax: true, Msg: fmt.Sprintf(format, a...)})
}

func (l *lexer) pos() Pos {
	return Pos{l.src, l.line, utf8.RuneCountInString(l.s[l.lineAt:l.i]) + 1 + l.colOff}
}

func (l *lexer) add(k Tok, text string, p Pos, space bool) *Token {
	t := Token{Kind: k, Text: text, Pos: p, Space: space, End: l.pos().Col}
	if k != TNewline && k != TIndent && k != TDedent && len(l.doc) > 0 {
		t.Doc = strings.Join(l.doc, "\n")
		l.doc = nil
	}
	l.toks = append(l.toks, t)
	return &l.toks[len(l.toks)-1]
}

// Lex converts source text to tokens.
func Lex(src *Source) (toks []Token, err *Diag) {
	defer func() {
		if r := recover(); r != nil {
			if d, ok := r.(*Diag); ok {
				err = d
				return
			}
			panic(r)
		}
	}()
	text := strings.TrimPrefix(src.Text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	l := &lexer{src: src, s: text, line: 1, ind: []int{0}}
	l.run()
	return l.toks, nil
}

func lexSub(src *Source, text string, p Pos) []Token {
	l := &lexer{src: src, s: text, line: p.Line, colOff: p.Col - 1, ind: []int{0}, sub: true, depth: 1}
	l.run()
	return l.toks
}

var ops3 = []string{"..<", "**=", "//=", "<<=", ">>="}
var ops2 = []string{"->", "=>", "==", "!=", "<=", ">=", "..", "**", "//", "+=", "-=", "*=", "/=", "%=", "|>", "<<", ">>", "?.", "&&", "||"}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isIdentPart(r rune) bool {
	return r == '_' || r == '\u200c' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
}

func (l *lexer) run() {
	atLineStart := !l.sub
	for {
		if atLineStart && l.depth == 0 {
			if !l.indentation() {
				break
			}
			atLineStart = false
		}
		space := false
		for l.i < len(l.s) && (l.s[l.i] == ' ' || l.s[l.i] == '\t') {
			l.i++
			space = true
		}
		if l.i >= len(l.s) {
			break
		}
		c := l.s[l.i]
		if c == '#' {
			for l.i < len(l.s) && l.s[l.i] != '\n' {
				l.i++
			}
			continue
		}
		if c == '\n' {
			p := l.pos()
			l.i++
			if l.depth > 0 {
				l.line++
				l.lineAt = l.i
				l.colOff = 0
				continue
			}
			if l.continues() {
				l.line++
				l.lineAt = l.i
				continue
			}
			if n := len(l.toks); n > 0 && l.toks[n-1].Kind != TNewline && l.toks[n-1].Kind != TIndent && l.toks[n-1].Kind != TDedent {
				l.toks = append(l.toks, Token{Kind: TNewline, Text: "\n", Pos: p, End: p.Col + 1})
			}
			l.line++
			l.lineAt = l.i
			atLineStart = true
			continue
		}
		l.token(c, space)
	}
	if !l.sub {
		p := l.pos()
		if n := len(l.toks); n > 0 && l.toks[n-1].Kind != TNewline && l.toks[n-1].Kind != TDedent {
			l.toks = append(l.toks, Token{Kind: TNewline, Text: "\n", Pos: p})
		}
		for len(l.ind) > 1 {
			l.ind = l.ind[:len(l.ind)-1]
			l.toks = append(l.toks, Token{Kind: TDedent, Pos: p})
		}
	}
	l.toks = append(l.toks, Token{Kind: TEOF, Pos: l.pos()})
}

// continues reports whether the next significant line starts with a
// continuation token (".method" or "|>").
func (l *lexer) continues() bool {
	j := l.i
	for j < len(l.s) {
		for j < len(l.s) && (l.s[j] == ' ' || l.s[j] == '\t') {
			j++
		}
		if j >= len(l.s) {
			return false
		}
		if l.s[j] == '\n' {
			return false
		}
		if l.s[j] == '#' {
			return false
		}
		if l.s[j] == '.' && j+1 < len(l.s) && l.s[j+1] != '.' && !unicode.IsDigit(rune(l.s[j+1])) {
			return true
		}
		return strings.HasPrefix(l.s[j:], "|>") || strings.HasPrefix(l.s[j:], "?.")
	}
	return false
}

func (l *lexer) indentation() bool {
	for {
		w := 0
		j := l.i
		for j < len(l.s) && (l.s[j] == ' ' || l.s[j] == '\t') {
			if l.s[j] == '\t' {
				w = (w/4 + 1) * 4
			} else {
				w++
			}
			j++
		}
		if j >= len(l.s) {
			l.i = j
			return false
		}
		if l.s[j] == '\n' {
			l.i = j + 1
			l.line++
			l.lineAt = l.i
			l.doc = nil
			continue
		}
		if l.s[j] == '#' {
			k := j
			for k < len(l.s) && l.s[k] != '\n' {
				k++
			}
			if strings.HasPrefix(l.s[j:k], "##") {
				l.doc = append(l.doc, strings.TrimSpace(strings.TrimLeft(l.s[j:k], "#")))
			} else {
				l.doc = nil
			}
			if k >= len(l.s) {
				l.i = k
				return false
			}
			l.i = k + 1
			l.line++
			l.lineAt = l.i
			continue
		}
		l.i = j
		p := l.pos()
		cur := l.ind[len(l.ind)-1]
		if w > cur {
			l.ind = append(l.ind, w)
			l.toks = append(l.toks, Token{Kind: TIndent, Pos: p})
		} else {
			for w < l.ind[len(l.ind)-1] {
				l.ind = l.ind[:len(l.ind)-1]
				l.toks = append(l.toks, Token{Kind: TDedent, Pos: p})
			}
			if w != l.ind[len(l.ind)-1] {
				lexFail(p, "this line's indentation does not match any block above it")
			}
		}
		return true
	}
}

func (l *lexer) token(c byte, space bool) {
	p := l.pos()
	if c == '"' || c == '\'' {
		l.str(c, p, space)
		return
	}
	if c >= '0' && c <= '9' {
		l.number(p, space)
		return
	}
	r, sz := utf8.DecodeRuneInString(l.s[l.i:])
	if isIdentStart(r) {
		j := l.i + sz
		for j < len(l.s) {
			r, sz := utf8.DecodeRuneInString(l.s[j:])
			if !isIdentPart(r) {
				break
			}
			j += sz
		}
		w := l.s[l.i:j]
		l.i = j
		k := TIdent
		if keywords[w] {
			k = TKeyword
		}
		l.add(k, w, p, space)
		return
	}
	rest := l.s[l.i:]
	for _, o := range ops3 {
		if strings.HasPrefix(rest, o) {
			l.i += 3
			l.add(TOp, o, p, space)
			return
		}
	}
	for _, o := range ops2 {
		if strings.HasPrefix(rest, o) {
			l.i += 2
			if o == "&&" || o == "||" {
				w := map[string]string{"&&": "and", "||": "or"}[o]
				panic(&Diag{Pos: p, Syntax: true, End: p.Col + 2, Msg: fmt.Sprintf("Mcode uses the word '%s' instead of '%s'", w, o)})
			}
			l.add(TOp, o, p, space)
			return
		}
	}
	if strings.IndexByte("+-*/%()[]{}<>=.,:?!|&^~@;", c) >= 0 {
		l.i++
		switch c {
		case '(', '[', '{':
			l.depth++
		case ')', ']', '}':
			if l.depth > 0 {
				l.depth--
			}
		}
		l.add(TOp, string(c), p, space)
		return
	}
	lexFail(p, "unexpected character '%c'", r)
}

func (l *lexer) number(p Pos, space bool) {
	s := l.s
	i := l.i
	if s[i] == '0' && i+1 < len(s) && (s[i+1] == 'x' || s[i+1] == 'b' || s[i+1] == 'o') {
		j := i + 2
		for j < len(s) && (s[j] == '_' || s[j] >= '0' && s[j] <= '9' || s[j] >= 'a' && s[j] <= 'f' || s[j] >= 'A' && s[j] <= 'F') {
			j++
		}
		base := map[byte]int{'x': 16, 'b': 2, 'o': 8}[s[i+1]]
		v, err := strconv.ParseUint(strings.ReplaceAll(s[i+2:j], "_", ""), base, 64)
		if err != nil {
			lexFail(p, "invalid number '%s'", s[i:j])
		}
		l.i = j
		t := l.add(TInt, s[i:j], p, space)
		t.Int = int64(v)
		return
	}
	j := i
	isF := false
	digits := func() {
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '_' && j+1 < len(s) && s[j+1] >= '0' && s[j+1] <= '9') {
			j++
		}
	}
	digits()
	if j+1 < len(s) && s[j] == '.' && s[j+1] >= '0' && s[j+1] <= '9' {
		isF = true
		j++
		digits()
	}
	if j < len(s) && (s[j] == 'e' || s[j] == 'E') {
		k := j + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if k < len(s) && s[k] >= '0' && s[k] <= '9' {
			isF = true
			j = k
			digits()
		}
	}
	txt := strings.ReplaceAll(s[i:j], "_", "")
	l.i = j
	if isF {
		v, err := strconv.ParseFloat(txt, 64)
		if err != nil {
			lexFail(p, "invalid number '%s'", txt)
		}
		t := l.add(TFloat, txt, p, space)
		t.Flt = v
		return
	}
	v, err := strconv.ParseInt(txt, 10, 64)
	if err != nil {
		if txt == "9223372036854775808" {
			v = -9223372036854775808
		} else {
			lexFail(p, "the number %s is too large for int (use the 'big' library)", txt)
		}
	}
	t := l.add(TInt, txt, p, space)
	t.Int = v
}

func (l *lexer) str(q byte, p Pos, space bool) {
	triple := strings.HasPrefix(l.s[l.i:], strings.Repeat(string(q), 3))
	interp := q == '"'
	var parts []StrPart
	var b strings.Builder
	startLine := l.line
	if triple {
		l.i += 3
	} else {
		l.i++
	}
	flush := func() {
		if b.Len() > 0 {
			parts = append(parts, StrPart{Lit: b.String()})
			b.Reset()
		}
	}
	for {
		if l.i >= len(l.s) {
			lexFail(p, "this text is never closed (missing %c)", q)
		}
		c := l.s[l.i]
		if triple {
			if strings.HasPrefix(l.s[l.i:], strings.Repeat(string(q), 3)) {
				l.i += 3
				break
			}
		} else if c == q {
			l.i++
			break
		}
		if c == '\n' {
			if !triple {
				lexFail(p, "this text is never closed (missing %c)", q)
			}
			b.WriteByte('\n')
			l.i++
			l.line++
			l.lineAt = l.i
			l.colOff = 0
			continue
		}
		if c == '\\' {
			l.escape(&b, !interp)
			continue
		}
		if interp && c == '{' {
			n := byte(0)
			if l.i+1 < len(l.s) {
				n = l.s[l.i+1]
			}
			if n == '{' {
				b.WriteByte('{')
				l.i += 2
				continue
			}
			r, _ := utf8.DecodeRuneInString(l.s[l.i+1:])
			if n == '(' || n == '-' || n == '[' || n >= '0' && n <= '9' || isIdentStart(r) {
				if ex, ok := l.interp(q, triple); ok {
					flush()
					parts = append(parts, ex)
					continue
				}
			}
			b.WriteByte('{')
			l.i++
			continue
		}
		if interp && c == '}' && l.i+1 < len(l.s) && l.s[l.i+1] == '}' {
			b.WriteByte('}')
			l.i += 2
			continue
		}
		b.WriteByte(c)
		l.i++
	}
	flush()
	if triple && l.line > startLine {
		parts = dedentParts(parts)
	}
	l.add(TStr, "", p, space).Parts = parts
}

// escape reads one backslash code. In '...' texts unknown codes stay as they
// are, so patterns such as '\d+' need no doubled backslashes.
func (l *lexer) escape(b *strings.Builder, raw bool) {
	p := l.pos()
	l.i++
	if l.i >= len(l.s) {
		lexFail(p, "unfinished escape")
	}
	c := l.s[l.i]
	l.i++
	switch c {
	case 'n':
		b.WriteByte('\n')
	case 't':
		b.WriteByte('\t')
	case 'r':
		b.WriteByte('\r')
	case '0':
		b.WriteByte(0)
	case 'e':
		b.WriteByte(27)
	case '{', '}':
		if raw {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	case '\\', '"', '\'':
		b.WriteByte(c)
	case '\n':
		l.line++
		l.lineAt = l.i
	case 'x':
		if l.i+2 <= len(l.s) {
			if v, err := strconv.ParseUint(l.s[l.i:l.i+2], 16, 8); err == nil {
				b.WriteRune(rune(v))
				l.i += 2
				return
			}
		}
		lexFail(p, "\\x needs two hex digits")
	case 'u':
		j := l.i
		if j < len(l.s) && l.s[j] == '{' {
			k := strings.IndexByte(l.s[j:], '}')
			if k > 0 {
				if v, err := strconv.ParseUint(l.s[j+1:j+k], 16, 32); err == nil && v <= 0x10ffff {
					b.WriteRune(rune(v))
					l.i = j + k + 1
					return
				}
			}
		} else if j+4 <= len(l.s) {
			if v, err := strconv.ParseUint(l.s[j:j+4], 16, 32); err == nil {
				b.WriteRune(rune(v))
				l.i += 4
				return
			}
		}
		lexFail(p, "\\u needs a code such as \\u0633 or \\u{1F600}")
	default:
		if raw {
			b.WriteByte('\\')
			l.i--
			return
		}
		lexFail(p, "unknown escape '\\%c' (write \\\\ for a backslash)", c)
	}
}

// interp scans "{expr}" or "{expr:format}" starting at l.i.
func (l *lexer) interp(q byte, triple bool) (StrPart, bool) {
	start := l.i + 1
	depth := 0
	colon := -1
	j := start
	for j < len(l.s) {
		c := l.s[j]
		switch {
		case c == '\n' && !triple:
			return StrPart{}, false
		case c == '"' || c == '\'':
			if c == q && !triple && depth == 0 && !wantsValue(l.s[start:j]) {
				return StrPart{}, false
			}
			k := j + 1
			for k < len(l.s) && l.s[k] != c {
				if l.s[k] == '\\' {
					k++
				}
				if k < len(l.s) && l.s[k] == '\n' {
					return StrPart{}, false
				}
				k++
			}
			j = k
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == ':' && depth == 0 && colon < 0:
			colon = j
		case c == '}':
			if depth == 0 {
				p := l.pos()
				p.Col++
				ex := l.s[start:j]
				f := ""
				if colon >= 0 {
					ex = l.s[start:colon]
					f = l.s[colon+1 : j]
				}
				// "{a: 1}" style text (css, json) is kept literally
				if colon >= 0 && !validFmt(f) {
					return StrPart{}, false
				}
				for k := l.i; k <= j; k++ {
					if l.s[k] == '\n' {
						l.line++
						l.lineAt = k + 1
						l.colOff = 0
					}
				}
				l.i = j + 1
				return StrPart{Expr: ex, Fmt: f, Pos: p, IsEx: true}, true
			}
			depth--
		}
		j++
	}
	return StrPart{}, false
}

// wantsValue tells whether code such as 'if a then' goes on with a value, so
// that a quote after it opens a nested text instead of closing the outer one.
func wantsValue(s string) bool {
	t := strings.TrimRight(s, " ")
	if t == "" || len(t) == len(s) && !strings.HasSuffix(t, "+") {
		return false
	}
	switch t[len(t)-1] {
	case '=', '+', '<', '>', '*':
		return true
	}
	w := t[strings.LastIndexByte(t, ' ')+1:]
	switch w {
	case "then", "else", "or", "and", "in", "not", "if":
		return w != t || w == "if" || w == "not"
	}
	return false
}

// validFmt checks [[fill]align][0][width][,][.prec][type]
func validFmt(f string) bool {
	_, ok := ParseFmt(f)
	return ok
}

// FmtSpec is a parsed format specification.
type FmtSpec struct {
	Fill  rune
	Align byte
	Width int
	Comma bool
	Prec  int
	Verb  byte
}

func ParseFmt(f string) (FmtSpec, bool) {
	s := FmtSpec{Fill: ' ', Prec: -1}
	r := []rune(f)
	i := 0
	if len(r) == 0 {
		return s, false
	}
	isAl := func(c rune) bool { return c == '<' || c == '>' || c == '^' }
	if len(r) >= 2 && isAl(r[1]) {
		s.Fill = r[0]
		s.Align = byte(r[1])
		i = 2
	} else if isAl(r[0]) {
		s.Align = byte(r[0])
		i = 1
	}
	if i < len(r) && r[i] == '0' && i+1 < len(r) && r[i+1] >= '0' && r[i+1] <= '9' {
		s.Fill = '0'
		if s.Align == 0 {
			s.Align = '>'
		}
		i++
	}
	for i < len(r) && r[i] >= '0' && r[i] <= '9' {
		s.Width = s.Width*10 + int(r[i]-'0')
		i++
	}
	if i < len(r) && r[i] == ',' {
		s.Comma = true
		i++
	}
	if i+1 < len(r) && r[i] == '.' && r[i+1] >= '0' && r[i+1] <= '9' {
		i++
		s.Prec = 0
		for i < len(r) && r[i] >= '0' && r[i] <= '9' {
			s.Prec = s.Prec*10 + int(r[i]-'0')
			i++
		}
	}
	if i < len(r) && strings.ContainsRune("xXbo%e", r[i]) {
		s.Verb = byte(r[i])
		i++
	}
	return s, i == len(r) && s.Width < 10000 && s.Prec < 100
}

// dedentParts removes the common indentation of a triple-quoted text and the
// first/last blank line.
func dedentParts(parts []StrPart) []StrPart {
	min := -1
	atStart := false
	for pi, p := range parts {
		if p.IsEx {
			atStart = false
			continue
		}
		lines := strings.Split(p.Lit, "\n")
		for i, ln := range lines {
			if i == 0 && !atStart {
				continue
			}
			t := strings.TrimLeft(ln, " \t")
			last := i == len(lines)-1
			if t == "" && !(last && pi+1 < len(parts)) {
				continue
			}
			if n := len(ln) - len(t); min < 0 || n < min {
				min = n
			}
		}
		atStart = false
	}
	if min < 0 {
		min = 0
	}
	var out []StrPart
	for pi, p := range parts {
		if p.IsEx {
			out = append(out, p)
			continue
		}
		lines := strings.Split(p.Lit, "\n")
		for i := range lines {
			if i == 0 {
				continue
			}
			cut := min
			if n := len(lines[i]) - len(strings.TrimLeft(lines[i], " \t")); n < cut {
				cut = n
			}
			lines[i] = lines[i][cut:]
		}
		if pi == 0 && len(lines) > 1 && strings.TrimSpace(lines[0]) == "" {
			lines = lines[1:]
		}
		if pi == len(parts)-1 && len(lines) > 1 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		if t := strings.Join(lines, "\n"); t != "" {
			out = append(out, StrPart{Lit: t})
		}
	}
	return out
}
