#!/bin/sh
# Runs a tool of the web app in the pinned Node image, e.g. scripts/web.sh vite build
set -eu
cd "$(dirname "$0")/../web"
exec docker run --rm -v "$PWD:/w" -w /w node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 \
  "node_modules/.bin/$@"
