# Third-party software in the Windows app

w-vpn itself is under the PolyForm Noncommercial License (`LICENSE.md`). The Windows archive also holds the software
below, under its own licenses. The full texts are in the archive, at the paths named here; `versions.txt` in
`licenses/` and in `licenses/w-vpn-service/` lists the exact versions of a build.

## Separate files

| File | What | License | Text |
|---|---|---|---|
| `xray/xray.exe` | [Xray-core](https://github.com/XTLS/Xray-core), unchanged from its release; the source is there | MPL-2.0 | `xray/LICENSE` |
| `xray/wintun.dll` | [Wintun](https://www.wintun.net), unchanged | Prebuilt Binaries License | `xray/LICENSE-Wintun` |

## Inside w-vpn.exe

| What | License | Text |
|---|---|---|
| [.NET runtime](https://github.com/dotnet/dotnet) | MIT, with parts under others | `licenses/Microsoft.NETCore.App.Runtime.win-x64/` |
| [System.Security.Cryptography.ProtectedData](https://github.com/dotnet/dotnet) | MIT: the license of the .NET runtime | `licenses/System.Security.Cryptography.ProtectedData/` (notices) |
| [Avalonia](https://github.com/AvaloniaUI/Avalonia) | MIT, with parts under others | `licenses/Avalonia/` |
| [MicroCom](https://github.com/kekekeks/MicroCom) | MIT | `licenses/MicroCom/` |
| [CommunityToolkit.Mvvm](https://github.com/CommunityToolkit/dotnet) | MIT, with parts under others | `licenses/CommunityToolkit.Mvvm/` |
| [SkiaSharp](https://github.com/mono/SkiaSharp), with [Skia](https://skia.org) and what it uses | MIT; BSD-3-Clause and others | `licenses/SkiaSharp/`, `licenses/SkiaSharp.NativeAssets.Win32/` |
| [HarfBuzzSharp](https://github.com/mono/SkiaSharp), with [HarfBuzz](https://github.com/harfbuzz/harfbuzz) | MIT; Old MIT | `licenses/HarfBuzzSharp/`, `licenses/HarfBuzzSharp.NativeAssets.Win32/` |
| [ANGLE](https://github.com/AvaloniaUI/angle), built by Avalonia | BSD-3-Clause | `licenses/Avalonia.Angle.Windows.Natives/` |
| [Onest](https://github.com/google/fonts/tree/main/ofl/onest), the font | OFL-1.1 | `Onest-OFL.txt`, changes in `FONTS.md` |
| Country flags of [Twemoji](https://github.com/jdecked/twemoji), as a font by [TalkJS](https://github.com/talkjs/country-flag-emoji-polyfill) | [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/legalcode); MIT | `licenses/Twemoji/` |

## Inside w-vpn-service.exe

| What | License | Text in `licenses/w-vpn-service/` |
|---|---|---|
| [Go](https://go.dev), its runtime and standard library | BSD-3-Clause | `Go/` |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto), [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | BSD-3-Clause | `golang.org/x/` |
| [go-winio](https://github.com/Microsoft/go-winio) | MIT | `github.com/Microsoft/go-winio/` |
| [wf](https://github.com/tailscale/wf) | BSD-3-Clause | `github.com/tailscale/wf/` |
| [netipx](https://github.com/go4org/netipx) | BSD-3-Clause | `go4.org/netipx/` |

## For whoever changes the packages

`build-windows.sh` copies the texts out of the packages it builds from, and stops if one has none. Only what does not
come in a package is kept in the repository, in `docs/licenses/`, copied unchanged from the project's own repository:

- `Avalonia/`: tag 12.2.2 (commit `544998e`). A new version of Avalonia: take both files again.
- `MicroCom/`: version 0.11.7 (commit `cd2fa3c`).
- `Twemoji/`: country-flag-emoji-polyfill, `LICENSE.md`.
