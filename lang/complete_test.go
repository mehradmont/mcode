package lang

import (
	"os"
	"strings"
	"testing"
)

func std(n string) (string, bool) {
	b, err := os.ReadFile("../lib/" + n + ".mcode")
	return string(b), err == nil
}

func TestComplete(t *testing.T) {
	head := "use math\nuse json\ntype P\n    x: int\n    func hi(a: text) -> text = a\nlet p = P(1)\nlet words = [\"a\"]\nfunc f(value: int) -> int\n    let inner = 5\n"
	for _, k := range []struct{ code, want, not string }{
		{"    for w in words.|\n", "sort", "math"}, {"    if words.is|\n", "is_empty", ""}, {"    return inn|\n", "inner", ""}, {"    return va|", "value", ""}, {"    say p.|", "x", "inner"}, {"    say p.|, 5", "hi", ""}, {"    let q = math.s|", "sqrt", "sort"},
		{"    let q: |", "P", "inner"}, {"    let q = max(inner, wo|", "words", ""}, {"    let q = words.map(w -> w.|)", "upper", ""}, {"    let q = words.map(w -> w.|", "upper", ""}, {"    x|", "words", ""}, {"    while p.x > inner and p.|\n        say 1", "x", ""}, {"    say \"{p.|}\"", "x", ""}, {"    match p.|", "x", ""}, {"    words.map() do w\n        say w.|", "upper", ""},
	} {
		at := strings.Index(k.code, "|")
		text := head + strings.Replace(k.code, "|", "", 1)
		before := head + k.code[:at]
		line := strings.Count(before, "\n") + 1
		col := len(before) - strings.LastIndex(before, "\n")
		names := map[string]bool{}
		for _, c := range CompleteAt("/x/x.mcode", text, line, col, Options{Std: std}) {
			names[c.Name] = true
		}
		if !names[k.want] || k.not != "" && names[k.not] {
			t.Errorf("%q: %d names, '%s' %v, '%s' %v", k.code, len(names), k.want, names[k.want], k.not, names[k.not])
		}
	}
}
