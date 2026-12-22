package fsx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSave(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "f")
	for i, c := range []struct {
		body    string
		changed bool
		fails   bool
		want    string
	}{
		{"first", true, false, "first"},
		{"first", false, false, "first"},
		{"other", true, false, "other"},
		{"x", false, true, "other"}, // too small: the good file stays
	} {
		changed, err := Save(dest, 0o600, strings.NewReader(c.body), 3)
		if changed != c.changed || (err != nil) != c.fails {
			t.Errorf("%d: changed=%v err=%v", i, changed, err)
		}
		if b, _ := os.ReadFile(dest); string(b) != c.want {
			t.Errorf("%d: file holds %q", i, b)
		}
		if _, err := os.Stat(dest + ".tmp"); err == nil {
			t.Errorf("%d: temp file left behind", i)
		}
	}
}
