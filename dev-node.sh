#!/bin/sh
# Run a command in web/ with Node from Docker.
exec sg docker -c "docker run --rm --user $(id -u):$(id -g) -e HOME=/tmp -e npm_config_cache=/cache -v wvpn-npm:/cache -v $(cd "$(dirname "$0")" && pwd)/web:/app -w /app node:24-alpine $*"
