package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "service.log")
	for _, c := range []struct{ add, log, old string }{
		{"one ", "one ", ""}, {"two ", "one two ", ""}, {"three", "three", "one two "}, {"four", "threefour", "one two "},
		{"five", "five", "threefour"},
	} {
		f, err := OpenLog(path, 7)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.WriteString(c.add)
		f.Close()
		now, _ := os.ReadFile(path)
		old, _ := os.ReadFile(path + ".1")
		if string(now) != c.log || string(old) != c.old {
			t.Errorf("after %q: %q, before it %q", c.add, now, old)
		}
	}
}
