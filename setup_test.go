package main

import (
	"strings"
	"testing"
)

func TestEditPath(t *testing.T) {
	d := `C:\Users\a\AppData\Local\Programs\Mcode\bin`
	long := strings.Repeat(`C:\some folder;%USERPROFILE%\bin;`, 200)
	for _, x := range []struct {
		old, want string
		add       bool
	}{
		{"", d, true}, {`C:\a;C:\b`, `C:\a;C:\b;` + d, true}, {`C:\a;`, `C:\a;` + d, true}, {`C:\a;` + strings.ToLower(d) + `\;C:\b`, `C:\a;` + strings.ToLower(d) + `\;C:\b`, true},
		{`C:\a;` + d + `;C:\b;`, `C:\a;C:\b;`, false}, {`C:\a;;C:\b`, `C:\a;;C:\b`, false}, {d, "", false}, {long, strings.TrimRight(long, ";") + ";" + d, true}, {long + d, strings.TrimRight(long, ";"), false},
	} {
		if got := editPath(x.old, d, x.add); got != x.want {
			t.Errorf("%.60q add=%v: %.80q", x.old, x.add, got)
		}
	}
}
