# Handoff ARTA API

Terakhir diperbarui: 2026-12-24. Perbarui file ini setiap kali sebuah fase selesai atau keadaan produksi berubah.

## Posisi sekarang

- Dokumen produk dan teknis ada di `docs/`.
- F1.0: repo publik [arta-api](https://github.com/Growth-with-ARTA/arta-api) dan [arta-app](https://github.com/Growth-with-ARTA/arta-app) sudah dibuat dan berisi dokumen. Sisa dari pengelola: angka `available` dari preflight VPS.
- F1.1 **selesai**: kerangka API (config, router, health, `/docs`, migrasi ekstensi, Dockerfile, CI) dan kerangka aplikasi (tema gelap kaca, Figtree, MVVM, router, tata letak adaptif, klien API, ikon) sudah diuji lokal (API, web, build APK; belum di HP sungguhan). Di-push ke `main` dan CI hijau di kedua repo pada 2026-12-24.
- F1.2 **selesai**: `/auth/*` di API dan layar masuk, daftar, verifikasi, menunggu persetujuan, lupa password, dan atur ulang password di aplikasi. Diuji 2026-12-24 dengan tes otomatis dan di browser bersama Mailpit: daftar, verifikasi, "menunggu persetujuan", akun admin langsung masuk, atur ulang password, muat ulang halaman, dan dua tab sekaligus. APK rilis berhasil dibangun, belum dijalankan di HP. CI hijau.
- F1.3 **selesai**: `GET /me`, `/admin/registrations`, email antrean dan persetujuan, serta Beranda, Akun, dan Setujui pengguna baru di aplikasi. Diuji 2026-12-24 dengan tes otomatis dan di browser: akun disetujui dari aplikasi lalu bisa masuk, dan akun yang dicabut ditolak pada permintaan berikutnya; aplikasi kembali ke layar masuk saat dibuka lagi atau saat memanggil API.
- F1.4 **disiapkan, menunggu pengelola**: workflow rilis kedua repo, berkas [`deploy/`](deploy/), dan header web. Diuji lokal: image berjalan dalam mode produksi dengan batas 256 MB, blok Caddy valid, backup dan pemulihan berhasil, APK bertanda tangan dengan kunci percobaan, web produksi jalan dengan CSP. Belum ada tag, rilis, atau perubahan di VPS.
- Tampilan aplikasi: hitam netral dengan panel kaca, disetujui pengelola 2026-12-24. Logo gunungan dan pembukaan beranimasi menyusul di hari yang sama dan menunggu penilaiannya.
- 2026-12-24: disepakati Swagger wajib di `/docs`, offline-first dengan SQLite ([ADR 0009](docs/adr/0009-offline-first-sinkronisasi.md), belum dibangun), tema gelap kaca dengan Figtree, MVVM, dan pengembangan hanya lewat dev server web.
- Belum ada deployment.
- Tempat produksi yang direncanakan: VPS 2 vCPU / 4 GB / 20 GB yang juga menjalankan layanan lain.
- Panel VPS pada 2026-12-23: CPU 19%, RAM 86%, uptime 15 hari.
- Preflight 2026-12-23: ruang disk kosong 7,2 GB (lolos, minimal 3 GB). Kolom `available` dari `free -h` belum tercatat.

## Langkah berikutnya

Fase dan tugas lengkap: [docs/10-roadmap.md](docs/10-roadmap.md). Di tiap fase, API dikerjakan lebih dulu.

1. F1.4 menunggu pengelola, urutannya di bawah.
2. F2.0 (dompet, utang, kategori, SQLite) tidak bergantung pada rilis dan bisa dikerjakan lebih dulu bila pengelola memintanya.
3. Penilaian pengelola atas logo gunungan dan pembukaannya ([panduan desain](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/03-design-guidelines.md)).

### Rilis pertama

Urut, karena tiap langkah memakai hasil langkah sebelumnya. **[P]** hanya bisa dilakukan pengelola; sisanya bisa dikerjakan agen setelah diizinkan.

1. ~~Angka `free -h` VPS~~ sudah (2026-12-24): `available` 2,0 GB, disk kosong 7,3 GB. VPS meminta restart dan punya 35 pembaruan; pengelola yang menentukan waktunya karena stack lain ikut mati sebentar.
2. **[P]** Keystore, cadangannya, dan tiga secret di repo `arta-app` ([rilis](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/05-release.md)).
3. **[P]** `wrangler login`, lalu proyek Pages dibuat supaya alamat webnya diketahui.
4. Tag `v0.1.0` di `arta-api`; **[P]** ubah paket GHCR menjadi publik.
5. **[P]** Akses SSH, atau jalankan sendiri: database, `/opt/arta`, `.env`, blok Caddy ([deployment](docs/08-deployment.md)). Rahasia Brevo dan `ADMIN_EMAIL` diisi pengelola langsung di `.env`, dan IP VPS diizinkan di Brevo.
6. Deploy web, lalu tag `v0.1.0` di `arta-app` untuk APK.
7. **[P]** Daftar dengan `ADMIN_EMAIL`, periksa pengirim dan footer email, lalu coba di HP.
8. Aktifkan backup dan uji pemulihannya di VPS.

## Cara melanjutkan

Dipakai bila diminta "kerjakan fase berikutnya".

1. **Fase berikutnya** adalah fase pertama di [roadmap](docs/10-roadmap.md) yang masih punya tugas `arta-api` atau `arta-app` belum tercentang. Butir "Dari pengelola" yang belum beres dilaporkan, tetapi tidak membuat fase itu diulang. Kalau butir itu menahan pekerjaan, berhenti dan jelaskan.
2. Kerjakan **satu fase**, lalu berhenti dan laporkan: apa yang sudah jalan, cara mengujinya, yang harus dilakukan pengelola, dan fase berikutnya.
3. Centang tugas hanya setelah diuji, dalam commit yang sama dengan pekerjaannya. Kalau fase berhenti di tengah, catat posisinya di file ini.
4. Sebelum commit, cek `git remote -v` dan author (`ARTA <noreply@arta.invalid>`). Commit dan push hanya bila diminta.
5. Tanyakan dulu sebelum menyentuh VPS, membuat tag atau rilis, memakai rahasia, atau menghapus apa pun.

## Isian yang dibutuhkan dari pengelola

Diisi langsung di `.env`, tidak lewat chat. Di lokal hanya `ADMIN_EMAIL` yang perlu diisi, supaya ada akun yang bisa masuk; sisanya punya nilai bawaan.

| Fase | Dari pengelola | Bisa dibuat agen |
|---|---|---|
| F1.2 (lokal) | `ADMIN_EMAIL` | |
| F1.4 (VPS) | `ADMIN_EMAIL`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM`, angka `free -h` | password di `DATABASE_URL`, `JWT_ACCESS_SECRET`, `TRUSTED_PROXIES`; `WEB_BASE_URL` dan `WEB_ORIGINS` setelah alamat Pages ada |
| F5.0 (AI) | `AI_API_KEY` | |

## Belum diverifikasi

- Tema baru di HP sungguhan.
- `drift` di web: penyimpanan dan header yang dibutuhkan (diuji di F2.0).

- Memori VPS yang benar-benar tersisa (`free -h`, kolom `available`).
- Isi footer email transaksional Brevo di paket gratis, dan apakah pelacakan klik mengubah tautan verifikasi (cek dengan email uji).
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
- Tampilan gelap penuh, glassmorphism elegan, animasi "juicy". Kemudian pada hari yang sama: harus lebih premium dan selaras dengan video acuan, memakai Laws of UX.
- Riverpod, MVVM, SQLite untuk offline-first, web responsif.
- Pengembangan lewat dev server web; tidak ada virtual device yang berjalan.

## Sudah disiapkan

- Organisasi GitHub: `Growth-with-ARTA`, dengan repo publik `arta-api` dan `arta-app`. Image baru ada setelah tag pertama.
- Kotak surat dan akun Brevo khusus ARTA. Paket gratis: 300 email per hari.

## Masih terbuka

Usulan agen yang sudah ditulis di dokumen tetapi **belum dikonfirmasi** pengelola:

- Saat offline, saldo menampilkan angka server terakhir; transaksi tertunda tidak mengubahnya ([ADR 0005 aplikasi](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/adr/0005-offline-first-sqlite.md)).
- Konflik data ditanyakan ke pengguna, bukan "tulisan terakhir menang" ([ADR 0009](docs/adr/0009-offline-first-sinkronisasi.md)).
- Logo gunungan dan pembukaannya.

Lainnya:

- Rerank dimatikan sampai evaluasi menunjukkan manfaat.
- Bila jawaban `/auth/refresh` hilang di jalan, mencoba lagi setelah 10 detik dianggap pemakaian ulang dan pengguna harus masuk lagi. Tinjau di F2.0 (offline-first).
- Auth memakai SQL langsung lewat `database/sql`, karena hampir semua query-nya butuh penguncian. GORM ([ADR 0003](docs/adr/0003-stack-backend.md)) baru masuk bila ada CRUD sederhana yang terbantu, paling cepat F2.0.

## Rahasia (tidak pernah ada di repo)

| Apa | Disimpan di |
|---|---|
| Variabel lingkungan produksi, termasuk `ADMIN_EMAIL` | `/opt/arta/.env` di VPS, `chmod 600` |
| API key OpenRouter khusus ARTA, dengan batas kredit | `.env` VPS |
| Kredensial SMTP Brevo | `.env` VPS |
| Kredensial push image | GitHub Actions (`GITHUB_TOKEN`) |
| API key OpenRouter untuk `rag-eval` (F5.2), batas kecil | Secret GitHub Actions |
