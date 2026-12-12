#!/usr/bin/env bash
# Fresh schema: every migration in the working tree applies to an empty Postgres, and the result
# matches the models (check and drift). It also refuses a migration that exists at the base ref and
# was edited or removed.
#
# It never touches a database that already has migrations applied, so it must never see a real one.
# Locally it starts a throwaway Postgres container that exists only while the script runs. CI passes
# FRESH_PG_URL, the Postgres that bmizerany/setup-postgres starts on the runner.
#
# Usage: scripts/schema-fresh.sh [base-ref]   (default: origin/master). Run it through
# `make schema-fresh`.
set -euo pipefail

BASE_REF=${1:-origin/master}
MIGRATIONS_DIR=internal/app/migrations
VERSIONS_DIR=$MIGRATIONS_DIR/versions
PG_IMAGE=docker.io/library/postgres:18.6-alpine

cd "$(dirname "$0")/.."

url=${FRESH_PG_URL:-}

tools="git go"
if [ -z "$url" ]; then
	tools="$tools docker"
fi

for cmd in $tools; do
	if ! command -v "$cmd" >/dev/null 2>&1; then
		echo "schema-fresh: $cmd is not on PATH" >&2
		exit 1
	fi
done

if ! git rev-parse --verify --quiet "$BASE_REF^{commit}" >/dev/null; then
	echo "schema-fresh: unknown git ref $BASE_REF (fetch it first)" >&2
	exit 1
fi

if git cat-file -e "$BASE_REF:$VERSIONS_DIR" 2>/dev/null; then
	changed=$(git diff --name-only --diff-filter=MDR "$BASE_REF" -- "$VERSIONS_DIR" | grep '\.sql$' || true)
	if [ -n "$changed" ]; then
		echo "schema-fresh: migrations merged on $BASE_REF were edited or removed; add a new one instead:" >&2
		echo "$changed" >&2
		exit 1
	fi
fi

tmp=$(mktemp -d)
container=""

cleanup() {
	if [ -n "$container" ]; then
		docker rm -f "$container" >/dev/null 2>&1 || true
	fi
	rm -rf "$tmp"
}
trap cleanup EXIT

if [ -z "$url" ]; then
	container=$(docker run -d --rm -e POSTGRES_PASSWORD=fresh -p 127.0.0.1::5432 "$PG_IMAGE")
	port=$(docker port "$container" 5432/tcp | head -n1 | sed 's/.*://')
	url="postgres://postgres:fresh@127.0.0.1:$port/postgres?sslmode=disable"

	for _ in $(seq 30); do
		if docker exec "$container" pg_isready -U postgres -h 127.0.0.1 >/dev/null 2>&1; then
			break
		fi
		sleep 1
	done
	docker exec "$container" pg_isready -U postgres -h 127.0.0.1 >/dev/null
fi

go build -o "$tmp/migrate" ./cmd/migrate
migrate() {
	local cmd=$1
	shift
	"$tmp/migrate" "$cmd" --dsn "$url" "$@"
}

if migrate status | grep -qE '[[:space:]]applied[[:space:]]'; then
	echo "schema-fresh: the database already has migrations applied; it needs a throwaway one" >&2
	exit 1
fi

echo "== up"
migrate up
echo "== check"
migrate check
echo "== drift"
migrate drift
migrate status

echo "schema-fresh: every migration applies and the database matches the models"
