#!/bin/sh
# Build the Windows app: out/w-vpn-windows-<version>.zip
#   ./build-windows.sh 0.6.0-test1
set -eu
cd "$(dirname "$0")"
VERSION=${1:-dev}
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

./dev-node.sh npm run build >/dev/null
DIST=backend/internal/webui/dist
cp "$DIST/index.html" out/cache/index.html
trap 'rm -rf "$DIST"; mkdir -p "$DIST"; cp out/cache/index.html "$DIST/index.html"; rm -f backend/w-vpn.exe' EXIT
cp -r web/dist/. "$DIST/"
./dev-go.sh env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o w-vpn.exe .
mv backend/w-vpn.exe "$OUT/"
cp LICENSE.md "$OUT/"
(cd out && rm -f "w-vpn-windows-$VERSION.zip" && python3 -c 'import shutil,sys; shutil.make_archive(sys.argv[1], "zip", ".", "w-vpn")' "w-vpn-windows-$VERSION")
ls -l "out/w-vpn-windows-$VERSION.zip"
