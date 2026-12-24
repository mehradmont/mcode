package studio

import (
	"bufio"
	"encoding/json"
	"io"
)

// Serve answers requests of other editors (such as the VS Code extension) on
// standard input, one JSON object per line: {"id":1,"do":"check","path":"…","text":"…"}.
func Serve(c Config, in io.Reader, out io.Writer) int {
	s := &server{Config: c}
	do := map[string]func(*args) (any, error){"check": s.check, "complete": s.complete, "docs": s.docs}
	r := bufio.NewReaderSize(in, 1<<20)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 1 {
			var q struct {
				ID int    `json:"id"`
				Do string `json:"do"`
				args
			}
			a := map[string]any{}
			if e := json.Unmarshal(line, &q); e != nil {
				a["error"] = e.Error()
			} else if f := do[q.Do]; f == nil {
				a["error"] = "unknown request " + q.Do
			} else if v, e := f(&q.args); e != nil {
				a["error"] = e.Error()
			} else {
				a["ok"] = v
			}
			a["id"] = q.ID
			enc.Encode(a)
		}
		if err != nil {
			return 0
		}
	}
}
