#!/bin/sh
# Live-leg runner: disposable localhost PG18, mirrored schema, full
# race suite, teardown on exit. The password is a throwaway fixture
# credential for the disposable container only; never reused.
set -eu

name="studio-ui-pgtest-$$"
cleanup() { docker rm -f "$name" >/dev/null 2>&1 || true; }
trap cleanup EXIT INT TERM

docker run -d --rm --name "$name" -e POSTGRES_PASSWORD=uitest \
  -p 127.0.0.1::5432 postgres:18-alpine >/dev/null
i=0
while ! docker exec "$name" pg_isready -U postgres >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -ge 30 ]; then echo "pg not ready" >&2; exit 1; fi
  sleep 1
done
docker exec -i "$name" psql -U postgres -v ON_ERROR_STOP=1 -q \
  < internal/ui/testdata/pgtest_schema.sql
port=$(docker port "$name" 5432 | head -1 | sed 's/.*://')
TEST_PG_DSN="postgres://postgres:uitest@127.0.0.1:$port/postgres?sslmode=disable" \
  go test -race ./...
