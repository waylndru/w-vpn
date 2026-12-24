#!/bin/sh
# Build the Windows app: out/w-vpn-windows-<version>.zip and its .sha256
#   ./build-windows.sh 0.6.0-test1
# WVPN_BUILD_MEMORY and WVPN_BUILD_CPUS: what the window's compiler may take (850m, 0.8).
set -eu
cd "$(dirname "$0")"
VERSION=${1:-dev}
# Windows wants four numbers: 0.6.0-beta.3 is 0.6.0.0, "dev" is 0.0.0.0
NUMBERS=$(printf '%s\n' "$VERSION" | sed -nE 's/^([0-9]+\.[0-9]+\.[0-9]+)([-+].*)?$/\1/p')
NUMBERS=${NUMBERS:-0.0.0}.0
XRAY=$(sed -n 's/^ARG XRAY_VERSION=//p' Dockerfile)
OUT=out/w-vpn
rm -rf "$OUT" && mkdir -p "$OUT/xray" out/cache

ZIP=out/cache/xray-windows-64-$XRAY.zip
if [ ! -f "$ZIP" ]; then
    URL=https://github.com/XTLS/Xray-core/releases/download/$XRAY/Xray-windows-64.zip
    curl -fsSL -o "$ZIP.tmp" "$URL"
    WANT=$(curl -fsSL "$URL.dgst" | grep -i 'SHA2-256' | awk '{print $NF}')
    echo "$WANT  $ZIP.tmp" | sha256sum -c - >/dev/null
    mv "$ZIP.tmp" "$ZIP"
fi
unzip -qo "$ZIP" xray.exe wintun.dll LICENSE LICENSE-Wintun -d "$OUT/xray"

trap 'rm -f backend/w-vpn-service.exe' EXIT
./dev-go.sh env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o w-vpn-service.exe .
mv backend/w-vpn-service.exe "$OUT/"

# the window; its packages and what the compiler keeps stay in out/cache
mkdir -p out/cache/dotnet
docker run --rm --memory "${WVPN_BUILD_MEMORY:-850m}" --cpus "${WVPN_BUILD_CPUS:-0.8}" --user "$(id -u):$(id -g)" -e HOME=/h -e DOTNET_CLI_HOME=/h \
    -e DOTNET_CLI_TELEMETRY_OPTOUT=1 -e DOTNET_NOLOGO=1 -e DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1 \
    -v "$PWD/out/cache/dotnet:/h" -v "$PWD:/src" -w /src/windows mcr.microsoft.com/dotnet/sdk:10.0 \
    dotnet publish -v q -r win-x64 -c Release -p:InformationalVersion="$VERSION" -p:FileVersion="$NUMBERS" \
    -p:BaseIntermediateOutputPath=/h/obj/ -p:BaseOutputPath=/h/bin/ -o /src/out/cache/window w-vpn.csproj
cp out/cache/window/w-vpn.exe "$OUT/"
cp windows/Assets/Fonts/Onest-OFL.txt "$OUT/"
cp windows/Assets/Fonts/README.md "$OUT/FONTS.md"
cp LICENSE.md THIRD-PARTY-NOTICES.md "$OUT/"

# The licences of what is inside the two programs, out of the very packages they are built from;
# docs/licenses has those of packages that come without the text.
cp -R docs/licenses "$OUT/"
# shellcheck disable=SC2016
./dev-go.sh sh -euc '
    all=$(mktemp -d)
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go list -deps \
        -f "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}" . >/tmp/list
    echo "Go $(go env GOVERSION) $(go env GOROOT)" >>/tmp/list
    sort -u /tmp/list | while read -r name version dir; do
        [ -n "$name" ] || continue
        mkdir -p "$all/$name"
        cp "$dir/LICENSE"* "$all/$name/" # stops the build if there is none
        for f in "$dir/PATENTS"* "$dir/NOTICE"*; do [ ! -f "$f" ] || cp "$f" "$all/$name/"; done
        echo "$name $version" >>"$all/versions.txt"
    done
    chmod -R u+w "$all"
    tar -c -C "$all" .' >out/cache/go-licenses.tar
mkdir "$OUT/licenses/w-vpn-service"
tar -xf out/cache/go-licenses.tar -C "$OUT/licenses/w-vpn-service"
python3 - out/cache/dotnet "$OUT/licenses" <<'PY'
import json, os, re, shutil, sys

cache, out = sys.argv[1:]
assets = json.load(open(cache + "/obj/project.assets.json"))
runtime = "Microsoft.NETCore.App.Runtime.win-x64"
# for other systems, or used only while building
absent = re.compile(r"\.(linux|macos|webassembly)$|^avalonia\.(x11|native|freedesktop|buildservices|remote)|^tmds\.|illink", re.I)
packages = [k.split("/") for k, v in assets["targets"]["net10.0/win-x64"].items() if v["type"] == "package"]
shipped = [[d["name"], d["version"].strip("[]").split(",")[0]] for f in assets["project"]["frameworks"].values()
           for d in f["downloadDependencies"] if d["name"] == runtime]
if not shipped:
    sys.exit("no .NET runtime among the packages")
versions = []
for name, version in sorted(packages + shipped):
    if absent.search(name):
        continue
    src = f"{cache}/.nuget/packages/" + f"{name}/{version}".lower()
    texts = [f for f in os.listdir(src) if re.match(r"(licen[sc]e|notice|third-?party-?notices)(\.\w+)?$", f, re.I)]
    for f in texts:
        os.makedirs(f"{out}/{name}", exist_ok=True)
        shutil.copyfile(f"{src}/{f}", f"{out}/{name}/{f}")
    if not texts and not os.path.isdir(f"{out}/{name.split('.')[0]}"):
        sys.exit(f"{name} {version} comes without its licence: add the text to docs/licenses")
    versions.append(f"{name} {version}\n")
with open(out + "/versions.txt", "w") as f:
    f.writelines(versions)
PY

NAME=w-vpn-windows-$VERSION
cd out
rm -f "$NAME.zip" "$NAME.zip.sha256"
python3 -c 'import shutil,sys; shutil.make_archive(sys.argv[1], "zip", ".", "w-vpn")' "$NAME"
sha256sum "$NAME.zip" >"$NAME.zip.sha256"
ls -l "$NAME.zip"
cat "$NAME.zip.sha256"
