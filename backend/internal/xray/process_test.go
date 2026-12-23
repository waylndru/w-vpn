package xray

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

func fakeXray(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "xray")
	if err := os.WriteFile(p, []byte("#!/bin/sh\ncase \"$*\" in *-test*) exit 0;; esac\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStopAfterHugeLogLine(t *testing.T) {
	t.Parallel()
	m := NewManager(NewEnv(fakeXray(t, "head -c 3000000 /dev/zero | tr '\\0' a\necho\necho after\nexec sleep 60\n"), ""), NewLogBuffer(10))
	if err := m.Apply([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	done := make(chan struct{})
	go func() { m.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("Stop hangs")
	}
	l := m.Logs.Since(0)
	if len(l) != 2 || len(l[0].Text) != maxLogLine || l[1].Text != "after" {
		t.Errorf("got %d lines", len(l))
	}
}

func TestRestartKeepsTrying(t *testing.T) {
	t.Parallel()
	bin := fakeXray(t, "[ -e \"$0.ok\" ] && exec sleep 60\nexit 1\n")
	m := NewManager(NewEnv(bin, ""), NewLogBuffer(10))
	defer m.Stop()
	_ = m.Apply([]byte("{}"))
	time.Sleep(500 * time.Millisecond)
	_ = os.Rename(bin, bin+".away") // the first restart, at 3 s, cannot even start
	time.Sleep(4 * time.Second)
	_ = os.WriteFile(bin+".ok", nil, 0o644)
	_ = os.Rename(bin+".away", bin)
	time.Sleep(6 * time.Second) // the second comes 6 s after the first
	if st := m.Status(); !st.Running {
		t.Errorf("gave up: %+v", st)
	}
}

func TestRetryDelay(t *testing.T) {
	for fails, want := range map[int]time.Duration{0: 3 * time.Second, 1: 6 * time.Second, 4: 30 * time.Second, 99: 30 * time.Second} {
		if got := retryDelay(fails); got != want {
			t.Errorf("%d: %s", fails, got)
		}
	}
}

func TestLogRing(t *testing.T) {
	b := NewLogBuffer(3)
	for i := 1; i <= 5; i++ {
		b.Add(fmt.Sprint(i))
	}
	text := func(n int64) (s string) {
		for _, l := range b.Since(n) {
			s += l.Text
		}
		return
	}
	if text(0) != "345" || text(4) != "5" || text(5) != "" || text(99) != "" {
		t.Errorf("got %q %q %q %q", text(0), text(4), text(5), text(99))
	}
}

func TestMaskSecrets(t *testing.T) {
	const id = "b831381d-6324-4d53-ad4f-8cda48b30811"
	got := MaskSecrets(`skipped: vless://` + id + `@h:1?x#n: bad; parse "hy2://pw@h": no; id ` + id + `; from https://github.com/a`)
	if strings.Contains(got, id) || strings.Contains(got, "pw") || !strings.Contains(got, "https://github.com/a") {
		t.Error(got)
	}
}

func TestBuildNull(t *testing.T) {
	null := json.RawMessage("null")
	for _, srv := range []store.Server{{Kind: store.KindLink, Outbound: null}, {Kind: store.KindJSON, Config: null}} {
		if _, err := Build(&store.State{}, &srv); err == nil {
			t.Errorf("%s: no error", srv.Kind)
		}
	}
}

func TestExplain(t *testing.T) {
	const pre = "Failed to start: main: failed to load config files: [stdin:] > infra/conf: invalid field rule > "
	for in, want := range map[string]string{
		pre + "common/geodata: illegal ip rule: geoip:zz > common/geodata: failed to check code ZZ from geoip.dat > EOF":                               "geo file geoip.dat has no such list",
		pre + "common/geodata: illegal domain rule: ext:no.dat:zz > common/geodata: failed to open no.dat > stat /g/no.dat: no such file or directory": "there is no geo file no.dat",
		"something else": "something else",
	} {
		if got := explain(in); !strings.Contains(got, want) {
			t.Errorf("%q", got)
		}
	}
}

func TestLogBufferBytes(t *testing.T) {
	b := NewLogBuffer(3000)
	line := strings.Repeat("a", maxLogLine)
	for i := 0; i < 1000; i++ {
		b.Add(line)
	}
	l := b.Since(0)
	if want := maxLogBytes / maxLogLine; len(l) != want || l[len(l)-1].N != 1000 || l[0].N != int64(1000-want+1) || l[0].Text != line {
		t.Fatalf("%d lines kept, %d to %d", len(l), l[0].N, l[len(l)-1].N)
	}
	for i := 0; i < 5000; i++ {
		b.Add("b")
	}
	if l = b.Since(0); len(l) != 3000 || l[0].N != 3001 || l[0].Text != "b" || b.size != 3000 {
		t.Fatalf("%d lines kept from %d, %d bytes", len(l), l[0].N, b.size)
	}
}
