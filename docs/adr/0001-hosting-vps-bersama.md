# ADR 0001: VPS bersama, sslip.io, dan Postgres bersama

Status: diterima, 2026-12-23

## Konteks

VPS 2 vCPU / 4 GB / 20 GB sudah menjalankan stack lain yang punya Caddy dan Postgres + pgvector. API tidak memakai domain.

## Keputusan

- API di `arta.<IP-VPS>.sslip.io`, memakai Caddy yang sudah ada lewat jaringan `sela-vps_default`.
- Database `arta` dan peran `arta_app` di instance Postgres `sela-db`.
- Service Docker bernama `arta-api`.
- Tanpa Redis, tanpa model lokal. Image dibuat di luar VPS.

## Konsekuensi

- Hemat RAM dan disk, pola operasi sudah dikenal.
- ARTA bergantung pada stack itu: Caddy atau Postgres mati berarti ARTA mati.
- Caddyfile produksi diedit manual dan tidak boleh ditimpa salinan repo.
- Pindah nanti: `pg_dump` database `arta`, ubah `DATABASE_URL` dan blok proxy.
- `sslip.io` dipakai banyak orang; penerbitan sertifikat bisa kena batas laju.

## Alternatif

Instance Postgres sendiri (isolasi lebih baik, RAM lebih boros); Neon dan Cloud Run (kuota gratis pernah habis di proyek sebelumnya); Caddy sendiri (port 80 dan 443 sudah terpakai).
