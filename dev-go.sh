#!/bin/sh
# Run a command in backend/ with the Go toolchain from Docker:
#   ./dev-go.sh go test ./internal/sub
#   XRAY_DIR=/dir/with/xray-and-geo ./dev-go.sh sh -c 'XRAY_BIN=/xray/xray go test ./...'
set -eu
cd "$(dirname "$0")"
IMAGE=golang:1.27-alpine
CACHE=wvpn-gocache
# Docker makes a new volume root's, and Go here runs as you
docker volume inspect "$CACHE" >/dev/null 2>&1 ||
    docker run --rm -v "$CACHE:/cache" "$IMAGE" chown "$(id -u):$(id -g)" /cache ||
    { docker volume rm "$CACHE" >/dev/null 2>&1; exit 1; }
exec docker run --rm --user "$(id -u):$(id -g)" -e HOME=/tmp \
    -e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod -v "$CACHE:/cache" \
    ${XRAY_DIR:+-v "$XRAY_DIR:/xray:ro"} \
    -v "$PWD/backend:/src" -w /src "$IMAGE" "$@"
