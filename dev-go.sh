#!/bin/sh
# Run a Go command in the backend with the Go toolchain from Docker.
exec sg docker -c "docker run --rm --user $(id -u):$(id -g) -e HOME=/tmp -e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod -v wvpn-gocache:/cache -v $(pwd)/backend:/src -v ${XRAY_DIR:-/nonexistent}:/xray -w /src golang:1.27-alpine $*"
