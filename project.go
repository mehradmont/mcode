package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed templates/*.mcode
var templateFS embed.FS

func templateNames() []string {
	var out []string
	es, _ := templateFS.ReadDir("templates")
	for _, e := range es {
		out = append(out, strings.TrimSuffix(e.Name(), ".mcode"))
	}
	sort.Strings(out)
	return out
}

func cmdNew(a []string) int {
	if len(a) == 0 {
		fmt.Printf("what kind of project? mcode new <kind> <name>\nkinds: %s\n", strings.Join(templateNames(), ", "))
		return 2
	}
	kind, name := "console", a[0]
	if len(a) > 1 {
		kind, name = a[0], a[1]
	} else {
		for _, k := range templateNames() {
			if k == name {
				fmt.Printf("the project needs a name: mcode new %s my_project\n", k)
				return 2
			}
		}
	}
	if err := createProject(kind, name); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("%s %s\n\n  mcode run %s\n", color("92", "created"), filepath.Join(name, "main.mcode"), filepath.Join(name, "main.mcode"))
	return 0
}

func createProject(kind, dir string) error {
	b, err := templateFS.ReadFile("templates/" + kind + ".mcode")
	if err != nil {
		return fmt.Errorf("there is no project kind '%s' (choose one of: %s)", kind, strings.Join(templateNames(), ", "))
	}
	main := filepath.Join(dir, "main.mcode")
	if fileExists(main) {
		return fmt.Errorf("'%s' already exists", main)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cannot create the folder '%s'", dir)
	}
	name := strings.NewReplacer("\"", "", "{", "", "}", "", "\\", "").Replace(filepath.Base(dir))
	return os.WriteFile(main, []byte(strings.ReplaceAll(string(b), "NAME", name)), 0o644)
}
