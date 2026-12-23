# w-vpn-mikrotik

Xray VPN client for RouterOS containers: a Go service with an embedded Svelte UI. It runs on small routers, so
RAM, CPU, new processes and writes to the USB flash all count. This file is public: no private data in it.

## Layout

- `backend/main.go`: wiring, defaults for new settings (`defaults`), the TUN route watchdog.
- `backend/internal/api`: HTTP API and glue, one file per topic (`servers`, `subscriptions`, `merge`, `settings`,
  `geo`, `core`, `backup`, `status`, `stats`…). `server.go` has the routes and `apply` / `reload` / `change`.
- `backend/internal/xray`: config builder, supervisor (`process.go`), log buffer, delay tests, Xray versions.
- `backend/internal/store`: the state, one JSON file. `sub`, `links`: subscriptions and share links.
  `netsetup`: ip rules and the kill switch. `fsx`: file writes that survive a power cut.
- Windows app (in progress, no window yet): `main_windows.go` (commands, wiring), `internal/desktop` (service, system
  proxy, folders, uplink), `internal/xray/desktop.go` (its inbounds). `xray.Desktop` is nil on a router. The app and
  the routers are independent. Ideas for later: `docs/windows-app-ideas.md`.
- `web/src`: `pages`, `components`, `lib` (`status.svelte.js` is the one status poll of the app).

## Rules that are easy to break

- `store.Get()` is a shared snapshot: replace `Config`, `Outbound`, `History`, never change their bytes in place.
- `store.Update` writes to flash; results of tests and the like go through `UpdateQuiet` (memory only).
- User changes that affect Xray's config go through `Server.change`, which tests the config before saving.
- A restart of Xray cuts the whole LAN. `apply` skips it if the config is the same; `reload` is for new geo files
  or another binary only.
- Xray gets its config on stdin; no config files on disk. Files are written with `fsx`.
- Every test instance of Xray takes a slot from `Server.slots`.
- Never log a subscription address or a key: use `subLabel`, `sub.Mask`. `[w-vpn]` lines are masked once more.
- Remnawave templates run as written: only inbounds, log, stats, metrics and api are replaced.
- A new setting needs a default in `defaults`. A change in the meaning of a stored field needs a new
  `store.Version` and a migration, also for restored backups.

## Working

- `./dev-go.sh go vet ./...`, `./dev-go.sh gofmt -l .`, `./dev-go.sh go test ./internal/<changed>`.
- The Windows part is compiled only with `./dev-go.sh env GOOS=windows go vet ./...`; `./build-windows.sh <version>`
  makes the archive in `out/`.
- `./dev-node.sh npm run check`, `./dev-node.sh npm run build`.
- During development test only what changed. The full set runs in CI on a release tag.
- Test build: `docker build --build-arg VERSION=x.y.z-test -t w-vpn:test .`, run with `--cap-add NET_ADMIN
  --device /dev/net/tun`, let the maintainer try it, and commit and release only on their word.

## Release

1. `git fetch --tags`; check that `vX.Y.Z` is free (tags, GitHub Releases, Docker Hub).
2. Write `docs/releases/vX.Y.Z.md`: short English bullets on what a user notices. Have it approved.
3. Commit on main, `git tag -a vX.Y.Z -m vX.Y.Z`, push main and the tag.
4. CI on the tag: all tests → images (`X.Y.Z`, `X.Y`, `latest`) → GitHub Release from the notes.
5. Check the run, the Release and the Docker Hub tags.
