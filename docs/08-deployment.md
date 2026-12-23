# Deployment

Belum ada yang terpasang. Dokumen ini rencana untuk dijalankan di F1.4. Preflight dijalankan di F1.0, lalu diulang sesaat sebelum deploy karena memori bebas berubah.

## Tempat

VPS 2 vCPU, 4 GB RAM, 20 GB NVMe di Jakarta yang sudah menjalankan stack lain. Caddy milik stack `sela-vps` sudah memegang port 80 dan 443, jadi ARTA **tidak** membawa Caddy sendiri.

- API: `https://arta.191.222.34.92.sslip.io/api/v1`
- Dokumentasi API: `https://arta.191.222.34.92.sslip.io/docs`

## Preflight

Jalankan di VPS sebelum deploy pertama.

```bash
free -h                   # kolom "available" minimal 500 MB
df -h /                   # ruang kosong minimal 3 GB
docker stats --no-stream  # memori tiap container
docker network ls         # harus ada sela-db dan sela-vps_default
```

Pada 2026-12-23 panel penyedia menunjukkan RAM terpakai 86%, kira-kira 550 MB tersisa. Angka panel bisa ikut menghitung cache, jadi yang menentukan adalah `available`. Kalau kurang dari 500 MB, kosongkan memori dulu sebelum deploy.

## Database

Instance Postgres `sela-db` dipakai bersama, dengan database dan peran sendiri. Jalankan sekali:

```bash
docker exec -it sela-db-postgres-1 psql -U postgres
```

```sql
CREATE ROLE arta_app LOGIN;
\password arta_app
CREATE DATABASE arta OWNER arta_app;
\connect arta
CREATE EXTENSION citext;
CREATE EXTENSION vector;
```

## Image

Jangan build di VPS; disk kecil. GitHub Actions membuat image saat ada tag `v*` dan mendorongnya ke `ghcr.io/growth-with-arta/arta-api`. Nama itu diisi di `ARTA_IMAGE`. Setelah push pertama, ubah visibilitas paket menjadi publik, atau jalankan `docker login ghcr.io` di VPS dengan token `read:packages`.

Cadangan tanpa registry: build di laptop, lalu `docker save` dan `docker load` di VPS.

## Compose (`/opt/arta/compose.yml`)

```yaml
name: arta

x-arta: &arta
  image: ${ARTA_IMAGE:?set di .env}:${ARTA_VERSION:?set di .env}
  env_file: [.env]
  restart: unless-stopped
  security_opt: ["no-new-privileges:true"]
  logging:
    driver: json-file
    options: {max-size: "10m", max-file: "3"}

services:
  arta-migrate:
    <<: *arta
    restart: "no"
    entrypoint: ["/usr/local/bin/arta-migrate"]
    command: ["up"]
    networks: [sela-db]

  arta-api:
    <<: *arta
    depends_on:
      arta-migrate: {condition: service_completed_successfully}
    mem_limit: 256m
    networks: [sela-db, proxy]
    healthcheck:
      test: ["CMD", "/usr/local/bin/arta-healthcheck"]
      interval: 15s
      timeout: 5s
      retries: 5

networks:
  sela-db: {external: true}
  proxy: {external: true, name: sela-vps_default}
```

> **Nama service harus `arta-api`, jangan `api`.** Stack `sela-vps` sudah punya service `api` di jaringan yang sama dan Caddy meneruskan ke `api:8080`. Dua container bernama `api` membuat sebagian trafiknya nyasar ke ARTA.

## Variabel lingkungan (`/opt/arta/.env`, `chmod 600`)

```env
ARTA_IMAGE=ghcr.io/growth-with-arta/arta-api
ARTA_VERSION=v0.1.0
APP_ENV=production
APP_PORT=8080
APP_BASE_URL=https://arta.191.222.34.92.sslip.io
WEB_BASE_URL=https://NAMA-PROYEK.pages.dev
WEB_ORIGINS=https://NAMA-PROYEK.pages.dev
TRUSTED_PROXIES=GANTI-SUBNET-CADDY
ADMIN_EMAIL=GANTI
REGISTRATION_EMAILS_PER_DAY=30
DATABASE_URL=postgres://arta_app:GANTI@sela-postgres:5432/arta?sslmode=disable
DATABASE_MAX_OPEN_CONNS=5
GOMEMLIMIT=200MiB
JWT_ACCESS_SECRET=GANTI-32-KARAKTER-ACAK
JWT_ACCESS_TTL=15m
JWT_REFRESH_TTL=720h
SMTP_HOST=smtp-relay.brevo.com
SMTP_PORT=587
SMTP_USERNAME=GANTI
SMTP_PASSWORD=GANTI
SMTP_FROM=ARTA <GANTI>
AI_BASE_URL=https://openrouter.ai/api/v1
AI_API_KEY=GANTI
AI_MODEL=deepseek/deepseek-v4.1-flash-1017
AI_PROVIDER_ORDER=cohere/fp8,cloudflare,inference-net/fp8
AI_MAX_PRICE_PROMPT=0.30
AI_MAX_PRICE_COMPLETION=1.20
EMBEDDING_MODEL=baai/bge-m3
EMBEDDING_DIMENSIONS=1024
RERANK_ENABLED=false
AI_USER_DAILY_MESSAGES=30
AI_GLOBAL_MONTHLY_BUDGET_USD=5
```

