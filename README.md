# w-vpn-mikrotik

A VPN client for MikroTik RouterOS containers, built on [Xray-core](https://github.com/XTLS/Xray-core),
with a web UI. Route traffic into the container on the router and it
goes out through Xray — for one device, a list of sites, or the whole home.

- **Every protocol and transport Xray has**: VLESS (Vision, Reality, VLESS Encryption), VMess, Trojan,
  Shadowsocks (incl. 2022), Hysteria 2, WireGuard, SOCKS; raw/TCP, XHTTP, WebSocket, gRPC, HTTPUpgrade, mKCP,
  Hysteria; TLS, Reality, uTLS fingerprints, ECH, finalmask (fragment, noise, salamander, port hopping…).
- **Keys and subscriptions**: share links (`vless://`, `vmess://`, `trojan://`, `ss://`, `hy2://`, `socks://`),
  base64 or plain subscriptions, and **Xray JSON** — single configs or the array of configs Remnawave serves.
- **Remnawave Xray JSON templates run as written**: routing, DNS, balancers, observatory and chains are kept;
  only the template's local inbounds are swapped for the TUN, and the rules that named them are moved to it.
- **Built-in TUN**: Xray's own TUN inbound takes the traffic the router sends in — TCP, UDP and ping. No
  tun2socks, no extra process.
- Delay tests with a history of the last 16 results per server, optionally run in the background every few minutes,
  auto-updated subscriptions (at the interval the subscription suggests, or your own) with traffic and expiry, User-Agent and HWID headers, optional DNS server and
  SOCKS/HTTP proxy for the LAN, live logs and backups.
- Status at a glance: live speed chart for the last 5 minutes, traffic totals, uptime, the load Xray and the
  router's CPU are under, and which servers a balancer can reach. The UI works on a phone too.
- **Xray version switch from the UI** (Settings → Xray core): the last 5 releases or any version typed in,
  checked against the release digest and tested with the current config before Xray restarts with it. The
  chosen version and the one before it are kept in `/data/xray`. A newer release (checked hourly) or a newer
  Xray in an updated image shows as "Update available" there and in the log.
- Easy on the router's flash: Xray gets its config on stdin, and delay results stay in memory; only your own
  changes are saved.

Image: [`waylnd/w-vpn-mikrotik`](https://hub.docker.com/r/waylnd/w-vpn-mikrotik) — `linux/arm64`
(hAP ax², hAP ax³, RB5009, CCR2004…), `linux/arm/v7`, `linux/amd64` (CHR).

## How it works

```
LAN ── MikroTik ── mangle marks ──► route via veth ──► container eth0
                                                          │  ip rule: from eth0 → table 100
                                                          ▼
                                                   xray0 (TUN) ──► Xray routing ──► VPN server
```

Only packets that *arrive* on the container's interface are sent into the TUN. Xray's own connections to VPN
servers start inside the container and use the normal route, so they cannot loop back. While Xray is down the
table holds only an `unreachable` route: traffic is refused, never leaked.

## Install on the router

Needs RouterOS 7 with the `container` package, and a USB disk (internal flash is too small on most models).
```routeros
# allow containers (once; confirm with the reset button or a power cycle within 5 minutes)
/system/device-mode/update container=yes

/interface/veth/add name=veth-wvpn address=172.18.20.2/30 gateway=172.18.20.1
/ip/address/add address=172.18.20.1/30 interface=veth-wvpn
/interface/list/member/add list=LAN interface=veth-wvpn

/container/config/set registry-url=https://registry-1.docker.io tmpdir=usb1/tmp
/container/mounts/add name=wvpn-data src=/usb1/w-vpn/data dst=/data
/container/add remote-image=waylnd/w-vpn-mikrotik:latest interface=veth-wvpn \
    root-dir=usb1/w-vpn/root mounts=wvpn-data start-on-boot=yes logging=yes comment=w-vpn
/container/start [find where comment=w-vpn]
```

Open `http://172.18.20.2:8080`, sign in as `admin` / `admin` and change the password in **Settings**.
On first start the container downloads the geo files (~110 MB) to `/data/geo`.

Then send traffic into it. For the whole LAN (to send only some sites or devices, match
`dst-address-list=` or `src-address-list=` in the first mangle rule instead):

```routeros
/routing/table/add name=wvpn fib
/ip/route/add dst-address=0.0.0.0/0 gateway=172.18.20.2 routing-table=wvpn comment=w-vpn
/ip/firewall/address-list/add list=wvpn-bypass address=10.0.0.0/8
/ip/firewall/address-list/add list=wvpn-bypass address=172.16.0.0/12
/ip/firewall/address-list/add list=wvpn-bypass address=192.168.0.0/16
/ip/firewall/mangle/add chain=prerouting in-interface-list=LAN src-address=!172.18.20.0/30 \
    dst-address-type=!local connection-state=new dst-address-list=!wvpn-bypass \
    action=mark-connection new-connection-mark=wvpn passthrough=yes comment=w-vpn
/ip/firewall/mangle/add chain=prerouting in-interface-list=LAN connection-mark=wvpn \
    action=mark-routing new-routing-mark=wvpn passthrough=no comment=w-vpn
/ip/firewall/filter/set [find where action=fasttrack-connection] connection-mark=no-mark
```

`src-address=!…` must exclude the container's own address, so its connections to VPN servers do not loop back
into it. If the container sits in a bridge and gets its address by DHCP, exclude that one address and give it a
static lease.

## Remnawave

Subscriptions are requested at `<url>/json` first: Remnawave answers that path with Xray JSON whatever its
Response Rules say, so no rule for this client is needed. If the panel has access by path turned off (or the
server is not Remnawave), the address is fetched as given; then a Response Rule matching the User-Agent
(`w-vpn-mikrotik/<version>` by default, changeable in Settings) decides the format. HWID headers (`x-hwid`,
`x-device-os`, `x-ver-os`, `x-device-model`) are sent by default, so the router counts as one device.

## Configuration

Everything is set in the UI and kept in `/data/state.json`. Environment variables, all optional:

| Variable | Default | |
|---|---|---|
| `WVPN_USER` / `WVPN_PASSWORD` | `admin` / `admin` | initial login, used only on the very first start |
| `WVPN_LISTEN` | `:8080` | web UI address |
| `WVPN_DATA` | `/data` | state and geo files |
| `WVPN_LAN_IFACE` | interface of the default route | where routed traffic arrives |

## Development

```sh
./dev-go.sh go test ./internal/sub   # tests of one backend package (Go in Docker); ./... for all
XRAY_DIR=/path/with/xray-and-geo ./dev-go.sh sh -c 'XRAY_BIN=/xray/xray go test ./...'  # + xray -test of every config
./dev-node.sh npm run build      # web UI
docker buildx build --platform linux/arm64 -t w-vpn:dev --load .
```

`backend/` is the Go service (API, config builder, subscription parser, Xray supervisor, network setup);
`web/` is the Svelte UI, embedded into the binary at build time. How the code is laid out and released:
[CLAUDE.md](https://github.com/waylndru/w-vpn-mikrotik/blob/main/CLAUDE.md).

## License

[PolyForm Noncommercial 1.0.0](https://github.com/waylndru/w-vpn-mikrotik/blob/main/LICENSE.md): use, change
and share it freely for any noncommercial purpose; selling it or using it commercially is not allowed. The image
also contains [Xray-core](https://github.com/XTLS/Xray-core) (MPL-2.0) and [Alpine Linux](https://alpinelinux.org)
packages under their own licenses.

Source: [github.com/waylndru/w-vpn-mikrotik](https://github.com/waylndru/w-vpn-mikrotik)
