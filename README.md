# ARTA API

Backend ARTA, aplikasi keuangan pribadi: catat uang secara manual, lihat ke mana perginya, rencanakan dengan 50/30/20 adaptif, 7 Tangga, dan compounding, lalu tanya AI yang menjawab dari data Anda sendiri.

**Status (2026-12-23):** dokumentasi selesai, belum ada kode. Mulai dari [HANDOFF.md](HANDOFF.md).

Aplikasi (Flutter Android dan web): [arta-app](https://github.com/Growth-with-ARTA/arta-app)

## Stack

| Bagian | Pilihan |
|---|---|
| API | Go 1.27, Gin |
| Database | PostgreSQL 17 + pgvector, di VPS sendiri |
| AI | OpenRouter: DeepSeek V4.1 Flash, embedding `baai/bge-m3` |
| Email | Brevo (SMTP) |
| Deploy | Docker Compose di VPS, HTTPS lewat Caddy dan `sslip.io` |

## Dokumen

Daftar lengkap dan urutan baca: [docs/README.md](docs/README.md).

Repo ini publik. Jangan commit rahasia, file `.env`, dump database, atau data keuangan nyata.
