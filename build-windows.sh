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
trap 'rm -rf "$DIST"; mkdir -p "$DIST"; cp out/cache/index.html "$DIST/index.html"; rm -f backend/w-vpn-service.exe' EXIT
cp -r web/dist/. "$DIST/"
./dev-go.sh env GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o w-vpn-service.exe .
mv backend/w-vpn-service.exe "$OUT/"

# the window; its packages and what the compiler keeps stay in out/cache
mkdir -p out/cache/dotnet
docker run --rm --memory 850m --cpus 0.8 --user "$(id -u):$(id -g)" -e HOME=/h -e DOTNET_CLI_HOME=/h \
    -e DOTNET_CLI_TELEMETRY_OPTOUT=1 -e DOTNET_NOLOGO=1 -e DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1 \
    -v "$PWD/out/cache/dotnet:/h" -v "$PWD:/src" -w /src/windows mcr.microsoft.com/dotnet/sdk:10.0 \
    dotnet publish -v q -r win-x64 -c Release -p:InformationalVersion="$VERSION" \
    -p:BaseIntermediateOutputPath=/h/obj/ -p:BaseOutputPath=/h/bin/ -o /src/out/cache/window w-vpn.csproj
cp out/cache/window/w-vpn.exe "$OUT/"
cp windows/Assets/Fonts/Onest-OFL.txt "$OUT/"
cp windows/Assets/Fonts/README.md "$OUT/FONTS.md"
cp LICENSE.md "$OUT/"
(cd out && rm -f "w-vpn-windows-$VERSION.zip" && python3 -c 'import shutil,sys; shutil.make_archive(sys.argv[1], "zip", ".", "w-vpn")' "w-vpn-windows-$VERSION")
ls -l "out/w-vpn-windows-$VERSION.zip"
