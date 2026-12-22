package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// statsPoller reads Xray's metrics endpoint and keeps totals, current speed
// and the observatory (balancer health) for the status page.
type statsPoller struct {
	mu   sync.Mutex
	snap trafficSnapshot
	prev map[string]int64
	at   time.Time
	hist []speedSample // the last historyWindow of total speed, oldest first
}

// historyWindow is what the speed chart shows. Kept here, in memory, so the
// chart is whole however rarely the page polled: a browser tab in the
// background is woken about once a minute.
const historyWindow = 5 * time.Minute

type speedSample struct {
	T    int64 `json:"t"` // unix ms
	Down int64 `json:"down"`
	Up   int64 `json:"up"`
}

// history returns the kept samples, oldest first.
func (p *statsPoller) history() []speedSample {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]speedSample(nil), p.hist...)
}

type counter struct {
	Up       int64 `json:"up"`
	Down     int64 `json:"down"`
	UpRate   int64 `json:"upRate"`
	DownRate int64 `json:"downRate"`
}

type trafficSnapshot struct {
	Total       counter            `json:"total"`
	Outbounds   map[string]counter `json:"outbounds"`
	Observatory json.RawMessage    `json:"observatory,omitempty"`
	MemoryMB    float64            `json:"memoryMb,omitempty"`
}

func newStatsPoller() *statsPoller {
	return &statsPoller{prev: map[string]int64{}}
}

func (p *statsPoller) snapshot() trafficSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snap
}

func (p *statsPoller) run(ctx context.Context, running func() bool) {
	client := &http.Client{Timeout: 3 * time.Second}
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !running() {
			p.mu.Lock()
			p.snap = trafficSnapshot{}
			p.prev = map[string]int64{}
			p.mu.Unlock()
			continue
		}
		p.poll(client)
	}
}

func (p *statsPoller) poll(client *http.Client) {
	resp, err := client.Get("http://" + xray.MetricsAddr + "/debug/vars")
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var vars struct {
		Stats struct {
			Inbound  map[string]map[string]int64 `json:"inbound"`
			Outbound map[string]map[string]int64 `json:"outbound"`
		} `json:"stats"`
		Observatory json.RawMessage `json:"observatory"`
		Memstats    struct {
			Sys uint64 `json:"Sys"`
		} `json:"memstats"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&vars); err != nil {
		return
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	dt := now.Sub(p.at).Seconds()
	first := p.at.IsZero()
	p.at = now
	rate := func(key string, v int64) int64 {
		old, ok := p.prev[key]
		p.prev[key] = v
		if first || !ok || dt <= 0 || v < old {
			return 0
		}
		return int64(float64(v-old) / dt)
	}
	snap := trafficSnapshot{Outbounds: map[string]counter{}}
	// Traffic the LAN sends us: our inbounds (TUN and the optional proxy).
	for _, tag := range sortedKeys(vars.Stats.Inbound) {
		if tag != "tun" && tag != "mixed" {
			continue
		}
		c := vars.Stats.Inbound[tag]
		snap.Total.Up += c["uplink"]
		snap.Total.Down += c["downlink"]
	}
	snap.Total.UpRate = rate("in>up", snap.Total.Up)
	snap.Total.DownRate = rate("in>down", snap.Total.Down)
	for _, tag := range sortedKeys(vars.Stats.Outbound) {
		c := vars.Stats.Outbound[tag]
		snap.Outbounds[tag] = counter{
			Up: c["uplink"], Down: c["downlink"],
			UpRate: rate("out>"+tag+">up", c["uplink"]), DownRate: rate("out>"+tag+">down", c["downlink"]),
		}
	}
	if string(vars.Observatory) != "null" {
		snap.Observatory = vars.Observatory
	}
	snap.MemoryMB = float64(vars.Memstats.Sys) / (1 << 20)
	p.snap = snap
	if !first {
		p.addSample(now, snap.Total.DownRate, snap.Total.UpRate)
	}
}

func (p *statsPoller) addSample(at time.Time, down, up int64) {
	p.hist = append(p.hist, speedSample{T: at.UnixMilli(), Down: down, Up: up})
	cut := at.Add(-historyWindow).UnixMilli()
	i := 0
	for i < len(p.hist) && p.hist[i].T < cut {
		i++
	}
	p.hist = p.hist[i:]
}

// sortedKeys is used by the stats poller for stable output.
func sortedKeys[M ~map[string]V, V any](m M) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
