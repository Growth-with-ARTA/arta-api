# Handoff ARTA API

Terakhir diperbarui: 2026-12-24. Perbarui file ini setiap kali sebuah fase selesai atau keadaan produksi berubah.

## Posisi sekarang

- Dokumen produk dan teknis ada di `docs/`.
- F1.0: repo publik [arta-api](https://github.com/Growth-with-ARTA/arta-api) dan [arta-app](https://github.com/Growth-with-ARTA/arta-app) sudah dibuat dan berisi dokumen. Sisa dari pengelola: angka `available` dari preflight VPS.
- F1.1: kerangka API (config, router, health, `/docs`, migrasi ekstensi, Dockerfile, CI) dan kerangka aplikasi (tema gelap kaca, Figtree, MVVM, router, tata letak adaptif, klien API, ikon) sudah diuji lokal (API, web, build APK; belum di HP sungguhan). **CI belum pernah berjalan**, jadi tugas CI di roadmap belum dicentang.
- 2026-12-24: disepakati Swagger wajib di `/docs`, offline-first dengan SQLite ([ADR 0009](docs/adr/0009-offline-first-sinkronisasi.md), belum dibangun), tema gelap kaca dengan Figtree, MVVM, dan pengembangan hanya lewat dev server web.
- Belum ada deployment.
- Tempat produksi yang direncanakan: VPS 2 vCPU / 4 GB / 20 GB yang juga menjalankan layanan lain.
- Panel VPS pada 2026-12-23: CPU 19%, RAM 86%, uptime 15 hari.
- Preflight 2026-12-23: ruang disk kosong 7,2 GB (lolos, minimal 3 GB). Kolom `available` dari `free -h` belum tercatat.

## Langkah berikutnya

Fase dan tugas lengkap: [docs/10-roadmap.md](docs/10-roadmap.md). Di tiap fase, API dikerjakan lebih dulu.

1. Sisa F1.1: commit bila belum (cek `git status`) dan push, keduanya hanya bila pengelola meminta; pastikan CI hijau di kedua repo, lalu centang dua tugas CI. Jangan mulai F1.2 sebelum pengelola memintanya. Warna dan ikon menunggu persetujuan ([panduan desain](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/03-design-guidelines.md)).
2. F1.2 dan F1.3: auth, persetujuan pendaftaran, dan email ([ADR 0004](docs/adr/0004-auth-dan-email.md)).
3. F1.4: [preflight VPS](docs/08-deployment.md#preflight) diulang, deploy ke `https://arta.191.222.34.92.sslip.io` dan backup. Setelah web (repo `arta-app`) juga hidup, daftarkan akun admin.

## Cara melanjutkan

Dipakai bila diminta "kerjakan fase berikutnya".

1. **Fase berikutnya** adalah fase pertama di [roadmap](docs/10-roadmap.md) yang masih punya tugas `arta-api` atau `arta-app` belum tercentang. Butir "Dari pengelola" yang belum beres dilaporkan, tetapi tidak membuat fase itu diulang. Kalau butir itu menahan pekerjaan, berhenti dan jelaskan.
2. Kerjakan **satu fase**, lalu berhenti dan laporkan: apa yang sudah jalan, cara mengujinya, yang harus dilakukan pengelola, dan fase berikutnya.
3. Centang tugas hanya setelah diuji, dalam commit yang sama dengan pekerjaannya. Kalau fase berhenti di tengah, catat posisinya di file ini.
4. Sebelum commit, cek `git remote -v` dan author (`ARTA <noreply@arta.invalid>`). Commit dan push hanya bila diminta.
5. Tanyakan dulu sebelum menyentuh VPS, membuat tag atau rilis, memakai rahasia, atau menghapus apa pun.

## Isian yang dibutuhkan dari pengelola

Diisi langsung di `.env`, tidak lewat chat. Sampai F1.1 **tidak ada** yang perlu diisi; nilai di `.env.example` sudah cukup.

| Fase | Dari pengelola | Bisa dibuat agen |
|---|---|---|
| F1.2 (lokal) | `ADMIN_EMAIL` | `JWT_ACCESS_SECRET`; SMTP diarahkan ke Mailpit |
| F1.4 (VPS) | `ADMIN_EMAIL`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`, angka `free -h` | password di `DATABASE_URL`, `JWT_ACCESS_SECRET`; `WEB_BASE_URL` dan `WEB_ORIGINS` setelah alamat Pages ada |
| F5.0 (AI) | `AI_API_KEY` | |

## Belum diverifikasi

- CI di kedua repo (belum pernah berjalan).
- Tema baru di HP sungguhan.
- `drift` di web: penyimpanan dan header yang dibutuhkan (diuji di F2.0).

- Memori VPS yang benar-benar tersisa (`free -h`, kolom `available`).
- Isi footer email transaksional Brevo di paket gratis (cek dengan email uji).
- Tool calling pada tiap penyedia di `AI_PROVIDER_ORDER` (diuji di F5.0).
- Kualitas pencarian `bge-m3` untuk catatan transaksi bahasa Indonesia (diuji dengan set evaluasi di F5.2).
- Nama proyek Cloudflare Pages yang masih tersedia.

## Sudah disepakati (2026-12-23)

- Pendaftaran terbuka; akun baru aktif setelah disetujui admin ([ADR 0004](docs/adr/0004-auth-dan-email.md)).
- Identitas publik adalah ARTA; tidak ada nama atau email pribadi di repo, aplikasi, atau email.
- `applicationId` Android: `app.arta.finance` (belum ada listing dengan ID itu di Play Store saat dicek).
- Basis dana darurat 7 Tangga: default pengeluaran, bisa diganti pendapatan ([ADR 0008](docs/adr/0008-tujuh-tangga.md)).
- Dana darurat dihitung setelah Rp10 juta pertama, yang dipakai tangga 1.
- Kriteria lulus tiap tangga adalah interpretasi ARTA.
- Tiga tingkat prioritas tujuan: Keamanan, Penting, Keinginan.
- Batas AI: 30 pesan per pengguna per hari, USD 5 per bulan.

## Diminta pengelola (2026-12-24)

- Swagger di backend; setiap endpoint ada di `/docs`.
- Font Figtree dari GitHub dengan kredit.
- Tampilan gelap penuh, glassmorphism elegan, warna lain boleh muncul, animasi "juicy".
- Riverpod, MVVM, SQLite untuk offline-first, web responsif.
- Pengembangan lewat dev server web; tidak ada virtual device yang berjalan.

## Sudah disiapkan

- Organisasi GitHub: `Growth-with-ARTA`, dengan repo publik `arta-api` dan `arta-app`. Image baru ada setelah tag pertama.
- Kotak surat dan akun Brevo khusus ARTA. Paket gratis: 300 email per hari.

## Masih terbuka

Usulan agen yang sudah ditulis di dokumen tetapi **belum dikonfirmasi** pengelola:

- Saat offline, saldo menampilkan angka server terakhir; transaksi tertunda tidak mengubahnya ([ADR 0005 aplikasi](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/adr/0005-offline-first-sqlite.md)).
- Konflik data ditanyakan ke pengguna, bukan "tulisan terakhir menang" ([ADR 0009](docs/adr/0009-offline-first-sinkronisasi.md)).
- Warna persisnya, tombol utama putih, dan ikon.

Lainnya:

- Rerank dimatikan sampai evaluasi menunjukkan manfaat.

## Rahasia (tidak pernah ada di repo)

| Apa | Disimpan di |
|---|---|
| Variabel lingkungan produksi, termasuk `ADMIN_EMAIL` | `/opt/arta/.env` di VPS, `chmod 600` |
| API key OpenRouter khusus ARTA, dengan batas kredit | `.env` VPS |
| Kredensial SMTP Brevo | `.env` VPS |
| Kredensial push image | GitHub Actions (`GITHUB_TOKEN`) |
| API key OpenRouter untuk `rag-eval` (F5.2), batas kecil | Secret GitHub Actions |
