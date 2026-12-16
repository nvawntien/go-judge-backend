#!/bin/sh
# Build-time reference from the pinned PostgreSQL/Goose binaries and SQL bytes.
set -eu
cd /migrations
base=$(mktemp -d)
trap 'pg_ctl -D "$base/data" -m immediate stop >/dev/null 2>&1 || true; rm -rf "$base"' EXIT
initdb -A trust --no-locale -E UTF8 -D "$base/data" >/dev/null
pg_ctl -D "$base/data" -o "-k $base -c listen_addresses=''" -w start >/dev/null
export PGHOST="$base"
owners="auth problem submission notification"
case "$(cat /migrations/release.version)" in 3) ;; 4) owners="$owners contest" ;; 13|14) owners="$owners contest learning discussion analytics" ;; 9|10|11|12) owners="$owners contest learning discussion" ;; 5|6|7|8) owners="$owners contest learning" ;; *) exit 1 ;; esac
for owner in $owners; do
    PGDATABASE="${owner}_db"
    createdb "$PGDATABASE"
    export PGDATABASE
    target=$(cat "$owner.version")
    catalog=/platform/catalog.sql
    case "$owner" in notification|contest|learning|discussion|analytics) catalog=/platform/notification-catalog.sql ;; esac
    version=0
    while [ "$version" -le "$target" ]; do
        if [ "$version" -gt 0 ]; then
            goose -dir "$owner" postgres "dbname=$PGDATABASE" up-to "$version"
        fi
        psql -XqAtv ON_ERROR_STOP=1 -f "$catalog" > "$owner.$version.catalog"
        version=$((version + 1))
    done
done
