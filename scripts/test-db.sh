#!/usr/bin/env sh
# Runs the API tests against a throw-away PostgreSQL 18.
# Usage: scripts/test-db.sh [go test flags]
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PG=$(sed -n 's/^ *image: \(postgres:.*\)/\1/p' "$ROOT/deploy/docker-compose.yml")
GO=$(sed -n 's/^  \(golang:.*\) go "\$@"$/\1/p' "$ROOT/scripts/go.sh")
DB=$(docker run -d --rm --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD=test "$PG" -c fsync=off)
trap 'docker stop -t 0 "$DB" >/dev/null' EXIT
until docker exec "$DB" pg_isready -q -h 127.0.0.1 -U postgres; do sleep 0.3; done
docker run --rm --network "container:$DB" -v "$ROOT":/src -w /src \
  -v coverstack-gomod:/go/pkg/mod -v coverstack-gocache:/root/.cache/go-build \
  -e CGO_ENABLED=0 -e CS_TEST_DB_URL="postgres://postgres:test@127.0.0.1:5432/postgres?sslmode=disable" \
  "$GO" go test -count=1 -run TestDB "$@" ./internal/httpapi
