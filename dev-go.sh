#!/bin/sh
# Run a command in backend/ with the Go toolchain from Docker:
#   ./dev-go.sh go test ./internal/sub
#   XRAY_DIR=/dir/with/xray-and-geo ./dev-go.sh sh -c 'XRAY_BIN=/xray/xray go test ./...'
set -eu
cd "$(dirname "$0")"
exec docker run --rm --user "$(id -u):$(id -g)" -e HOME=/tmp \
    -e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod -v wvpn-gocache:/cache \
    ${XRAY_DIR:+-v "$XRAY_DIR:/xray:ro"} \
    -v "$PWD/backend:/src" -w /src golang:1.27-alpine "$@"
