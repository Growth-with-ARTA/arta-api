#!/usr/bin/env bash
# Dump harian database arta. Dipasang di /opt/arta, dijalankan arta-backup.timer.
set -euo pipefail
umask 077

container=${PG_CONTAINER:-sela-db-postgres-1}
user=${PG_USER:-postgres}
dir=${BACKUP_DIR:-/opt/arta/backups}
keep_days=14

mkdir -p "$dir"
out=$dir/daily-$(date -u +%Y%m%dT%H%M%SZ).dump
trap 'rm -f "$out.part"' EXIT
# rate_limits hanya berlaku beberapa menit dan berasal dari alamat IP.
docker exec "$container" pg_dump -U "$user" -d arta -Fc --exclude-table-data=rate_limits >"$out.part"
# Dump yang terpotong tidak punya daftar isi yang utuh.
docker exec -i "$container" pg_restore -l <"$out.part" >/dev/null
mv "$out.part" "$out"
find "$dir" -name 'daily-*.dump' -mtime +"$keep_days" -delete
echo "$out"
