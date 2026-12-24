# w-vpn

A VPN client built on [Xray-core](https://github.com/XTLS/Xray-core) for a router and for a PC. One project, one
version number, the same features and look.

| Platform | What it is | Get it | Guide |
|---|---|---|---|
| **MikroTik** RouterOS 7.21+ | a container with a web UI; the VPN for one device, some sites or the whole home | [`waylnd/w-vpn-mikrotik`](https://hub.docker.com/r/waylnd/w-vpn-mikrotik) | [Install on a router](docs/mikrotik.md) |
| **Windows** 11, x64 | an app with a window and a tray icon; needs no router, and can manage the routers that run w-vpn | [latest release](https://github.com/waylndru/w-vpn/releases/latest) | [Install on a PC](docs/windows.md) |

## Features

- **Every protocol and transport Xray has**: VLESS (Vision, Reality, VLESS Encryption), VMess, Trojan,
  Shadowsocks (incl. 2022), Hysteria 2, WireGuard, SOCKS; raw/TCP, XHTTP, WebSocket, gRPC, HTTPUpgrade, mKCP,
  Hysteria; TLS, Reality, uTLS fingerprints, ECH, finalmask (fragment, noise, salamander, port hopping…).
- **Keys and subscriptions**: share links (`vless://`, `vmess://`, `trojan://`, `ss://`, `hy2://`, `socks://`),
  base64 or plain subscriptions, and **Xray JSON** — single configs or the array of configs Remnawave serves.
- **Remnawave Xray JSON templates run as written**: routing, DNS, balancers, observatory and chains are kept;
  only the template's local inbounds are swapped for the TUN, and the rules that named them are moved to it.
- **Built-in TUN**: Xray's own TUN inbound takes the traffic — TCP, UDP and ping. No tun2socks, no extra process.
- Delay tests with a history of the last 16 results per server, optionally run in the background every few minutes,
  auto-updated subscriptions (at the interval the subscription suggests, or your own) with traffic and expiry,
  User-Agent and HWID headers, live logs and backups. The router can also be a DNS server and a SOCKS/HTTP proxy
  for the LAN.
- Status at a glance: live speed chart for the last 5 minutes, traffic totals, uptime, CPU load, and which servers
  a balancer can reach. In English and Russian; the web UI works on a phone too.
- **Xray version switch from the UI** (Settings → Xray version): the last 5 releases or any version typed in,
  checked against the release digest and tested with the current config before Xray restarts with it. The
  chosen version and the one before it are kept. A newer release (checked hourly) or a newer
  Xray in an updated image or app shows as "Update available" there and in the log.
- Easy on the router's flash: Xray gets its config on stdin, and delay results stay in memory; only your own
  changes are saved.

## MikroTik

[docs/mikrotik.md](docs/mikrotik.md): the container step by step, an example that sends the whole LAN through it,
updates, environment variables.

## Windows app

[docs/windows.md](docs/windows.md): install, update and remove, what goes through the VPN, the kill switch, managing
routers, who can control it.

## Remnawave

Subscriptions are requested at `<url>/json` first: Remnawave answers that path with Xray JSON whatever its
Response Rules say, so no rule for this client is needed. If the panel has access by path turned off (or the
server is not Remnawave), the address is fetched as given; then a Response Rule matching the User-Agent
(`w-vpn/<version>/RouterOS` or `w-vpn/<version>/Windows` by default, changeable in Settings) decides the format. HWID headers (`x-hwid`,
`x-device-os`, `x-ver-os`, `x-device-model`) are sent by default, so the router or the PC counts as one device.

## Development

```sh
./dev-go.sh go test ./internal/sub   # tests of one backend package (Go in Docker); ./... for all
XRAY_DIR=/path/with/xray-and-geo ./dev-go.sh sh -c 'XRAY_BIN=/xray/xray go test ./...'  # + xray -test of every config
./dev-node.sh npm run build      # web UI
docker buildx build --platform linux/arm64 -t w-vpn:dev --load .
./dev-go.sh env GOOS=windows go vet ./...   # the Windows part of the service
windows/shots.sh                 # the window's pages as pictures in out/shots, and its checks
./build-windows.sh 0.6.0-test    # the Windows app: out/w-vpn-windows-0.6.0-test.zip
```

`backend/` is the Go service (API, config builder, subscription parser, Xray supervisor, network setup), the same for
the router and the PC; `web/` is the Svelte UI, embedded into the router's binary at build time; `windows/` is the
window of the Windows app (C#, Avalonia). How the code is laid out and released:
[CLAUDE.md](https://github.com/waylndru/w-vpn/blob/main/CLAUDE.md).

## License

[PolyForm Noncommercial 1.0.0](https://github.com/waylndru/w-vpn/blob/main/LICENSE.md): use, change
and share it freely for any noncommercial purpose; selling it or using it commercially is not allowed. The router image
also contains [Xray-core](https://github.com/XTLS/Xray-core) (MPL-2.0) and [Alpine Linux](https://alpinelinux.org)
packages under their own licenses. What the Windows app contains is listed in
[THIRD-PARTY-NOTICES.md](https://github.com/waylndru/w-vpn/blob/main/THIRD-PARTY-NOTICES.md).

Source: [github.com/waylndru/w-vpn](https://github.com/waylndru/w-vpn)
