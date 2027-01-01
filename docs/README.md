# Dokumentasi ARTA

Repo ini adalah **sumber utama** untuk produk, aturan bisnis, data, API, AI, dan operasional. Hal yang hanya menyangkut aplikasi (layar, alur, tampilan, rilis) ada di [arta-app/docs](https://github.com/Growth-with-ARTA/arta-app/tree/main/docs).

## Urutan baca

| # | Dokumen | Isi |
|---|---|---|
| 1 | [01-prd.md](01-prd.md) | Masalah, pengguna, ruang lingkup MVP |
| 2 | [02-domain-rules.md](02-domain-rules.md) | Model uang dan semua rumus |
| 3 | [03-architecture.md](03-architecture.md) | Komponen dan alur |
| 4 | [04-data-model.md](04-data-model.md) | Tabel dan relasi |
| 5 | [05-api.md](05-api.md) | Kontrak API |
| 6 | [06-ai-rag.md](06-ai-rag.md) | Chat, tool, RAG, model, biaya |
| 7 | [07-security-privacy.md](07-security-privacy.md) | Keamanan dan privasi |
| 8 | [08-deployment.md](08-deployment.md) | VPS, Docker, backup |
| 9 | [09-testing.md](09-testing.md) | Strategi uji dan CI |
| 10 | [10-roadmap.md](10-roadmap.md) | Milestone, fase, status, dan tugas per repo |
| 11 | [11-kebiasaan.md](11-kebiasaan.md) | Rancangan M9: latar belakang, prinsip, dan fiturnya |

## Keputusan arsitektur (ADR)

| ADR | Keputusan |
|---|---|
| [0001](adr/0001-hosting-vps-bersama.md) | VPS bersama, `sslip.io`, Postgres bersama dengan database terpisah |
| [0002](adr/0002-model-uang.md) | Dompet, transfer berbiaya, penyesuaian saldo, utang |
| [0003](adr/0003-stack-backend.md) | Go 1.27, Gin, satu proses |
| [0004](adr/0004-auth-dan-email.md) | Bearer token, pendaftaran dengan persetujuan admin, Brevo |
| [0005](adr/0005-angka-lewat-tool-rag-untuk-teks.md) | Angka lewat tool calling, RAG hanya untuk teks |
| [0006](adr/0006-llm-openrouter.md) | DeepSeek V4.1 Flash dengan beberapa penyedia |
| [0007](adr/0007-embedding-dan-retrieval.md) | Hybrid search tanpa indeks HNSW dulu; modelnya digantikan 0011 |
| [0008](adr/0008-tujuh-tangga.md) | 7 Tangga Ternak Uang dan basis dana darurat |
| [0009](adr/0009-offline-first-sinkronisasi.md) | Sinkronisasi untuk aplikasi offline-first |
| [0010](adr/0010-hapus-lewat-patch.md) | Hapus dan kembalikan lewat `PATCH` |
| [0011](adr/0011-pencarian-menurut-makna.md) | Vektor dari makna catatan, saring tanggal di SQL, toleransi salah ketik |
| [0012](adr/0012-pencarian-internet.md) | Pencarian internet lewat permintaan terpisah, mati sampai diizinkan |
| [0013](adr/0013-gaji-kebutuhan-dan-batas-saran.md) | Gaji dihitung di periodenya, satu perkiraan kebutuhan, dan saran sebatas uang yang ada |
| [0014](adr/0014-alat-hitung-dan-ingatan.md) | Sisa uang dihitung server dari biaya yang disebut pengguna, dan ingatan yang disetujui pengguna |
| [0015](adr/0015-biaya-hidup-untuk-kebutuhan-harian.md) | Biaya hidup sebulan hanya dikurangi makan, transportasi, dan belanja harian |

## Aturan memperbarui dokumen

- Perubahan perilaku: ubah dokumennya di commit yang sama dengan kodenya.
- Perubahan keputusan arsitektur: tulis ADR baru, tandai yang lama "Digantikan oleh ...".
- Angka yang bisa basi (harga model, uptime penyedia) selalu diberi tanggal.
