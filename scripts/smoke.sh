#!/usr/bin/env sh
# End-to-end check of a built image: starts the production compose file under its
# own project name, signs up, fills every kind of record over HTTP and then
# proves that none of it is readable in a database dump.
# Usage: scripts/smoke.sh [image]   (needs Docker and Python 3)
set -eu
cd "$(dirname "$0")/../deploy"
export CS_IMAGE="${1:-coverstack:latest}" CS_PORT="127.0.0.1:${CS_SMOKE_PORT:-18099}"
URL="http://localhost:${CS_SMOKE_PORT:-18099}"
dc() { docker compose -p coverstack-smoke "$@"; }
TMP=$(mktemp -d)
trap 'dc down -v --timeout 2 >/dev/null 2>&1; rm -rf "$TMP"' EXIT
./gen-secrets.sh >/dev/null
dc up -d --no-build --wait --wait-timeout 90
TOKEN=$(dc logs --no-color app | sed -n 's/.*"setup_token":"\([^"]*\)".*/\1/p' | tail -1)
python3 ../scripts/demo.py "$URL" "$TOKEN" "$TMP/login.json"

dc exec -T db pg_dump -U coverstack --inserts coverstack > "$TMP/dump.sql"
grep -q "INSERT INTO public.records" "$TMP/dump.sql" || { echo "no records in the dump"; exit 1; }
for word in Zuhause Wocheneinkauf Wasserhahn Musterwerk Beispiel Gehalt Privathaftpflicht Ostsee Versicherungsschein paperless.example "+49 30 23125" DE89370400440532013000 %PDF; do
  # bytea columns are dumped as hex: look for both forms. No bare digits here:
  # a few of them turn up in random hex by chance.
  hex=$(printf %s "$word" | od -An -tx1 | tr -d ' \n')
  if grep -qiF -e "$word" -e "$hex" "$TMP/dump.sql"; then echo "PLAINTEXT IN DATABASE: $word"; exit 1; fi
done
echo "database dump: no plaintext"

status() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
test "$(status "$URL/api/contracts")" = 401
test "$(status -X POST -H 'Sec-Fetch-Site: cross-site' -H 'Content-Type: application/json' -d '{}' "$URL/api/auth/login")" = 403
curl -sI "$URL/" | grep -qi "^content-security-policy: default-src 'none'"
test "$(docker image inspect "$CS_IMAGE" --format '{{.Config.User}}')" = "65532:65532"
! docker run --rm --entrypoint /bin/sh "$CS_IMAGE" -c true 2>/dev/null || { echo "the image contains a shell"; exit 1; }
echo "smoke test passed"
