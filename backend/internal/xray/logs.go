package xray

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// LogBuffer keeps the last lines of Xray and app output for the UI, in a ring.
// It lives in memory only: the log is never written to the router's flash.
type LogBuffer struct {
	mu    sync.Mutex
	lines []LogLine // line n is at (n-1) % max
	next  int64     // number of the last line
	first int64     // number of the oldest line still kept
	size  int       // bytes of text in the kept lines
	max   int
}

// maxLogBytes bounds the log of long lines, where max lines would be too much for a small router.
const maxLogBytes = 1 << 20

type LogLine struct {
	N    int64  `json:"n"`
	T    int64  `json:"t"`
	Text string `json:"text"`
}

func NewLogBuffer(max int) *LogBuffer { return &LogBuffer{max: max, first: 1} }

// Add writes a line to the buffer and to stdout, for the container log
// (RouterOS: logging=yes). Credentials in the app's own lines are masked.
func (b *LogBuffer) Add(text string) {
	if strings.HasPrefix(text, "[w-vpn]") {
		text = MaskSecrets(text)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	fmt.Fprintln(os.Stdout, text)
	b.next++
	l := LogLine{N: b.next, T: time.Now().UnixMilli(), Text: text}
	b.size += len(text)
	for b.next-b.first >= int64(b.max) || b.size > maxLogBytes && b.first < b.next {
		old := &b.lines[(b.first-1)%int64(b.max)]
		b.size -= len(old.Text)
		old.Text = ""
		b.first++
	}
	if len(b.lines) < b.max {
		b.lines = append(b.lines, l)
	} else {
		b.lines[(b.next-1)%int64(b.max)] = l
	}
}

// Since returns the kept lines after line n, oldest first.
func (b *LogBuffer) Since(n int64) []LogLine {
	b.mu.Lock()
	defer b.mu.Unlock()
	n = max(n, b.first-1)
	out := make([]LogLine, 0, max(0, b.next-n))
	for i := n; i < b.next; i++ {
		out = append(out, b.lines[i%int64(b.max)])
	}
	return out
}

var (
	uuidRe = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	linkRe = regexp.MustCompile(`(?i)\b([a-z][a-z0-9]{1,11})://[^\s"]+`)
)

// MaskSecrets hides share links (they hold the key) and UUIDs. Web addresses
// stay; whoever logs a subscription address hides its token (sub.Mask).
func MaskSecrets(s string) string {
	s = linkRe.ReplaceAllStringFunc(s, func(l string) string {
		scheme, _, _ := strings.Cut(l, "://")
		if sl := strings.ToLower(scheme); sl == "http" || sl == "https" {
			return l
		}
		return scheme + "://…"
	})
	return uuidRe.ReplaceAllString(s, "…")
}

// maxLogLine cuts absurdly long lines instead of keeping them in memory.
const maxLogLine = 8 << 10

// lineWriter splits a process's output into lines. It never blocks and never
// fails, so Xray cannot hang on its own log. Used by one goroutine at a time.
type lineWriter struct {
	add func(string)
	buf []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			w.keep(p)
			return n, nil
		}
		w.keep(p[:i])
		w.add(strings.TrimSuffix(string(w.buf), "\r"))
		w.buf = w.buf[:0]
		p = p[i+1:]
	}
}

func (w *lineWriter) keep(p []byte) {
	w.buf = append(w.buf, p[:min(len(p), maxLogLine-len(w.buf))]...)
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.add(string(w.buf))
		w.buf = nil
	}
}
