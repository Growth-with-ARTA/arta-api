# Panduan untuk agen AI (arta-api)

Baca [HANDOFF.md](HANDOFF.md), lalu [docs/README.md](docs/README.md). Untuk melanjutkan pekerjaan, ikuti [cara melanjutkan](HANDOFF.md#cara-melanjutkan).

## Aturan yang tidak boleh dilanggar

- Identitas publik adalah **ARTA**. Jangan menulis nama pribadi, username, atau email pribadi di kode, dokumen, teks aplikasi, email, atau pesan commit. Email admin hanya ada di `.env` server.
- Jangan mengedit file atau menggabungkan PR lewat situs GitHub: commit-nya tercatat atas nama akun pribadi. Gabungkan di lokal, lalu push.
- Author dan committer git adalah `ARTA <noreply@arta.invalid>`. Setel di setiap clone sebelum commit pertama: `git config user.name ARTA` dan `git config user.email noreply@arta.invalid`.
- Repo ini **publik**. Tidak ada rahasia, `.env`, dump database, atau data keuangan nyata. Contoh memakai data fiktif.
- Nilai uang adalah integer rupiah (`int64` / `BIGINT`). Tidak ada float untuk uang.
- Setiap query data pengguna difilter `user_id` dari token. Jangan pernah menerima `user_id` dari input klien atau dari model AI.
- Angka dihitung backend. AI hanya menjelaskan.
- **Swagger wajib.** Setiap endpoint ada di `internal/apidocs/openapi.yaml`, diubah di commit yang sama, dan bisa dicoba di `/docs` ([aturan](docs/05-api.md#swagger-wajib)).
- Aplikasi offline-first: data yang disinkronkan mengikuti [ADR 0009](docs/adr/0009-offline-first-sinkronisasi.md).
- Nama service Docker adalah `arta-api`, bukan `api` (lihat [docs/08-deployment.md](docs/08-deployment.md)).
- Jangan menjalankan model AI di VPS. Penyedia VPS melarangnya.
- Aturan hitung ada di [docs/02-domain-rules.md](docs/02-domain-rules.md). Kalau kode dan dokumen berbeda, ubah salah satunya secara sadar, jangan dibiarkan.
- Keputusan arsitektur ada di [docs/adr/](docs/adr/). Mengubahnya berarti menulis ADR baru.
- Sebelum menyatakan selesai: `gofmt`, `go vet ./...`, `go test ./...`.
