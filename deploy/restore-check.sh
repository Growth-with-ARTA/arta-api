#!/usr/bin/env bash
# Memulihkan sebuah dump ke database sementara, menghitung isinya, lalu
# membuang database itu. Database arta tidak disentuh.
# Pakai: restore-check.sh <file.dump>
set -euo pipefail

container=${PG_CONTAINER:-sela-db-postgres-1}
user=${PG_USER:-postgres}
check=arta_restore_check
dump=${1:?Pakai: restore-check.sh <file.dump>}
test -s "$dump"

pg() { docker exec -i "$container" "$@"; }

trap 'pg dropdb -U "$user" --if-exists --force "$check"' EXIT
pg dropdb -U "$user" --if-exists --force "$check"
pg createdb -U "$user" "$check"
pg pg_restore -U "$user" -d "$check" --no-owner --no-privileges --exit-on-error <"$dump"
pg psql -U "$user" -d "$check" -v ON_ERROR_STOP=1 -c "
  SELECT (SELECT version FROM schema_migrations) AS migrasi,
         (SELECT NOT dirty FROM schema_migrations) AS bersih,
         (SELECT count(*) FROM users) AS akun"
echo "Restore berhasil: $dump"
