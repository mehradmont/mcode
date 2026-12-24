package main

import "strings"

// editPath adds a folder to a PATH or takes it out; everything else stays as it is.
func editPath(old, dir string, add bool) string {
	same := func(a string) bool {
		return strings.EqualFold(strings.TrimRight(strings.Trim(strings.TrimSpace(a), `"`), `\`), strings.TrimRight(dir, `\`))
	}
	var keep []string
	found := false
	for _, p := range strings.Split(old, ";") {
		if same(p) {
			found = true
			if !add {
				continue
			}
		}
		keep = append(keep, p)
	}
	if !add {
		if !found {
			return old
		}
		return strings.Join(keep, ";")
	}
	if found {
		return old
	}
	if old == "" {
		return dir
	}
	return strings.TrimRight(old, ";") + ";" + dir
}
