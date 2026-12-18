package api

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// pickEvery: a leastLoad balancer changes its pick after an observatory
// round, which runs every 10 s or so; asking more often only costs CPU.
const pickEvery = 10 * time.Second

// balancerPick holds which outbounds the running Xray's balancers pick, as
// Xray itself reports it. Asked only while someone polls the status, at most
// every pickEvery, in the background so the status never waits for it.
type balancerPick struct {
	mu   sync.Mutex
	key  string // server and Xray process the picks belong to
	at   time.Time
	tags []string
	busy bool
}

func (p *balancerPick) get(env xray.Env, srv *store.Server, pid int) []string {
	if srv == nil || pid == 0 || srv.Kind != store.KindJSON {
		return nil
	}
	key := srv.ID + "/" + strconv.Itoa(pid)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.key != key { // another server or a restarted Xray: old picks mean nothing
		p.key, p.tags, p.at = key, nil, time.Time{}
	}
	if !p.busy && time.Since(p.at) >= pickEvery {
		var cfg map[string]any
		if json.Unmarshal(srv.Config, &cfg) == nil {
			if tags := xray.Balancers(cfg); len(tags) > 0 {
				p.busy = true
				go p.refresh(env, key, tags)
			}
		}
	}
	return p.tags
}

func (p *balancerPick) refresh(env xray.Env, key string, tags []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	picks, err := env.BalancerSelects(ctx, tags)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.busy = false
	p.at = time.Now()
	if p.key == key && err == nil {
		p.tags = picks
	}
}
