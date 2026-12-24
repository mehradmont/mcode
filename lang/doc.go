package lang

import (
	"fmt"
	"strings"
)

// DocItem documents one public name of a library.
type DocItem struct {
	Kind, Name, Sig, Doc, Owner string
}

// Docs extracts the public API of a library source.
func Docs(name, text string) (summary string, items []DocItem) {
	f := Parse(&Source{Name: name + ".mcode", Path: "std:" + name, Text: text})
	var sum []string
	for _, l := range strings.Split(text, "\n") {
		if !strings.HasPrefix(l, "##") {
			break
		}
		sum = append(sum, strings.TrimSpace(strings.TrimLeft(l, "#")))
	}
	summary = strings.Join(sum, "\n")
	c := &Checker{in: newInterner()}
	add := func(kind, owner string, fn *FuncDecl) {
		if !strings.HasPrefix(fn.Name, "_") {
			items = append(items, DocItem{kind, fn.Name, c.sigStr(fn), fn.Doc, owner})
		}
	}
	for _, td := range f.Types {
		if strings.HasPrefix(td.Name, "_") {
			continue
		}
		s := td.Kind + " " + td.Name
		if len(td.TParams) > 0 {
			s += "<" + strings.Join(td.TParams, ", ") + ">"
		}
		var ps []string
		for _, x := range td.Fields {
			if strings.HasPrefix(x.Name, "_") {
				continue
			}
			p := x.Name
			if x.Type != nil {
				p += ": " + typeXStr(x.Type)
			}
			if x.Def != nil {
				p += " = " + exprStr(x.Def)
			}
			ps = append(ps, p)
		}
		for _, v := range td.Variants {
			ps = append(ps, v.Name)
		}
		if len(ps) > 0 {
			s += "(" + strings.Join(ps, ", ") + ")"
		}
		items = append(items, DocItem{"type", td.Name, s, td.Doc, ""})
		for _, m := range td.Methods {
			add("method", td.Name, m)
		}
	}
	for _, fn := range f.Funcs {
		add("function", "", fn)
	}
	for _, s := range f.Body {
		switch x := s.(type) {
		case *SLet:
			for _, n := range x.Names {
				if !strings.HasPrefix(n, "_") {
					items = append(items, DocItem{"value", n, n, x.Doc, ""})
				}
			}
		case *SAssign:
			if n, ok := x.Target.(*EName); ok && !strings.HasPrefix(n.Name, "_") {
				items = append(items, DocItem{"value", n.Name, n.Name, x.Doc, ""})
			}
		}
	}
	for _, e := range f.Exts {
		for _, m := range e.Methods {
			add("method", typeXStr(e.Target), m)
		}
	}
	return
}

// DocText formats the documentation of a library for the terminal.
func DocText(name, text string) string {
	sum, items := Docs(name, text)
	var b strings.Builder
	fmt.Fprintf(&b, "%s - %s\n", name, sum)
	owner := ""
	for _, i := range items {
		if i.Owner != owner {
			owner = i.Owner
			if owner != "" {
				fmt.Fprintf(&b, "\n%s:\n", owner)
			}
		}
		ind := "  "
		if i.Kind == "type" {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s%s\n", ind, i.Sig)
		if i.Doc != "" {
			fmt.Fprintf(&b, "%s    %s\n", ind, strings.ReplaceAll(i.Doc, "\n", "\n"+ind+"    "))
		}
	}
	return b.String()
}
