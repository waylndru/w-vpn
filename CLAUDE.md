# w-vpn

Xray VPN client in two forms: a RouterOS container (a Go service with an embedded Svelte UI) and a Windows 11 app
(the same service with a native window). The container runs on small routers, so RAM, CPU, new processes and writes to
the USB flash all count. This file is public: no private data in it.

## Layout

- `backend/main.go`: wiring, defaults for new settings (`defaults`), the TUN route watchdog.
- `backend/internal/api`: HTTP API and glue, one file per topic (`servers`, `subscriptions`, `merge`, `settings`,
  `geo`, `core`, `backup`, `status`, `stats`…). `server.go` has the routes and `apply` / `reload` / `change`.
- `backend/internal/xray`: config builder, supervisor (`process.go`), log buffer, delay tests, Xray versions.
- `backend/internal/store`: the state, one JSON file. `sub`, `links`: subscriptions and share links.
  `netsetup`: ip rules and the kill switch. `geostore`: geo files of the configs. `fsx`: file writes that survive a power cut.
- Windows app: `w-vpn-service.exe` is this backend: `main_windows.go` (commands, wiring),
  `internal/desktop` (service, system proxy, kill switch, pipe, uplink), `internal/xray/desktop.go` (its inbounds).
  `xray.Desktop` is nil on a router. The app and the routers are independent. Ideas: `docs/windows-app-ideas.md`.
- `windows/`: its window and tray, `w-vpn.exe` (C#, Avalonia, no web page inside). It runs without administrator
  rights and talks to the same HTTP API over the pipe `\\.\pipe\w-vpn`, without a login.
  On a PC there is no web page, no login and no open port. `MainWindow` is the title bar and `Blend` (theme, language),
  `MainView` the rest; the look and motion are the web's, number for number:
  `Controls/{Backdrop,Glass,Lens,PowerRing,Moving,Charts}.cs` and `Views/Motion.axaml` follow `ArrowField.svelte`, `style.css`, `lens.js`,
  `motion.js`, `SpeedChart.svelte`, `BalancerHealth.svelte`. While the window is resized, painted pictures are stretched (`Motion.Calm`).
  The arrows fly while the window is visible and Windows allows animations; without a graphics card it draws in memory (`Core/Graphics.cs`).
  It also manages routers: `Hub` holds a `Shell` (poll, pages, dialogs) for this PC and one for each router; the views are
  the same. `Core/Routers.cs` is the way to a router: http and RFC 1918 addresses only, checked where it connects;
  the password is kept encrypted by Windows (DPAPI) in `window.json`. `shots/RouterChecks.cs` tests it with every `shots.sh`.
- `web/src`: `pages`, `components`, `lib` (`status.svelte.js` is the one status poll of the app).
  Only for routers. It looks and works like the Windows window: change both. Every text is a pair where it is used, `tr('Save', 'Сохранить')`.
  Switches save at once, typed fields wait for Save; both send only what changed (`lib/settings.js`).
- `README.md` is short and common to all; each platform has its guide: `docs/mikrotik.md`, `docs/windows.md`. A new platform
  is a row in the table and a guide.
- The repository was `w-vpn-mikrotik` until 0.6.0. The Docker image keeps that name, because routers update from it, and
  so does the Go module. Never create a repository with the old name:
  GitHub's redirect would stop.

## Rules that are easy to break

- `store.Get()` is a shared snapshot: replace `Config`, `Outbound`, `History`, never change their bytes in place.
- `store.Update` writes to flash; results of tests and the like go through `UpdateQuiet` (memory only).
- User changes that affect Xray's config go through `Server.change`, which tests the config before saving.
- A restart of Xray cuts the whole LAN. `apply` skips it if the config is the same; `reload` is for new geo files
  or another binary only.
- Xray gets its config on stdin; no config files on disk. Files are written with `fsx`.
- Geo files a config brings (`geodata` in Xray JSON) live in `geostore`: one copy by content, hard links for each
  Xray. `Env.AssetDir` holds only the common pair. The Xray process updates its own links by the config's schedule.
- The HWID is random, made at the first start and never changed after that: not by settings, not by a backup, which does not
  hold it either. A backup goes both ways between a router and a PC: what only one of them has or
  what names the device (`backup.go`) is restored only on the same platform. A new such setting has to be added there. `routing` headers of other apps (`happ://`, `incy://`) are ignored.
- Every test instance of Xray takes a slot from `Server.slots`.
- Never log a subscription address or a key: use `subLabel`, `sub.Mask`. `[w-vpn]` lines are masked once more.
- Remnawave templates run as written: only inbounds, log, stats, metrics and api are replaced.
- Windows: the kill switch goes up before Xray starts and down after it stops (`applyWith`). Xray's TUN blocks port 53
  for everyone else, so the service asks for names through Windows, and by itself only while the VPN is down.
- The window trims its code: JSON only through `Core/Models.cs`, bindings compiled, texts in `Core/L.cs` (two languages).
- A new setting needs a default in `defaults`. A change in the meaning of a stored field needs a new
  `store.Version` and a migration, also for restored backups.

## Working

- `./dev-go.sh go vet ./...`, `./dev-go.sh gofmt -l .`, `./dev-go.sh go test ./internal/<changed>`.
- The Windows part is compiled only with `./dev-go.sh env GOOS=windows go vet ./...`; `./build-windows.sh <version>`
  makes the archive and its `.sha256` in `out/`. `windows/shots.sh` checks the window and draws its pages to `out/shots`
  with made-up data.
- A new package in the Windows app: `THIRD-PARTY-NOTICES.md`, and `docs/licenses` if it comes without its licence text.
- `./dev-node.sh npm run check`, `./dev-node.sh npm run build`.
- During development test only what changed. The full set runs in CI on a release tag.
- Test build: `docker build --build-arg VERSION=x.y.z-test -t w-vpn:test .`, run with `--cap-add NET_ADMIN
  --device /dev/net/tun`, let the maintainer try it, and commit and release only on their word.

## Release

The container and the app share one version, one tag and one GitHub Release. A fix in only one of them raises both, and
the notes say so ("nothing changes for routers").

1. `git fetch --tags`; check that `vX.Y.Z` is free (tags, GitHub Releases, Docker Hub).
2. Write `docs/releases/vX.Y.Z.md`: short English bullets on what a user notices. Have it approved.
3. If the Windows build or the workflow changed: run the workflow by hand on main (`gh workflow run build.yml`). It
   builds only the Windows app, as an artifact of the run, and publishes nothing.
4. Commit on main, `git tag -a vX.Y.Z -m vX.Y.Z`, push main and the tag.
5. CI on the tag: all tests and the Windows app → images (`X.Y.Z`, `X.Y`, `latest`) → GitHub Release from the notes with
   `w-vpn-windows-X.Y.Z.zip` and `.sha256`. If the tests or the Windows build fail, no image is pushed.
6. Check the run, the Release with its two files, and the Docker Hub tags.

Test builds of the app: tag `windows-vX.Y.Z-beta.N`, `./build-windows.sh X.Y.Z-beta.N`, and by hand a GitHub pre-release
with the two files. Never a `v*` tag for a test: every `v*` moves `latest`, which routers update to.
