# Roadmap

MVP adalah M1 sampai M5. M6 sampai M9 adalah lanjutannya ([rancangan M9](11-kebiasaan.md)). Semuanya sudah dirilis. Milestone berikutnya belum disepakati. Setiap milestone dibagi menjadi fase bernomor `F<milestone>.<urutan>`. Satu fase adalah satu potongan yang jalan dari ujung ke ujung dan bisa dicoba. Tugas di sini mencakup repo `arta-api` dan `arta-app`.

## Urutan bangun

**API lebih dulu di dalam tiap fase, bukan seluruh backend dulu.**

- Aplikasi tidak menghitung apa pun; semua angka datang dari API. Layar tanpa API berarti dibuat di atas data palsu lalu dikerjakan ulang.
- Kalau seluruh backend diselesaikan dulu, aplikasi baru bisa dipakai jauh belakangan dan kekurangan kontrak API baru ketahuan di akhir.

Alur satu fase: kontrak di `openapi.yaml` → API dan tes → layar → coba di web lewat dev server. Tidak memakai emulator atau virtual device; HP sungguhan dipakai setelah ada rilis.

## Aturan setiap fase

- `openapi.yaml` diperbarui sebelum layarnya dibuat, dan endpoint bisa dibaca serta dicoba di Swagger `/docs`.
- Layar mengikuti [panduan desain](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/03-design-guidelines.md) dan [MVVM](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/adr/0006-mvvm-riverpod.md).
- Endpoint baru punya uji otorisasi: pengguna A tidak bisa menjangkau data pengguna B.
- Tabel data pengguna yang baru ikut masuk ke ekspor dan hapus akun. Keduanya dibuat di F2.4, sedangkan banyak tabel datang sesudahnya.
- `go test ./...`, `flutter analyze`, dan `flutter test` bersih.
- Sejak F1.4: dipasang di produksi, lalu dicoba di HP dan browser.
- `HANDOFF.md` diperbarui.

## Ringkasan

Per 2026-12-28. Selesai berarti sudah dirilis, terakhir di `v0.12.1` (API) dan `v0.12.0` (aplikasi).

