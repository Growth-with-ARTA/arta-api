# Arsitektur

## Gambaran

```mermaid
flowchart LR
  subgraph Klien
    A["Flutter Android (APK)"]
    W["Flutter Web / PWA di Cloudflare Pages"]
  end
  subgraph VPS["VPS 2 vCPU, 4 GB, 20 GB (dipakai bersama)"]
    C["Caddy (sudah ada di VPS)"]
    API["arta-api: Go + Gin + worker"]
    DB[("PostgreSQL 17 + pgvector<br/>instance bersama, database arta")]
  end
  OR["OpenRouter: LLM, embedding, rerank"]
  BR["Brevo SMTP"]
  A -->|HTTPS, Bearer| C
  W -->|HTTPS, Bearer, CORS| C
  C --> API
  API --> DB
  API --> OR
  API --> BR
  API --> HP["Harga harian USD, emas, bitcoin"]
  API --> YF["Riwayat harga (grafik)"]
```

## Komponen

| Komponen | Tanggung jawab |
|---|---|
| Aplikasi Flutter | Input, tampilan, SQLite dan outbox untuk offline-first ([ADR 0009](adr/0009-offline-first-sinkronisasi.md)). Tidak menghitung aturan keuangan |
| Caddy | TLS dan reverse proxy. Sudah ada, dipakai bersama stack lain |
| arta-api | Auth, aturan domain, analisis, chat, RAG, pekerjaan latar |
| PostgreSQL | Sumber kebenaran, termasuk vektor |
| OpenRouter | Model bahasa, embedding, rerank |
| Brevo | Email verifikasi, reset password, dan persetujuan akun |
| [exchange-api](https://github.com/fawazahmed0/exchange-api) | Harga harian dolar, emas, dan bitcoin (CC0, tanpa kunci). Hanya server yang bertanya, tanpa data pengguna; disimpan di memori. Bila tidak menjawab, harga lama tetap dipakai |
| Data grafik Yahoo Finance | Riwayat harga untuk grafik (`GET /market/history`). Bukan API resmi dan bisa berhenti tanpa pemberitahuan; dipakai karena tidak ada sumber gratis lain yang punya data per jam sampai lima tahun untuk ketiganya. Hanya server yang bertanya, tanpa data pengguna; jawaban disimpan di memori, dan yang lama tetap dipakai bila gagal |

## Struktur kode

Yang sudah ada sampai F5.1: `cmd/`, `auth`, `ledger`, `analysis` (ringkasan periode, anggaran, tujuan, indikator, 50/30/20, tangga, alokasi, compounding), `ai`, `chat`, `market`, `period`, `apidocs`, `mail`, `config`, `httpx`, `db`, `testdb`. Sisanya rencana.

```text
cmd/
  api/            server HTTP + worker dalam satu proses
  migrate/        migrasi (dijalankan sebelum api)
  healthcheck/    dipakai Docker (image distroless tanpa shell)
  aicheck/        menguji tool calling pada tiap penyedia
  notify/         email ke admin saat service di VPS gagal (dijalankan systemd)
  loadtest/       uji beban di laptop, tidak ikut ke image
internal/
  auth/           akun, sesi, profil, persetujuan
  ledger/         dompet, kategori, transaksi, berulang, anggaran, tujuan, ringkasan, GET /sync, versi, dan konflik
  period/         fungsi periode
  market/         harga dolar, emas, dan bitcoin
  analysis/       indikator, 50/30/20, alokasi, tangga, compounding
  ai/             satu-satunya jalan ke model: klien OpenRouter, persetujuan, kuota, anggaran
  chat/           percakapan, putaran tool, SSE, ringkasan
  insight/        insight per minggu, periode, tahun, atau rentang pilihan: penulisan, pencocokan angka, usang
  leader/         memilih satu salinan API untuk pekerjaan latar
  rag/            (indeks, retrieval, evaluasi)
  apidocs/        openapi.yaml dan Swagger UI, ditanam ke binary
  mail/  config/  httpx/  db/
  testdb/         database sementara untuk tes integrasi
migrations/
knowledge/        materi RAG (ditambahkan di F5.2)
eval/             set evaluasi RAG
docs/
deploy/vps/
```

`analysis/` berisi fungsi murni (input data, output angka) supaya mudah diuji tanpa database.

## Alur mencatat transaksi

1. Klien membuat UUID transaksi, menyimpannya lokal, lalu `POST /api/v1/transactions`; tanpa koneksi, pengiriman menunggu di outbox.
2. API memvalidasi, memeriksa kepemilikan dompet dan kategori, lalu menyimpan dalam satu transaksi database. Kirim ulang dengan UUID yang sama mengembalikan data yang sama (idempoten).
3. Bila pengguna **sudah menyetujui AI** dan ada catatan atau nama merchant, API menambah pekerjaan embedding ke tabel antrean. Tanpa persetujuan, tidak ada yang diantrekan.
4. Worker memproses antrean secara terpisah, sehingga penyimpanan tidak menunggu OpenRouter.

## Alur chat

Lihat [06-ai-rag.md](06-ai-rag.md). Ringkasnya: cek persetujuan dan kuota, panggil model dengan daftar tool, jalankan tool di server dengan `user_id` dari sesi, kirim jawaban secara streaming, simpan jawaban dan jejak tool.

## Pekerjaan latar (di dalam proses API)

| Pekerjaan | Jadwal |
|---|---|
| Antrean embedding | tiap beberapa detik |
| Insight untuk minggu, periode, dan tahun yang baru berakhir, hanya untuk akun `active` yang menyetujui AI | tiap jam, dari hari pertama sampai ketujuh sesudah berakhir |
| Transaksi berubah: buat ulang ringkasan periodenya | lewat antrean embedding |
| Ambil harga pasar | saat mulai, lalu tiap jam |
| Bersihkan token kedaluwarsa dan akun yang belum terverifikasi lebih dari 7 hari | tiap jam |

Bila ada beberapa salinan API, hanya satu yang mengerjakan antrean, insight, pembersihan, dan pemeriksaan jatah AI: yang memegang satu kunci (advisory lock) Postgres lewat koneksi tersendiri (`internal/leader`). Bila proses itu mati, salinan lain mengambil alih paling lama sekitar 35 detik kemudian. Pemimpin baru menunggu 15 detik sebelum bekerja, supaya pemimpin lama yang hanya kehilangan koneksinya sempat berhenti. Harga pasar diambil tiap salinan untuk dirinya sendiri, karena gratis dan disimpan di memori. Koneksi kunci tidak dihitung dalam `DATABASE_MAX_OPEN_CONNS`.

Transaksi berulang dan tanda usang insight tidak butuh pekerjaan latar: keduanya dihitung saat dibaca.

## Batasan yang memengaruhi desain

- RAM dan disk kecil dan dipakai bersama: satu proses API, tanpa Redis, tanpa model lokal, log dirotasi.
- Penyedia VPS melarang inferensi lokal (pernah menghentikan instance karena Ollama).
- Web di `*.pages.dev` dan API di `*.sslip.io` berbeda situs. Cookie lintas situs diblokir Safari, jadi auth memakai header `Authorization` ([ADR 0004](adr/0004-auth-dan-email.md)).
