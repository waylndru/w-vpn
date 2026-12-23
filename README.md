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
- **Xray version switch from the UI** (Settings → Xray version): the last 5 releases or any version typed in,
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

Needs RouterOS 7.21 or newer and a USB disk formatted as ext4 (`usb1` below; the internal flash is too small on
most models). On 7.20 and older the mount parameters have other names.

**1. Install the container package and allow containers.** The router reboots after each of the two parts.

```routeros
/system/package/update/check-for-updates
/system/package/enable container
/system/package/apply-changes
```
```routeros
# confirm within 5 minutes: press the reset/mode button or cut the power
/system/device-mode/update container=yes
```

**2. Create a bridge for containers and give it an address.**

```routeros
/interface/bridge/add name=Container
/ip/address/add address=172.18.20.1/24 interface=Container
```

**3. Create the container's interface (veth) and give it an address.**

```routeros
/interface/veth/add name=veth-wvpn address=172.18.20.2/24 gateway=172.18.20.1
/interface/bridge/port/add bridge=Container interface=veth-wvpn
```

**4. Create the mount list**: settings and geo files stay on the disk when the container is replaced.

```routeros
/container/mounts/add list=wvpn src=usb1/w-vpn/data dst=/data
```

**5. Add the container**, with logging and start on boot.

```routeros
/container/config/set registry-url=https://registry-1.docker.io tmpdir=usb1/tmp
/container/add name=w-vpn remote-image=waylnd/w-vpn-mikrotik:latest interface=veth-wvpn \
    root-dir=usb1/w-vpn/root mountlists=wvpn logging=yes start-on-boot=yes
```

Wait until `/container/print` shows it as stopped (`S`): the image is downloaded and unpacked. Then start it:

```routeros
/container/start [find where name=w-vpn]
```

**6. Open `http://172.18.20.2:8080`**, sign in as `admin` / `admin`, change the password in **Settings** and add a
server. On first start the container downloads the geo files (~110 MB) to `/data/geo`.

The router needs a DNS server in `/ip/dns`: the container uses it too. Do not add the `Container` bridge to the
`LAN` interface list, or the traffic rule below sends the container's own connections back into it.

### Example: send the LAN's traffic through the container

This is only an example: everything from the `LAN` interface list goes to the container, except private addresses.
Adapt it to your network.

```routeros
# 0. FastTrack must be off: it skips the mangle rule
/ip/firewall/filter/disable [find where action=fasttrack-connection]

# 1. a routing table
/routing/table/add name=wvpn fib

# 2. private addresses (RFC 1918), which stay out of the VPN
/ip/firewall/address-list/add list=wvpn-bypass address=10.0.0.0/8
/ip/firewall/address-list/add list=wvpn-bypass address=172.16.0.0/12
/ip/firewall/address-list/add list=wvpn-bypass address=192.168.0.0/16

# 3. everything else from the LAN uses that table
/ip/firewall/mangle/add chain=prerouting in-interface-list=LAN dst-address-list=!wvpn-bypass \
    action=mark-routing new-routing-mark=wvpn passthrough=no comment=w-vpn

# 4. the table leads to the container
/ip/route/add dst-address=0.0.0.0/0 gateway=172.18.20.2 routing-table=wvpn comment=w-vpn
```

While the container is stopped, this traffic goes nowhere rather than past the VPN. To let it out directly, disable
the mangle rule. The example covers IPv4 only: IPv6, if your network has it, does not go through the container.

### Update

RouterOS 7.22 or newer; the settings are kept:

```routeros
/container/repull [find where name=w-vpn]
```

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