| Status | Fase | Isi | Fitur [PRD](01-prd.md#6-fitur-mvp) |
|---|---|---|---|
| | **M1** | **Fondasi dan akun** | |
| 🟢 Selesai | F1.0 | Persiapan | |
| 🟢 Selesai | F1.1 | Kerangka kedua repo | |
| 🟢 Selesai | F1.2 | Daftar dan masuk | AKUN-1 |
| 🟢 Selesai | F1.3 | Persetujuan pendaftaran | AKUN-3 |
| 🟢 Selesai | F1.4 | Rilis pertama | |
| | **M2** | **Uang masuk dan keluar** | |
| 🟢 Selesai | F2.0 | Dompet, utang, kategori | DMP-1, DMP-3, TRX-2 |
| 🟢 Selesai | F2.1 | Transaksi | TRX-1, TRX-3, TRX-4 |
| 🟢 Selesai | F2.2 | Cocokkan saldo | DMP-2 |
| 🟢 Selesai | F2.3 | Beranda | |
| 🟢 Selesai | F2.4 | Siap dibagikan | AKUN-2 |
| | **M3** | **Rencana** | |
| 🟢 Selesai | F3.0 | Transaksi berulang | RUT-1 |
| 🟢 Selesai | F3.1 | Anggaran | ANG-1 |
| 🟢 Selesai | F3.2 | Tujuan dan dana darurat | TUJ-1 |
| | **M4** | **Wawasan** | |
| 🟢 Selesai | F4.0 | Indikator kesehatan | WAW-1 |
| 🟢 Selesai | F4.1 | 50/30/20 | WAW-2 |
| 🟢 Selesai | F4.2 | 7 Tangga | WAW-3 |
| 🟢 Selesai | F4.3 | Rencana alokasi | WAW-2 |
| 🟢 Selesai | F4.4 | Compounding | WAW-4 |
| | **M5** | **Tanya ARTA** | |
| 🟢 Selesai | F5.0 | Uji risiko dan pagar AI | AI-2 |
| 🟢 Selesai | F5.1 | Chat dengan data | AI-1 |
| 🟢 Selesai | F5.2 | RAG | AI-1 |
| 🟢 Selesai | F5.3 | Insight berkala | WAW-5 |
| 🟢 Selesai | F5.4 | Insight per rentang, kalender, dan layar lebar | WAW-5, RUT-1, AI-1 |
| | **M6** | **Jawaban yang bisa dipercaya** | |
| 🟢 Selesai | F6.0 | Uji jawaban | AI-1 |
| 🟢 Selesai | F6.1 | Perbaiki yang meleset | AI-1 |
| 🟢 Selesai | F6.2 | Persetujuan dan jatah | AI-2 |
| 🟢 Selesai | F6.3 | Catatan lama dan pengingat harian | TRX-1 |
| | **M7** | **Catat lewat chat** | |
| 🟢 Selesai | F7.0 | Satu transaksi | |
| 🟢 Selesai | F7.1 | Lebih cepat | |
| | **M8** | **Ketahanan** | |
| 🟢 Selesai | F8.0 | Pemberitahuan | |
| 🟢 Selesai | F8.1 | Uji beban | |
| 🟢 Selesai | F8.2 | Dua salinan API | |
| | **M9** | **[Kebiasaan](11-kebiasaan.md)** | |
| 🟢 Selesai | F9.0 | Ke mana uang saya | |
| 🟢 Selesai | F9.0a | Pengenalan dan ARTA Maxxing | |
| 🟢 Selesai | F9.1 | Jeda beli | |
| 🟢 Selesai | F9.2 | Hari gajian | |
| 🟢 Selesai | F9.3 | Tombol mata | |

Fase hijau yang masih perlu dicek di keadaan sungguhan:

- F6.3: pengingat pukul 20.15 setelah HP dinyalakan ulang. Pengingatnya sendiri sudah muncul (dikonfirmasi pengelola 2026-12-28).
- F7.0 dan F7.1: menyimpan draf dari Tanya ARTA di HP. Sampai lembar Catat sudah dicoba.
- F9.0a: pengenalan sebelum masuk di HP.
- F9.1: keinginan di Jeda beli yang sampai diputuskan, beserta pengingatnya.
- F9.2: lembar "Sisihkan dulu?" setelah gaji sungguhan dicatat di HP.
- TalkBack yang benar-benar didengarkan di HP. Kartu kosong di Rencana yang terbaca menyambung sudah dipisah dan diuji otomatis, belum didengarkan.

## M1: Fondasi dan akun

### F1.0 Persiapan

**arta-api dan arta-app**

- [x] Repo publik di organisasi `Growth-with-ARTA`, remote diarahkan ke sana.
- [x] Commit pertama (dokumen) dengan author `ARTA`.

**Dari pengelola**

- [x] [Preflight VPS](08-deployment.md#preflight): `free -h; df -h /; docker stats --no-stream`. Kalau `available` di bawah 500 MB, kosongkan memori dulu. Ini tidak menahan F1.1 sampai F1.3. Hasil 2026-12-24: `available` 2,0 GB, disk kosong 7,3 GB.

**Selesai bila:** dokumen tampil di organisasi atas nama ARTA, dan angka preflight tercatat di `HANDOFF.md`.

### F1.1 Kerangka

**arta-api**

- [x] `go mod init arta-api`, `go 1.27.5`, `.gitignore`, `.env.example`.
- [x] Docker Compose lokal: Postgres 17 + pgvector, dan penangkap email lokal (Mailpit).
- [x] Gin: konfigurasi dari env, log tanpa data sensitif, format error, CORS.
- [x] `/health/live`, `/health/ready`, `/docs` dari `openapi.yaml` yang ditanam.
- [x] `cmd/api`, `cmd/migrate`, `cmd/healthcheck`, golang-migrate.
- [x] Dockerfile; CI `quality`, `integration`, `contract`, `security`.

**arta-app**

- [x] `flutter create` dengan `applicationId` `app.arta.finance`, struktur folder.
- [x] Palet, tipografi, ikon; dicatat di panduan desain.
- [x] Tema, router, tata letak adaptif, semantik web.
- [x] Tema gelap saja, Figtree dengan kredit, permukaan kaca, animasi dasar, MVVM.
- [x] `--dart-define`, klien Dio, pemetaan error, format uang dan tanggal.
- [x] CI `flutter analyze` dan `flutter test`.

**Dari pengelola**

- [x] Docker Desktop menyala.
- [x] Setujui palet aplikasi (2026-12-24).
- [x] Setujui logo gunungan (2026-12-24).

**Selesai bila:** aplikasi lokal berhasil memanggil `/health/ready` API lokal, dan CI hijau di kedua repo.

### F1.2 Daftar dan masuk

**arta-api**

- [x] Migrasi `users`, `refresh_tokens`, `email_tokens`.
- [x] `/auth`: `register`, `verify-email`, `resend-verification`, `login`, `refresh`, `logout`, `forgot-password`, `reset-password`.
- [x] Argon2id, access token 15 menit, refresh token dirotasi.
- [x] Akun `ADMIN_EMAIL` yang sudah terverifikasi langsung `active` tanpa persetujuan.
- [x] Email lewat SMTP, batas per IP dan per email, batas email pendaftaran per hari.
- [x] Pembersihan harian token kedaluwarsa dan akun yang belum terverifikasi lebih dari 7 hari.
- [x] Tes: pemakaian ulang refresh token, jawaban sama untuk email yang ada atau tidak.

**arta-app**

- [x] Masuk, Daftar, Verifikasi email, Menunggu persetujuan, Lupa password, Atur ulang password.
- [x] Refresh token di `flutter_secure_storage`, interceptor pembaru token, penjaga rute.

**Selesai bila:** daftar dari web lokal, email masuk ke Mailpit, verifikasi berhasil, lalu login menyatakan "menunggu persetujuan". Akun admin langsung bisa masuk.

### F1.3 Persetujuan pendaftaran

**arta-api**

- [x] `GET /me` dengan `is_admin` dari `ADMIN_EMAIL`.
- [x] `/admin/registrations`: antrean, setujui, tolak atau cabut akses (sesi dimatikan). Bukan admin mendapat 404.
- [x] Status akun diperiksa di setiap request.
- [x] Email ke admin saat ada antrean, dan ke pengguna saat disetujui.

**arta-app**

- [x] Beranda dasar dengan avatar menuju Akun, dan kerangka halaman Akun.
- [x] "Setujui pengguna baru" di Akun (hanya admin), dengan jumlah antrean dan konfirmasi saat mencabut akses.
- [x] Logo, pembukaan beranimasi, dan panel kaca (permintaan pengelola setelah melihat hasilnya).

**Selesai bila:** akun uji disetujui dari aplikasi lalu bisa masuk, dan akun yang dicabut langsung tertolak.

### F1.4 Rilis pertama

**arta-api**

- [x] CI membangun image ke `ghcr.io/growth-with-arta/arta-api` saat tag `v*`. `v0.1.0` dibuat 2026-12-24.
- [x] Preflight diulang, lalu database, peran, `compose.yml`, `.env`, dan blok Caddy di VPS ([deployment](08-deployment.md)). Terpasang 2026-12-24.
- [x] Backup harian, salinan di luar VPS, dan **restore dicoba sekali** (2026-12-24).

**arta-app**

- [x] Workflow rilis APK dengan keystore dari secret repo. `v0.1.0` terbit 2026-12-24.
- [x] Uji di HP sungguhan dari APK rilis: terpasang dan terbuka di Samsung A35 (Android 16), pembukaan dan layar masuk benar. Masuk dengan akun di HP belum dicoba.
- [x] PWA: `_headers`, `manifest.json`, dan ikon layar utama.
- [x] Deploy web ke Cloudflare Pages; alamatnya diisi ke `WEB_ORIGINS` dan `WEB_BASE_URL`: `https://growth-with-arta.pages.dev`.
- [x] [Pemeriksaan path lokal](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/05-release.md#daftar-periksa-rilis) pada build web.

**Dari pengelola**

- [x] Brevo: kunci SMTP di `.env`, pengirim diverifikasi, IP VPS diizinkan. Login SMTP dari VPS diterima.
- [x] Login Cloudflare (`wrangler login`).
- [x] Buat keystore dan passwordnya, simpan cadangan, isi secret repo. Cadangan di luar laptop dikonfirmasi pengelola 2026-12-25.
- [x] Ubah paket GHCR menjadi publik.
- [x] Akses SSH ke VPS, atau jalankan perintah deploy sendiri.
- [x] Daftar sebagai admin dengan `ADMIN_EMAIL` di web produksi: email verifikasi sampai dan menu persetujuan terbuka.

**Selesai bila:** daftar, persetujuan, dan masuk berjalan di HP dan browser pada alamat produksi, diuji dengan alamat email kedua milik pengelola. Alamat aplikasi belum dibagikan.

**Ditutup pengelola pada 2026-12-24.** Uji dengan email kedua, masuk di HP, dan pemeriksaan footer email belum dilakukan; ketiganya menjadi syarat di [F2.4](#f24-siap-dibagikan).

## M2: Uang masuk dan keluar

### F2.0 Dompet, utang, kategori

**arta-api**

- [x] Migrasi `accounts`, `categories`, dengan kolom sinkron.
- [x] `GET /sync` dan aturan versi ([ADR 0009](adr/0009-offline-first-sinkronisasi.md)).
- [x] `/accounts` termasuk dompet utang (`debt_type`, `counts_as_need`, `paid_in_full`) dan arsip.
- [x] `/categories` dengan kategori bawaan, dibuat juga untuk akun yang sudah ada sebelum fase ini.
- [x] `PATCH /me` untuk tanggal awal periode; fungsi periode dengan tes (tanggal 1 dan 28, pergantian tahun, tengah malam Jakarta).

**arta-app**

- [x] SQLite (`drift`) di Android dan web, repository membaca dari SQLite, outbox dan tarik perubahan.
- [x] Onboarding: sambutan, periode, dompet dan saldo awal.
- [x] Dompet: daftar, detail, tambah dan ubah, termasuk utang.
- [x] Beranda menampilkan dompet dan saldonya (dilengkapi di F2.3).
- [x] Akun: kategori, profil dan periode.

**Selesai bila:** semua dompet dan utang tercatat, dan utang tampil terpisah dari uang yang dimiliki.

### F2.1 Transaksi

**arta-api**

- [x] Migrasi `transactions` dengan constraint dan indeks.
- [x] `/transactions`: buat (idempoten dengan UUID klien), transfer dengan admin, daftar dengan filter dan cursor, ubah, hapus lunak dan kembalikan (lewat `PATCH`).
- [x] Saldo dihitung dari transaksi.
- [x] Tes: properti saldo, idempotensi, constraint.

**arta-app**

- [x] Lembar Catat: pemasukan, pengeluaran, transfer, sakelar "admin dipotong dari nominal" dengan pratinjau.
- [x] Catat tanpa koneksi: masuk outbox, tanda "menunggu sinkron", dan penyelesaian konflik.
- [x] Daftar dan filter, detail dan ubah, hapus dengan urungkan.
- [x] Navigasi pil mengambang di bawah 900 px. Dipindah dari F2.0: Transaksi adalah tujuan keduanya.

**Selesai bila:** pengeluaran biasa selesai dalam 3 langkah dan saldo sesuai. **Mulai pakai sehari-hari di sini.**

### F2.2 Cocokkan saldo

**arta-api**

- [x] Migrasi `reconciliations`; `/accounts/{id}/reconcile`; selisih menjadi `adjustment`.

**arta-app**

- [x] Layar cocokkan saldo, dengan tawaran mencatat rinciannya. Butuh koneksi dan outbox kosong.

**Selesai bila:** saldo di aplikasi bisa disamakan dengan saldo asli, dan selisihnya tercatat.

### F2.3 Beranda

**arta-api**

- [x] Ringkasan periode (pendapatan, kebutuhan, keinginan, tabungan, belum tercatat) sebagai fungsi murni di `analysis/`, termasuk aturan utang.
- [x] `GET /overview`, dengan "perhatian" untuk dompet yang belum dicocokkan.

**arta-app**

- [x] Beranda dengan state kosong, loading, dan error; angka bergulir ([gerak](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/03-design-guidelines.md#gerak)).

**Selesai bila:** "ke mana uang saya periode ini?" terjawab dari Beranda.

### F2.4 Siap dibagikan

**arta-api**

- [x] `/auth/sessions`, `GET /me/export`, `DELETE /me` (meminta password).
- [x] Uji otorisasi pengguna A terhadap B di semua endpoint.

**arta-app**

- [x] Akun: perangkat (sesi), ekspor data, hapus akun.
- [x] Halaman kebijakan privasi dengan kontak alamat ARTA.

**Dari pengelola**

- [x] Sisa F1.4: daftar dengan email kedua lalu disetujui.
- [x] Sisa F1.4: pengirim serta footer email tidak memuat data pribadi. Diperiksa pada satu email produksi (2026-12-25): pengirimnya ARTA lewat alamat `brevosend.com`, tanpa footer.
- [x] Periksa apakah Brevo melacak buka dan klik (2026-12-25): tautan verifikasi di email produksi tidak diganti, dan pengelola menyimpan setelan pelacakan anonim ([rinciannya](08-deployment.md#pelacakan-brevo)).
- [x] Alamat kontak ARTA yang boleh tampil untuk umum, dan rilis kebijakan privasi (2026-12-24).
- Dilewati (2026-12-25): coba di iPhone sungguhan. Pengelola tidak punya perangkatnya, jadi Safari dan layar utama iOS tetap belum diuji.

**Selesai bila:** semua butir [wajib sebelum membagikan](07-security-privacy.md#wajib-sebelum-membagikan-alamat-aplikasi) tercentang. **Akun orang lain baru disetujui setelah fase ini.**

## M3: Rencana

### F3.0 Transaksi berulang

**arta-api**

- [x] Migrasi `recurring` dan kolom `recurring_id`.
- [x] `/recurring`, `/recurring/due`, `confirm`, `skip`; jatuh tempo masuk ke "perhatian".

**arta-app**

- [x] Tab Rencana; daftar, form, dan jatuh tempo; konfirmasi dari Beranda.
- [x] Notifikasi pengingat di Android. Dinyatakan selesai oleh pengelola 2026-12-25.

**Selesai bila:** gaji dan tagihan rutin cukup dikonfirmasi, tidak tercatat otomatis.

### F3.1 Anggaran

**arta-api**

- [x] Migrasi `budgets`; `/budgets` dengan realisasi dan status; yang melebihi masuk ke "perhatian".

**arta-app**

- [x] Daftar, form, detail; status dengan teks dan ikon.

**Selesai bila:** anggaran total dan per kategori menunjukkan status yang benar.

### F3.2 Tujuan dan dana darurat

**arta-api**

- [x] Migrasi `goals`, `goal_entries`; `/goals`, `/goal-entries`, `/goals/order`.
- [x] Prioritas, progres, estimasi per periode; rata-rata tiga periode tertutup.
- [x] `darurat_dihitung` dan target; `PATCH /me` untuk status keluarga, anak, pengali, dan basis.

**arta-app**

- [x] Daftar berurut prioritas, form, detail, kontribusi (pindahkan uang atau sisihkan).
- [x] Pertanyaan status keluarga dan dana darurat saat fiturnya pertama dibuka.

**Selesai bila:** dana darurat dan tujuan lain punya progres dan estimasi.

## M4: Wawasan

### F4.0 Indikator kesehatan

**arta-api**

- [x] `GET /analysis/health`: empat indikator, dengan syarat tampil dan label "data belum lengkap".
- [x] Diminta pengelola 2026-12-24: jenis kelamin, tempat dan tanggal lahir di `/me` (migrasi 9), serta harga dolar, emas, dan bitcoin di `/overview`.
- [x] Diminta pengelola 2026-12-24: grafik harga dolar, emas, dan bitcoin (`GET /market/history`).

**arta-app**

- [x] Tab Wawasan dengan empat indikator; paket grafik dipilih (`fl_chart`, dipasang di fase yang pertama membutuhkannya); kalimat "bukan nasihat keuangan".
- [x] Diminta pengelola 2026-12-24: sapaan "Mas" atau "Mba" dengan nama depan, umur dan tempat lahir di Akun, harga pasar di Beranda, dan navigasi HP tanpa tombol Catat di tengah.
- [x] Diminta pengelola 2026-12-24: harga di Beranda bisa diketuk, dengan grafik per hari, minggu, bulan, 1 tahun, dan 5 tahun.

**Selesai bila:** empat indikator tampil dengan alasan, atau penjelasan data apa yang kurang.

### F4.1 50/30/20

**arta-api**

- [x] `GET /analysis/benchmark`: aktual, pembanding, rincian kategori, banding periode sebelumnya.

**arta-app**

- [x] Layar 50/30/20 dan rincian kategori, tanpa label gagal.

**Selesai bila:** aktual tampil di samping pembanding.

### F4.2 7 Tangga

**arta-api**

- [x] `GET /analysis/ladder` sesuai [kriteria](02-domain-rules.md#7-tangga-ternak-uang), termasuk "belum bisa dinilai" dan atribusi.

**arta-app**

- [x] Layar 7 Tangga; Tentang & kredit di Akun (atribusi dan disclaimer).

**Selesai bila:** tangga saat ini, syarat, dan progresnya tampil dari data.

### F4.3 Rencana alokasi

Butuh F4.2, karena pembagiannya mengikuti tangga saat ini.

**arta-api**

- [x] `GET /analysis/allocation` dengan alasan tiap baris.

**arta-app**

- [x] Layar rencana alokasi.

**Selesai bila:** setiap angka saran punya alasan.

### F4.4 Compounding

Butuh F4.3, karena setoran bawaan diambil dari rencana alokasi.

**arta-api**

- [x] `POST /analysis/compounding`, tidak disimpan.

**arta-app**

- [x] Simulator: setoran dan hasil pengembangan dipisah, grafik, tabel per tahun, label simulasi.

**Selesai bila:** hasil cocok dengan rumus dan asumsinya terlihat.

## M5: Tanya ARTA

### F5.0 Uji risiko dan pagar AI

**arta-api**

- [x] Uji tool calling pada tiap penyedia di `AI_PROVIDER_ORDER` (`go run ./cmd/aicheck`). Lolos pada ketiganya 2026-12-24.
- [x] Klien OpenRouter (urutan penyedia, ZDR, batas harga).
- [x] `PUT /me/ai-consent`, `ai_usage`, kuota harian, batas biaya bulanan.

**arta-app**

- [x] Uji streaming di Flutter web.
- [x] Persetujuan AI, dan halaman Privasi dan AI di Akun.

**Dari pengelola**

- [x] API key OpenRouter khusus ARTA dengan batas kredit: USD 0,5 per pekan, menurut pengelola 2026-12-25.
- [x] Setelan privasi akun OpenRouter: ZDR untuk **All models**, dengan semua pengecualian Safety Retention mati, sebelum kuncinya dipakai dengan data pengguna ([alasannya](06-ai-rag.md#setelan-privasi-openrouter)).

**Selesai bila:** tool calling lolos pada penyedia yang dipakai, cara streaming di web sudah diputuskan, dan tanpa persetujuan tidak ada data terkirim.

### F5.1 Chat dengan data

**arta-api**

- [x] Migrasi `conversations`, `messages`; `/conversations` dan pesan dengan SSE.
- [x] Sepuluh [tool baca](06-ai-rag.md#tool) di luar pencarian teks, memakai fungsi yang sama dengan layar.
- [x] Instruksi sistem, ringkasan percakapan, catatan penyedia, token, dan biaya.

**arta-app**

- [x] Tab Tanya: daftar percakapan, jawaban mengalir, coba lagi, kuota habis, keterangan batasan.

**Selesai bila:** "berapa pengeluaran makan bulan ini?" dijawab dengan angka dari tool. Terbukti dengan penyedia tiruan dan satu pertanyaan ke model sungguhan (2026-12-24).

### F5.2 RAG

**arta-api**

- [x] `knowledge/`: 7 Tangga, 50/30/20, dana darurat, compounding, biaya admin, cara ARTA menghitung.
- [x] `rag_chunks`, `embedding_jobs`, worker; indeks saat disetujui, hapus saat dicabut.
- [x] Ringkasan periode, pencarian hybrid, tool `search_knowledge` dan `search_my_notes`.
- [x] Set evaluasi berbahasa Indonesia, tesnya, dan workflow `RAG eval` di CI.

**arta-app**

- [x] Sitasi yang bisa diketuk.

**Dari pengelola**

- Dibatalkan pengelola 2026-12-25: API key terpisah untuk `RAG_EVAL_API_KEY`. Cukup kunci utama, jadi recall@5 hanya diukur di laptop.
- [x] recall@5 minimal 0,8, diukur dengan kunci sungguhan: 1,00 pada 76 pertanyaan (2026-12-24, [hasilnya](06-ai-rag.md#evaluasi)). Rerank diuji dan tidak dipakai.

**Selesai bila:** set evaluasi lolos, dan jawaban menyertakan sitasi atau mengatakan datanya tidak ada.

### F5.3 Insight berkala

**arta-api**

- [x] `insights`, `/insights`, pembuatan saat periode tertutup, pencocokan angka, tanda usang.

**arta-app**

- [x] Daftar dan detail insight: temuan, penafsiran, saran, batasan.

**Selesai bila:** periode yang tertutup punya insight yang angkanya cocok dengan data.

### F5.4 Insight per rentang, kalender, dan layar lebar

Diminta pengelola 2026-12-25.

**arta-api**

- [x] Insight otomatis tiap minggu, periode, dan tahun, serta rentang pilihan (`kind`, migrasi 15).
- [x] `PATCH /conversations/{id}` untuk mengganti nama percakapan.
- [x] `GET /recurring/calendar`.

**arta-app**

- [x] Insight per minggu, bulan, tahun, dan tanggal pilihan.
- [x] Ganti nama percakapan.
- [x] Kalender di Rencana: jatuh tempo dan tenggat tujuan.
- [x] Setiap layar memakai seluruh lebar desktop; kartu Beranda diam; tanda kurung hilang dari label dan teks aplikasi. Ringkasan periode untuk pencarian AI masih memakainya, karena mengubahnya butuh indeks ulang.

**Selesai bila:** minggu, periode, dan tahun yang berakhir punya insight tanpa diminta, dan tidak ada layar yang mengambang di tengah desktop.

## M6: Jawaban yang bisa dipercaya

M6 sampai M8 disepakati pengelola 2026-12-25. Pencarian sudah diukur di F5.2, sedangkan jawaban akhirnya baru diukur di F6.0.

### F6.0 Uji jawaban

**arta-api**

- [x] Set uji 30 sampai 40 pertanyaan atas akun fiktif, termasuk yang datanya tidak ada dan catatan yang berisi perintah untuk model.
- [x] Pemeriksa otomatis: tool yang dipanggil, angka di jawaban ada di hasil tool, sitasi menunjuk sumber yang benar, dan jawaban "tidak ada" saat datanya kosong.
- [x] Tes pemeriksanya dengan penyedia tiruan, berjalan di CI tanpa kunci.
- [x] Skor awal dengan model sungguhan (30, 33, dan 32 dari 40), dicatat di [06-ai-rag.md](06-ai-rag.md#evaluasi).

**Dari pengelola**

- [x] Izin memakai kunci sungguhan untuk pengukuran, 2026-12-25. Biayanya sekitar USD 0,0035 sekali jalan, dengan data fiktif saja.

**Selesai bila:** skor awal tercatat dan pengukurannya bisa diulang dengan satu perintah.

### F6.1 Perbaiki yang meleset

**arta-api**

- [x] Perbaiki instruksi, tool, dan materi menurut hasil F6.0 dan temuan dari percakapan pengelola.
- [x] Setiap pertanyaan nyata yang gagal ditulis ulang dengan data fiktif, lalu masuk set uji.
- [x] Cocokkan angka jawaban dengan hasil tool di server. Yang tidak cocok ditulis ulang sekali, dan yang tetap meleset diberi catatan ([alurnya](06-ai-rag.md#alur-satu-pesan-chat)).

**Dari pengelola**

- [x] Pertanyaan yang meleset. Atas permintaan pengelola, agen yang bertanya di akun aslinya 2026-12-25, dan data ujinya sudah dihapus lagi.

**Selesai bila:** semua angka di set uji benar, dan pertanyaan yang tadinya lolos tetap lolos.

### F6.2 Persetujuan dan jatah

**arta-api**

- [x] Hapus jatah harian pertanyaan. Insight yang diminta sendiri tetap 3 per hari.

**Dari pengelola**

- [x] Persetujuan ulang tidak perlu, karena belum ada pengguna lain (2026-12-25).
- [x] Batas kunci tetap USD 0,5 per pekan dan tanpa jatah harian, karena penggunanya baru pengelola, keluarga, dan teman (2026-12-25). Tinjau lagi sebelum mengundang lebih banyak orang: satu pengguna bisa menghabiskan anggaran bersama.

**Selesai bila:** pertanyaan tidak dibatasi per hari, dan anggaran bulanan tetap menahan biaya.

### F6.3 Catatan lama dan pengingat harian

Diminta pengelola 2026-12-25.

**arta-api**

- [x] `skip_balance` pada transaksi (migrasi 16): dihitung di laporan, tidak mengubah saldo, dan boleh bertanggal sebelum saldo awal.

**arta-app**

- [x] Sakelar "Saldo tetap" di lembar Catat.
- [x] Pengingat mencatat setiap malam pukul 20.15 di Android, dengan sakelar di Akun.

**Dari pengelola**

- [x] Setelah APK-nya dirilis: pastikan notifikasi pukul 20.15 muncul di HP (tercatat di riwayat Android, 2026-12-26 pukul 20.15.16).

**Selesai bila:** transaksi lama tercatat tanpa mengubah saldo, dan pengingat muncul di HP sungguhan.

## M7: Catat lewat chat

### F7.0 Satu transaksi

**arta-api**

- [x] Kalimat seperti "kopi 18rb pakai GoPay" menjadi draf transaksi. Model hanya mengisi draf dan tidak punya tool yang menulis data.
- [x] Draf divalidasi server. Nominal, dompet, atau kategori yang tidak jelas ditandai kosong.
- [x] Set uji kalimat berbahasa Indonesia: "18rb", "1,5jt", "kemarin", dan nama dompet yang mirip.

**arta-app**

- [x] Layar konfirmasi yang bisa diubah. Penyimpanannya lewat jalur Catat yang sudah ada, termasuk outbox dan urungkan.

**Selesai bila:** satu pengeluaran tercatat dari satu kalimat, tidak ada yang tersimpan tanpa konfirmasi, dan isian yang kurang ditanyakan.

### F7.1 Lebih cepat

Semula menunggu F7.0 terbukti dipakai; pengelola memintanya langsung 2026-12-25.

- [x] Beberapa transaksi dalam satu kalimat, dan transfer.
- [x] Usulan kategori dan dompet dari kebiasaan pengguna.

**Selesai bila:** pengeluaran umum tercatat dengan langkah lebih sedikit daripada lewat lembar Catat.

Selesai dibuat 2026-12-25 ([cara kerjanya](06-ai-rag.md#draf-transaksi)). Draf yang lengkap tinggal diketuk Simpan: tulis, kirim, simpan. Lembar Catat butuh nominal, kategori, dompet, dan Simpan untuk setiap transaksi. Belum dicoba di HP.

## M8: Ketahanan

### F8.0 Pemberitahuan

Selesaikan sebelum mengundang lebih banyak orang. Boleh disisipkan di antara fase M6 dan M7.

**arta-api**

- [x] Email ke admin saat backup atau pengirimannya ke Google Drive gagal.
- [x] Email ke admin saat jatah AI hampir habis, atau saat OpenRouter menolak karena kredit habis.
- [x] Pemantau di luar VPS yang memeriksa `/health/ready` ([batasnya](08-deployment.md#pemberitahuan)).

Selesai dibuat 2026-12-25, dirilis di `v0.9.0`. Di laptop, backup yang gagal dan jatah kunci yang hampir habis dibuat dengan sengaja, dan emailnya sampai di Mailpit; anggaran bulanan dan kredit habis diuji dengan tes otomatis. Pemantau diuji di GitHub dengan alamat yang tidak ada.

**Dari pengelola**

- [x] Email dari [uji email backup](08-deployment.md#pemberitahuan) sampai (dijalankan di VPS 2026-12-25).
- [x] Pastikan email dari pemantau sampai saat pemeriksaannya gagal (2026-12-27).

**Selesai bila:** ketiga kegagalan itu dibuat dengan sengaja, dan pemberitahuannya sampai.

### F8.1 Uji beban

- [x] 100 pengguna bersamaan di laptop dengan penyedia AI tiruan: catat, sinkron, Beranda, dan Tanya ARTA.

**Selesai bila:** titik macet pertama dan jumlah pengguna saat itu terjadi tercatat. Ini syarat sebelum ARTA dibuka lebih luas.

Selesai 2026-12-25: 100 pengguna lancar. Macet pertama pada 800 pengguna, saat 400 orang masuk dalam 10 detik, karena pemeriksaan password memakai semua CPU ([hasil lengkap](09-testing.md#uji-beban)).

### F8.2 Dua salinan API

F8.1 belum menunjukkan perlu; pengelola memintanya langsung 2026-12-25. Produksi tetap satu salinan.

- [x] Kunci di database untuk pengindeksan dan insight otomatis. Tanpa itu, dua salinan API bisa membayar pekerjaan yang sama dua kali.
- [x] Pindahkan batas permintaan yang sekarang ada di memori proses.

**Selesai bila:** dua salinan API berjalan bersama tanpa pekerjaan ganda.

Tercapai 2026-12-25 di laptop, dengan dua container pada satu database dan penyedia AI tiruan: tiap insight dan vektor dibuat sekali, satu email jatah, 30 percobaan masuk dihitung bersama, dan salinan kedua mengambil alih 18 detik setelah yang pertama dimatikan ([cara kerjanya](03-architecture.md#pekerjaan-latar-di-dalam-proses-api)).

## M9: Kebiasaan

Rancangan 2026-12-26: [alasan dan rinciannya](11-kebiasaan.md). Urutannya disetujui pengelola di hari yang sama.

### F9.0 Ke mana uang saya

**arta-api**

- [x] Empat kategori belanja baru untuk akun baru, dan cara menambahkannya ke akun lama atas permintaan pengguna. Akun lama memakai `POST /categories` yang sudah ada.
- [x] Rincian satu periode: per kategori dengan jumlah kali dan perubahan, kecil tetapi sering, dan belum tercatat (`GET /analysis/spending`).
- [x] Ukur ulang set uji draf dan jawaban, karena daftar kategorinya bertambah ([hasilnya](06-ai-rag.md#jawaban)).

**arta-app**

- [x] Layar "Ke mana uang saya" dari kartu di Beranda.
- [x] Tawaran "Pecah Belanja?" dan memindahkan beberapa transaksi sekaligus.
- [x] Kategori yang sering dipakai tampil di depan di lembar Catat.

**Selesai bila:** pengguna bisa menyebut tiga pos pengeluaran terbesarnya dan pengeluaran kecil yang paling sering, dari Beranda, tanpa chat.

### F9.0a Pengenalan dan ARTA Maxxing

Diminta pengelola 2026-12-26, sebelum F9.1. Alurnya ada di [arta-app](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/02-user-flows.md#p-pengenalan-dan-arta-maxxing).

- [x] Pengenalan sebelum masuk, sekali per perangkat, bisa dilewati dan dibuka lagi dari Akun.
- [x] ARTA Maxxing di Akun: yang sudah dan belum terisi, beserta alasannya.
- [x] Tanggungan lain dan pekerjaan di `/me` (migrasi 21), dipakai pengali dana darurat.
- [x] Umur disebut di hasil Simulator.

### F9.1 Jeda beli

**arta-api**

- [x] Tabel `wishes` dengan sinkronisasi, ekspor, hapus akun, dan uji pengguna A terhadap B.
- [x] Keinginan yang masa tunggunya habis masuk "perhatian" di `/overview`.

**arta-app**

- [x] Formulir, daftar, dan kartu yang membandingkan barang sekarang dengan yang diinginkan.
- [x] Empat keputusan: beli, tabung dulu, tunggu lagi, batal. Pengingatnya di Beranda dan notifikasi Android.
- [x] "Batal beli" berlabel perkiraan dan terpisah dari total uang.

**Selesai bila:** satu keinginan bisa dicatat, ditunggu, lalu diputuskan, dan keinginan yang masih menunggu tidak mengubah rencana alokasi.

### F9.2 Hari gajian

**arta-app**

- [x] Lembar "Sisihkan dulu?" setelah gaji dicatat atau dikonfirmasi, dengan nominal dari `GET /analysis/allocation`, nominal terakhir, atau isian sendiri.
- [x] Menawarkan dompet cadangan bila belum ada. Bisa dilewati dan muncul sekali per periode.

**Selesai bila:** mencatat gaji sampai transfer ke cadangan tersimpan butuh paling banyak dua ketukan tambahan, di luar mengetik nominal bila rencana alokasi belum bisa dihitung.

### F9.3 Tombol mata

**arta-app**

- [x] Penyamaran nominal di satu tempat, berlaku di semua layar, notifikasi, dan pembaca layar.
- [x] Tes yang gagal bila ada layar yang masih menampilkan nominal saat disamarkan.

**Selesai bila:** saat mata tertutup, tidak ada nominal milik pengguna yang terlihat atau dibacakan, dan pilihannya bertahan setelah aplikasi ditutup.

## Gaji, kebutuhan, dan batas saran

Disetujui pengelola 2027-01-01 ([ADR 0013](adr/0013-gaji-kebutuhan-dan-batas-saran.md)). Kedua bagian dirilis bersamaan.

- [x] **arta-api**: pemasukan yang dihitung nanti, satu perkiraan pemasukan dan kebutuhan, tagihan paylater lebih dulu, dan yang bisa dipindahkan sekarang. Diuji di laptop, belum dirilis.
- [x] **arta-app**: memilih kapan gaji dihitung, mengisi biaya hidup sebulan, menampilkan batas saran, serta teks persetujuan dan kebijakan privasi. Diuji di laptop, belum dirilis.
- [ ] Ukur instruksi Tanya ARTA yang berubah dengan model sungguhan, setelah diizinkan pengelola.

## Tanya ARTA yang mengerti dan ingat

Diminta pengelola 2027-01-01 ([ADR 0014](adr/0014-alat-hitung-dan-ingatan.md)). API dirilis lebih dulu, lalu aplikasi.

- [x] **arta-api**: sisa uang dari biaya yang disebut pengguna, transaksi berulang dan nama hari, ingatan yang disetujui, instruksi yang lebih pendek, dan tujuh soal baru. Diuji di laptop dengan penyedia tiruan, belum dirilis.
- [x] **arta-app**: kartu usulan, layar "Yang ARTA tahu tentang Anda", serta teks persetujuan dan kebijakan privasi. Diuji di laptop, belum dirilis.
- [ ] Ukur dengan model sungguhan atas data fiktif, setelah diizinkan pengelola. Sebelum itu belum terbukti bahwa model menjawab gambaran satu bulan dalam satu giliran.

## Usulan, belum disepakati

- Impor CSV atau mutasi. Usulan terdepan setelah M9; butuh contoh berkas mutasi yang sudah disamarkan dari pengelola.
- Biaya kepemilikan barang: servis, langganan, dan aksesorinya dijumlahkan.
- Hari bebas utang. Belum jelas untuk utang yang tidak pernah dicatat, dan hitungan yang kembali ke nol bisa terasa menghukum.
- Domain sendiri untuk API dan web.
- Dompet bersama keluarga. Ini mengubah aturan bahwa data hanya milik satu pengguna, jadi butuh ADR.

## Ditunda sampai ada alasan terukur

- Memisahkan database dari server aplikasi. Semula bagian F8.2. Butuh server atau layanan database berbayar, dan F8.1 belum menunjukkan perlu.
- Layanan Python atau LangChain: ditinjau lagi bila ARTA harus membaca dokumen rumit atau menjalankan model sendiri.
- [Rerank](06-ai-rag.md#rerank) dan indeks HNSW.
