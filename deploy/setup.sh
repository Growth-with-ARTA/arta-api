#!/usr/bin/env bash
# Menyiapkan database dan .env ARTA di VPS. Dijalankan pengelola dari /opt/arta:
#   ./setup.sh https://NAMA-PROYEK.pages.dev
# Password database dan kunci JWT dibuat di sini; email dan kunci Brevo
# ditanyakan. Tidak ada nilai rahasia yang ditampilkan. Bila .env sudah ada,
# skrip berhenti tanpa mengubah apa pun.
set -euo pipefail
umask 077
cd "$(dirname "$0")"

container=${PG_CONTAINER:-sela-db-postgres-1}
user=${PG_USER:-postgres}
network=${PROXY_NETWORK:-sela-vps_default}
web=${1:?Pakai: ./setup.sh https://NAMA-PROYEK.pages.dev}

[[ $web =~ ^https://[a-z0-9.-]+$ ]] || { echo "Alamat web harus seperti https://contoh.pages.dev, tanpa garis miring di akhir." >&2; exit 1; }
[ ! -e .env ] || { echo ".env sudah ada. Ubah langsung di file itu." >&2; exit 1; }
subnet=$(docker network inspect "$network" -f '{{range .IPAM.Config}}{{println .Subnet}}{{end}}' | grep . | paste -sd,)
[ -n "$subnet" ] || { echo "Subnet $network tidak ditemukan." >&2; exit 1; }

ask() { # ask <variabel> <pertanyaan> [-s untuk menyembunyikan ketikan]
  local value=
  while [ -z "$value" ]; do
    read -r ${3:-} -p "$2: " value
    [ -z "${3:-}" ] || echo
  done
  printf -v "$1" %s "$value"
}
ask admin_email "Email admin"
ask smtp_from "Alamat pengirim khusus ARTA (sudah diverifikasi di Brevo)"
ask smtp_username "Login SMTP Brevo"
ask smtp_password "Kunci SMTP Brevo (tidak terlihat saat diketik)" -s

random() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }
db_password=$(random)
jwt_secret=$(random)

sql() { docker exec -i "$container" psql -qtA -U "$user" -v ON_ERROR_STOP=1 "$@"; }
[ -n "$(sql -c "SELECT 1 FROM pg_roles WHERE rolname = 'arta_app'")" ] || sql -c "CREATE ROLE arta_app LOGIN"
# Lewat stdin dan tanpa log, supaya password tidak tertinggal di mana pun.
sql <<SQL
SET log_statement = 'none';
SET log_min_duration_statement = -1;
SET log_min_error_statement = 'panic';
ALTER ROLE arta_app PASSWORD '$db_password';
SQL
[ -n "$(sql -c "SELECT 1 FROM pg_database WHERE datname = 'arta'")" ] || sql -c "CREATE DATABASE arta OWNER arta_app"
sql -d arta -c "CREATE EXTENSION IF NOT EXISTS citext" -c "CREATE EXTENSION IF NOT EXISTS vector"

trap 'rm -f .env.part' EXIT
cat >.env.part <<ENV
ARTA_IMAGE=ghcr.io/growth-with-arta/arta-api
ARTA_VERSION=${ARTA_VERSION:-v0.1.0}
APP_ENV=production
APP_PORT=8080
APP_BASE_URL=https://arta.191.222.34.92.sslip.io
WEB_BASE_URL=$web
WEB_ORIGINS=$web
TRUSTED_PROXIES=$subnet
ADMIN_EMAIL=$admin_email
REGISTRATION_EMAILS_PER_DAY=30
DATABASE_URL=postgres://arta_app:$db_password@sela-postgres:5432/arta?sslmode=disable
DATABASE_MAX_OPEN_CONNS=5
GOMEMLIMIT=200MiB
JWT_ACCESS_SECRET=$jwt_secret
JWT_ACCESS_TTL=15m
JWT_REFRESH_TTL=720h
SMTP_HOST=smtp-relay.brevo.com
SMTP_PORT=587
SMTP_USERNAME=$smtp_username
SMTP_PASSWORD='$smtp_password'
SMTP_FROM='ARTA <$smtp_from>'
ENV
mv .env.part .env
echo "Database arta dan /opt/arta/.env siap. Berikutnya: docker compose pull, lalu docker compose up -d."
