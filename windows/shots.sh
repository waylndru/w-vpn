#!/bin/sh
# Draw the window's pages to ../out/shots/*.png with made-up data (needs only Docker).
# With names, only those pages, and what a frame costs: ./shots.sh on off
set -eu
cd "$(dirname "$0")/.."
docker build -q -t wvpn-shots - >/dev/null <<'D'
FROM mcr.microsoft.com/dotnet/sdk:10.0
RUN apt-get update -qq && apt-get install -yqq libfontconfig1 fonts-dejavu-core >/dev/null
D
mkdir -p out/shots out/cache/dotnet
docker run --rm --memory "${WVPN_BUILD_MEMORY:-850m}" --cpus "${WVPN_BUILD_CPUS:-0.8}" --user "$(id -u):$(id -g)" -e HOME=/h -e DOTNET_CLI_HOME=/h -e DOTNET_CLI_TELEMETRY_OPTOUT=1 \
    -e DOTNET_NOLOGO=1 -e DOTNET_SYSTEM_GLOBALIZATION_INVARIANT=1 -v "$PWD/out/cache/dotnet:/h" -v "$PWD:/src" -w /src/windows wvpn-shots \
    dotnet run -v q -p:Shots=true -p:Version=0.6.1 -p:BaseIntermediateOutputPath=/h/shots-obj/ -p:BaseOutputPath=/h/shots-bin/ -- /src/out/shots "$@"
[ $# -gt 0 ] || ls out/shots
