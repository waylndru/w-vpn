package api

import (
	"encoding/json"
	"testing"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

func vless(tag, addr, sni string) string {
	return `{"tag":"` + tag + `","protocol":"vless","settings":{"vnext":[{"address":"` + addr +
		`","port":443}]},"streamSettings":{"security":"reality","realitySettings":{"serverName":"` + sni + `"}}}`
}

func jsonServer(id, name, outbounds string) store.Server {
	return store.Server{ID: id, Name: name, SubID: "s", Kind: "json",
		Config: json.RawMessage(`{"outbounds":[` + outbounds + `,{"tag":"direct","protocol":"freedom"}]}`)}
}

func TestBalancerNodesNamedAfterTheirServers(t *testing.T) {
	auto := jsonServer("a", "AUTO", vless("proxy", "nl.example", "nl")+","+vless("proxy-2", "1.2.3.4", "ee")+","+
		vless("proxy-3", "1.2.3.4", "se")+","+vless("proxy-4", "x.example", "x"))
	auto.Config = json.RawMessage(string(auto.Config[:len(auto.Config)-1]) +
		`,"burstObservatory":{"subjectSelector":["proxy"]}}`)
	st := store.State{Servers: []store.Server{
		auto,
		jsonServer("n", "Нидерланды", vless("proxy", "nl.example", "nl")),
		// same address as Sweden, told apart by SNI
		jsonServer("e", "Эстония", vless("proxy", "1.2.3.4", "ee")),
		jsonServer("w", "Швеция", vless("proxy", "1.2.3.4", "se")),
		// two servers with the same outbound: ambiguous, no name
		jsonServer("x1", "X one", vless("proxy", "x.example", "x")),
		jsonServer("x2", "X two", vless("proxy", "x.example", "x")),
	}}
	got := balancerNodes(&st, &st.Servers[0])
	want := []balancerNode{{"proxy", "Нидерланды"}, {"proxy-2", "Эстония"}, {"proxy-3", "Швеция"}, {"proxy-4", ""}}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("node %d = %v, want %v", i, got[i], want[i])
		}
	}
	if n := balancerNodes(&st, &st.Servers[1]); n != nil {
		t.Errorf("a config without an observatory has no balancer nodes, got %v", n)
	}
}
