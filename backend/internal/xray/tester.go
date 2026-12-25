package xray

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

// TestDelay measures the real delay of one server: a separate, short-lived
// Xray with the server's outbounds behind a local socks inbound, and one
// HTTP request through it. It returns milliseconds, or -1 and the reason.
func TestDelay(ctx context.Context, env Env, st *store.State, srv *store.Server) (int, error) {
	target := st.Settings.TestURL
	if target == "" {
		target = "https://www.gstatic.com/generate_204"
	}
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return -1, fmt.Errorf("the address to open is wrong: %w", err)
	}
	port, err := freePort()
	if err != nil {
		return -1, err
	}
	cfg, err := BuildTest(st, srv, port)
	if err != nil {
		return -1, err
	}
	cfg, err = narrowForTest(cfg)
	if err != nil {
		return -1, err
	}
	if Desktop != nil {
		iface, dns := Desktop.Uplink()
		if cfg, err = bindToUplink(cfg, iface, dns); err != nil {
			return -1, err
		}
	}
	timeout := time.Duration(st.Settings.TestTimeout) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout+10*time.Second)
	defer cancel()
	cmd := env.cmdConfig(ctx, cfg, "run")
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	if err := waitPort(ctx, addr, 8*time.Second); err != nil {
		return -1, fmt.Errorf("test instance did not start")
	}

	proxy, _ := url.Parse("socks5://" + addr)
	client := &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	start := time.Now()
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		return -1, err
	}
	resp.Body.Close()
	ms := int(time.Since(start).Milliseconds())
	if ms < 1 {
		ms = 1
	}
	return ms, nil
}

// TestSlots limits how many test instances of Xray run at once, whoever
// started them: each takes some 30 MB, and a router has little.
type TestSlots chan struct{}

func NewTestSlots(n int) TestSlots { return make(TestSlots, n) }

// TestMany tests servers, up to parallel at a time and as slots allow, and
// reports each result as it comes.
func TestMany(ctx context.Context, env Env, st *store.State, ids []string, parallel int, slots TestSlots,
	report func(id string, delay int, err error)) {
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for _, id := range ids {
		srv, _ := st.Server(id)
		if srv == nil {
			continue
		}
		sem <- struct{}{}
		slots <- struct{}{}
		wg.Add(1)
		go func(srv store.Server) {
			defer wg.Done()
			d, err := TestDelay(ctx, env, st, &srv)
			<-slots
			<-sem
			report(srv.ID, d, err)
		}(*srv)
	}
	wg.Wait()
}

// narrowForTest keeps only what reaching the server needs: one rule from
// the test inbound to wherever the config sends ordinary traffic (an outbound
// or a balancer), and no DNS section. That spares loading geo files and
// bootstrapping DoH for every test, which matters on a router.
func narrowForTest(cfg []byte) ([]byte, error) {
	var m obj
	if err := json.Unmarshal(cfg, &m); err != nil {
		return nil, err
	}
	routing, _ := m["routing"].(obj)
	target := obj{}
	if routing != nil {
		if rules, ok := routing["rules"].([]any); ok {
			for _, x := range rules { // the first that matches counts
				r, ok := x.(obj)
				if !ok || !isCatchAll(r) {
					continue
				}
				if t, ok := r["balancerTag"].(string); ok && t != "" {
					target["balancerTag"] = t
				} else if t, ok := r["outboundTag"].(string); ok && t != "" {
					target["outboundTag"] = t
				}
				if len(target) > 0 {
					break
				}
			}
		}
	}
	nr := obj{"rules": []any{}} // without a rule Xray takes the first outbound, even one with no tag
	if len(target) > 0 {
		target["type"], target["inboundTag"] = "field", []string{tagTun}
		nr["rules"] = []any{target}
	}
	if routing != nil {
		if b, ok := routing["balancers"].([]any); ok {
			nr["balancers"] = testFallback(b, m)
		}
	}
	m["routing"] = nr
	delete(m, "dns")
	delete(m, "stats")
	delete(m, "policy")
	delete(m, "geodata") // no routing is left that reads the files
	return json.Marshal(m)
}

// testFallback points every balancer's fallback at the first outbound its
// selector matches. A test instance lives a few seconds, less than the
// observatory needs for its first round, and until then a balancer sends
// everything to its fallback: the test would measure the fallback (a reserve
// server, or nothing if the tag is missing) instead of the balanced nodes.
// For the test only; the running config keeps the panel's fallback.
func testFallback(balancers []any, m obj) []any {
	var order []string
	if outs, ok := m["outbounds"].([]any); ok {
		for _, x := range outs {
			if o, ok := x.(obj); ok {
				if t, _ := o["tag"].(string); t != "" {
					order = append(order, t)
				}
			}
		}
	}
	for _, x := range balancers {
		b, ok := x.(obj)
		if !ok {
			continue
		}
	pick:
		for _, sel := range stringList(b["selector"]) {
			for _, t := range order {
				if strings.HasPrefix(t, sel) {
					b["fallbackTag"] = t
					break pick
				}
			}
		}
	}
	return balancers
}

// isCatchAll tells a rule that matches all TCP traffic from an inbound (as the
// final "everything else goes to the proxy" rule of a template does) from a
// rule that matches by domain, IP, protocol or the like.
func isCatchAll(r obj) bool {
	for k, v := range r {
		switch k {
		case "type", "inboundTag", "outboundTag", "balancerTag", "ruleTag":
		case "network":
			nets := stringList(v)
			if len(nets) > 0 && !slices.ContainsFunc(nets, func(n string) bool { return strings.EqualFold(n, "tcp") }) {
				return false
			}
		case "port":
			if !allPorts(v) {
				return false
			}
		default:
			return false
		}
	}
	tags := stringList(r["inboundTag"])
	return len(tags) == 0 || slices.Contains(tags, tagTun)
}

// allPorts tells a rule's "port" that leaves nothing out, as "0-65535".
func allPorts(v any) bool {
	return slices.ContainsFunc(stringList(v), func(s string) bool {
		from, to, _ := strings.Cut(strings.TrimSpace(s), "-")
		a, err := strconv.Atoi(from)
		b, err2 := strconv.Atoi(to)
		return err == nil && err2 == nil && a <= 1 && b >= 65535
	})
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func waitPort(ctx context.Context, addr string, max time.Duration) error {
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			c.Close()
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return fmt.Errorf("timeout")
}
