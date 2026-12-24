# ARTA API

Backend ARTA, aplikasi keuangan pribadi: catat uang secara manual, lihat ke mana perginya, rencanakan dengan 50/30/20 adaptif, 7 Tangga, dan compounding, lalu tanya AI yang menjawab dari data Anda sendiri.

**Status (2026-12-24):** `v0.4.0` terpasang di produksi, dengan daftar, masuk, persetujuan pendaftaran, dompet, utang, kategori, sinkronisasi, transaksi, cocokkan saldo, ringkasan periode, ekspor dan hapus akun, transaksi berulang, anggaran, tujuan, dan indikator kesehatan (F1.0 sampai F4.0). Di `main`, belum dirilis: 50/30/20, 7 Tangga, rencana alokasi, compounding, dan Tanya ARTA (F4.1 sampai F5.1). Berkas deploy ada di [deploy/](deploy/). Mulai dari [HANDOFF.md](HANDOFF.md).

Aplikasi (Flutter Android dan web): [arta-app](https://github.com/Growth-with-ARTA/arta-app)

## Stack

| Bagian | Pilihan |
|---|---|
| API | Go 1.27, Gin |
| Database | PostgreSQL 17 + pgvector, di VPS sendiri |
| AI | OpenRouter: DeepSeek V4.1 Flash, embedding `baai/bge-m3` |
| Email | Brevo (SMTP) |
| Deploy | Docker Compose di VPS, HTTPS lewat Caddy dan `sslip.io` |

## Menjalankan lokal

Butuh Go (toolchain di `go.mod` diunduh otomatis) dan Docker.

```powershell
docker compose up -d --wait
```

```powershell
Copy-Item .env.example .env
```

```powershell
go run ./cmd/migrate up
```

```powershell
go run ./cmd/api
```

API di `http://127.0.0.1:8080`, Swagger UI di `http://127.0.0.1:8080/docs`. Email lokal tertangkap di `http://127.0.0.1:8025`.

## Dokumen

Daftar lengkap dan urutan baca: [docs/README.md](docs/README.md).

Repo ini publik. Jangan commit rahasia, file `.env`, dump database, atau data keuangan nyata.
