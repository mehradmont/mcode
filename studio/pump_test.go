package studio

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestPump(t *testing.T) {
	collect := func(f func(w io.Writer)) (string, int, time.Duration) {
		r, w := io.Pipe()
		var took time.Duration
		go func() { b := time.Now(); f(w); took = time.Since(b); w.Close() }()
		s, n := "", 0
		pump(r, func(x string) { s += x; n++ })
		return s, n, took
	}
	want := strings.Repeat("سلام دنیا €😀\n", 8000) // about 200 KB, arriving in odd pieces
	got, _, _ := collect(func(w io.Writer) {
		for i := 0; i < len(want); i += 4093 {
			io.WriteString(w, want[i:min(i+4093, len(want))])
		}
	})
	if got != want {
		t.Errorf("text changed: %d and %d bytes", len(got), len(want))
	}
	got, n, took := collect(func(w io.Writer) {
		for i := 0; i < 2000; i++ {
			io.WriteString(w, strings.Repeat("x", 20000)+"\n")
		}
		io.WriteString(w, "the end")
	})
	if len(got) > 3<<20 || !strings.HasSuffix(got, "the end") || !strings.Contains(got, "[...]") || took > 2*time.Second {
		t.Errorf("flood of 40 MB: %d bytes in %d packets, writer took %s", len(got), n, took)
	}
}