`TRUSTED_PROXIES` adalah subnet jaringan yang dipakai bersama Caddy. Tanpa nilai yang benar, semua pengguna tampak berasal dari satu alamat dan berbagi satu batas percobaan. Cari dengan:

```bash
docker network inspect sela-vps_default -f '{{range .IPAM.Config}}{{.Subnet}}{{end}}'
```

API menolak menyala di produksi bila variabel akun, email, atau proxy masih kosong.

`WEB_BASE_URL` dipakai untuk tautan di email. `ADMIN_EMAIL` hanya ada di file ini; jangan pernah ditulis di repo.

## Reverse proxy

Tambahkan blok ke Caddyfile **yang sedang dipakai** di VPS. File di server berisi blok milik stack lain yang tidak ada di repo mana pun, jadi **jangan menimpanya dengan salinan dari repo**.

```bash
cd /opt/sela-server/deploy/vps
cp Caddyfile "Caddyfile.bak-arta-$(date -u +%Y%m%d%H%M%S)"
cat >> Caddyfile <<'EOF'

arta.191.222.34.92.sslip.io {
	@compress not path /api/v1/conversations/*/messages
	encode @compress zstd gzip
	reverse_proxy arta-api:8080
	header {
		Strict-Transport-Security "max-age=31536000; includeSubDomains"
		X-Content-Type-Options "nosniff"
		Referrer-Policy "no-referrer"
		-Server
	}
}
EOF
docker cp Caddyfile sela-vps-caddy-1:/tmp/Caddyfile.new
docker exec sela-vps-caddy-1 caddy validate --config /tmp/Caddyfile.new --adapter caddyfile
docker exec sela-vps-caddy-1 caddy reload --config /tmp/Caddyfile.new --adapter caddyfile
```

Kalau `validate` gagal, pulihkan dari cadangan dan jangan reload. CORS ditangani API, bukan Caddy. `/docs` disajikan oleh binary Go (file ditanam), karena Caddy bersama tidak punya mount untuk file ARTA.

## Jalankan dan periksa

```bash
cd /opt/arta
docker compose pull
docker compose up -d
docker compose ps
curl -fsS https://arta.191.222.34.92.sslip.io/health/ready
```

Periksa juga bahwa layanan lain di VPS masih menjawab.

**Rollback:** set `ARTA_VERSION` ke versi sebelumnya, lalu `docker compose up -d`. Migrasi expand-contract membuat versi lama tetap jalan.

## Akun admin

Tautan verifikasi membuka aplikasi web, jadi akun admin baru bisa dibuat setelah API **dan** web sama-sama hidup, serta `WEB_BASE_URL` sudah diisi. Lakukan segera, sebelum alamat aplikasi dibagikan: daftar dengan alamat `ADMIN_EMAIL`, buka email verifikasi, isi password, lalu masuk. Menu **Persetujuan pendaftaran** muncul di Pengaturan.

## Backup

```bash
#!/usr/bin/env bash
# /opt/arta/backup-daily.sh
set -euo pipefail
umask 077
dir=/opt/arta/backups
mkdir -p "$dir"
out=$dir/daily-$(date -u +%Y%m%dT%H%M%SZ).dump
trap 'rm -f "$out.part"' EXIT
docker exec sela-db-postgres-1 pg_dump -U postgres -d arta -Fc >"$out.part"
docker exec -i sela-db-postgres-1 pg_restore -l <"$out.part" >/dev/null
mv "$out.part" "$out"
find "$dir" -name 'daily-*.dump' -mtime +14 -delete
```

Jadwalkan dengan systemd timer harian, dan salin hasilnya ke luar VPS (laptop atau object storage). Backup stack lain tidak mencakup database `arta`.

## Email

Pengirim memakai nama ARTA dan **alamat khusus ARTA**, bukan email atau domain pribadi, karena penerima bisa melihatnya. Kotak surat dan akun Brevo khusus ARTA sudah dibuat; alamatnya diisi di `SMTP_FROM`, kunci SMTP hanya di `.env`. Tanpa domain, Brevo mengganti pengirim Gmail dengan alamat milik Brevo, sehingga email bisa terlihat asing atau masuk spam. IP VPS juga perlu diizinkan di Brevo.

Paket gratis Brevo: [300 email per hari](https://www.brevo.com/features/email-api/), dan [logo Brevo ditempel di footer](https://help.brevo.com/hc/en-us/articles/209429285-Will-my-contacts-know-that-I-m-using-Brevo) (artikelnya membahas kampanye). Sebelum membagikan aplikasi, kirim email uji dan periksa pengirim serta footer: tidak boleh ada alamat rumah, nomor telepon, atau nama pribadi.

## Catatan stack bersama

- `docker compose down` pada stack `sela-vps` akan memperingatkan jaringan masih dipakai ARTA. Itu wajar.
- Memulai ulang `sela-db` memutus ARTA sebentar; API harus mencoba sambung ulang.
- Jangan menjalankan model AI apa pun di VPS.
