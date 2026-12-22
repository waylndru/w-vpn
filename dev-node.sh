#!/bin/sh
# Run a command in web/ with Node from Docker: ./dev-node.sh npm run build
set -eu
cd "$(dirname "$0")"
exec docker run --rm --user "$(id -u):$(id -g)" -e HOME=/tmp \
    -e npm_config_cache=/cache -v wvpn-npm:/cache \
    -v "$PWD/web:/app" -w /app node:24-alpine "$@"
