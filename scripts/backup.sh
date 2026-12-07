#!/usr/bin/env bash
# Back up the database and the storage bucket (NFR-14; slice 29, chunk 29.4). Run it through
# `make backup`; docs/deploy.md ("Backups") says how a deployment schedules it.
#
# Writes backups/<UTC time>/ (git-ignored):
#   db.dump        pg_dump in the custom format (-Fc), from the postgres container
#   bucket/        a mirror of S3_BUCKET, made with the mc client of the pinned MinIO image
#   manifest.txt   the migration version and the exact row count of every table, read in the
#                  same snapshot the dump was taken from, and the number of objects mirrored
#
# make restore-test restores the newest backup into a scratch database and compares it with the
# manifest. Settings come from .env (POSTGRES_USER, POSTGRES_DB, S3_*). Refuses APP_ENV=production:
# production backups need the hosting decision (SRS 8.2), where the dump goes off the machine.

set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"
if [[ "${APP_ENV:-}" == production ]]; then
	echo "backup: refusing APP_ENV=production; see docs/deploy.md (Backups)" >&2
	exit 1
fi
: "${POSTGRES_USER:?set POSTGRES_USER (.env)}" "${POSTGRES_DB:?set POSTGRES_DB (.env)}"
: "${S3_BUCKET:?set S3_BUCKET (.env)}" "${S3_ACCESS_KEY:?}" "${S3_SECRET_KEY:?}"
endpoint=${S3_ENDPOINT:-127.0.0.1:9000}
minio_image=$(docker compose config --images minio | head -1)

dir="backups/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$dir/bucket"

# One REPEATABLE READ transaction exports its snapshot; pg_dump uses it, and the counts are read
# in it, so the manifest matches the dump exactly even while the API writes.
coproc PSQL { docker compose exec -T postgres psql -X -q -At -U "$POSTGRES_USER" -d "$POSTGRES_DB"; }
echo "BEGIN ISOLATION LEVEL REPEATABLE READ; SELECT pg_export_snapshot();" >&"${PSQL[1]}"
read -r snapshot <&"${PSQL[0]}"
cleanup() { echo "ROLLBACK;" >&"${PSQL[1]}" 2>/dev/null || true; exec {PSQL[1]}>&- 2>/dev/null || true; }
trap cleanup EXIT

docker compose exec -T postgres pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc --snapshot="$snapshot" > "$dir/db.dump"

{
	echo "SELECT 'version ' || version FROM schema_migrations;"
	# Every table's exact count, in the exported snapshot (query_to_xml runs one count per table).
	echo "SELECT 'rows ' || table_name || ' ' || (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM public.%I', table_name), false, true, '')))[1]::text FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name;"
	echo "SELECT 'end';"
} >&"${PSQL[1]}"
manifest="$dir/manifest.txt"
: > "$manifest"
while read -r line <&"${PSQL[0]}"; do
	[[ "$line" == end ]] && break
	echo "$line" >> "$manifest"
done

docker run --rm --network host --entrypoint mc -u "$(id -u):$(id -g)" -e HOME=/tmp \
	-e MC_HOST_src="http://$S3_ACCESS_KEY:$S3_SECRET_KEY@$endpoint" \
	-v "$root/$dir/bucket:/backup" "$minio_image" mirror --quiet "src/$S3_BUCKET" /backup >/dev/null
objects=$(find "$dir/bucket" -type f | wc -l)
echo "objects $objects" >> "$manifest"

size=$(du -sh "$dir" | cut -f1)
echo "Backup in $dir ($size): $(grep -c '^rows ' "$manifest") tables, $objects objects, $(grep '^version' "$manifest")."
