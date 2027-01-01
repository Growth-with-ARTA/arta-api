# Handoff ARTA API

Terakhir diperbarui: 2027-01-01. Perbarui file ini setiap kali sebuah fase selesai atau keadaan produksi berubah.

## Ringkas

- Produksi menjalankan F1.0 sampai F9.3 ditambah Tahap 1 dan 2: API, web, dan APK `v0.13.0`, skema 26, satu salinan API.
- M1 sampai M9 selesai dan dirilis; [M9: Kebiasaan](docs/11-kebiasaan.md) pada 2026-12-26. Belum ada milestone berikutnya yang disepakati; usulannya di [roadmap](docs/10-roadmap.md#usulan-belum-disepakati). Memisahkan database ditunda.
- Yang menunggu pengelola bertanda **[P]** di [langkah berikutnya](#langkah-berikutnya).
- API `v0.12.1` **terpasang 2026-12-28**, tanpa migrasi: bila pengguna mengkritik bahwa gaji atau harga dianggap tetap, Tanya ARTA langsung menghitung ulang dengan tiga kemungkinan; masa tanpa gaji mendahulukan cadangan, yang bisa ditandai dari uang yang sudah ada; skema ekspor di Swagger dilengkapi. 77 dari 78 soal dengan model sungguhan.
- `v0.12.0` **terpasang 2026-12-28** (permintaan pengelola): Tanya ARTA tidak lagi menganggap gaji dan harga tetap. `get_decision_plan` memberi tiga kemungkinan (lebih berat, seperti sekarang, lebih baik), membedakan waktu untuk satu tujuan saja dari waktu sesudah tujuan lain, dan tidak menyebut bulan di atas lima tahun ([aturannya](docs/02-domain-rules.md)). Pengguna bisa menulis "Penghasilan ke depan" (`income_note`), yang dibaca Tanya ARTA. Pencarian internet lewat `search_web` punya persetujuan sendiri dan mati sejak awal ([ADR 0012](docs/adr/0012-pencarian-internet.md)). Migrasi 24 hanya menambah tiga kolom. Tes otomatis lolos; dengan model sungguhan 76 dari 78 soal, dua kali, dan aturan memilih di antara dua barang diukur enam kali (17 dari 18). Yang meleset berganti-ganti, jadi jawaban AI tetap bisa keliru. Backup dibuat, dipulihkan sebagai uji, dan dikirim ke Drive sebelum migrasi; sesudahnya jumlah data sama, log tanpa galat, dan layanan lain tetap berjalan. Sesudahnya dicoba di produksi dengan akun sungguhan (2026-12-28): pencarian internet berjalan dan angkanya cocok dengan sumbernya, dan kritik soal gaji tetap langsung dihitung ulang. Kekurangan yang ditemukan ada di [bagian tersendiri](#kekurangan-tanya-arta-yang-diketahui). Belum dicoba: "Penghasilan ke depan" yang terisi pada akun sungguhan.
- `v0.11.0` **terpasang 2026-12-28** (permintaan pengelola): insight otomatis hanya dalam tujuh hari sesudah rentangnya berakhir dan tidak untuk waktu sebelum akun dibuat; `get_overview` menyebut catatan "Saldo tetap"; tool baru `get_decision_plan` supaya Tanya ARTA bisa menyarankan urutan keinginan, perkiraan waktunya, dan kebiasaan belanja yang bisa dikurangi; instruksi Tanya ARTA dan insight lebih singkat dan tanpa tanda baca berlebihan; nama kategori bawaan memakai "dan" untuk akun baru (akun lama tidak diubah). Tujuan punya `purpose` dan `current` (migrasi 23, hanya menambah dua kolom), dibaca Tanya ARTA, dan ada materi `knowledge/pinjaman.md`. Aplikasi `v0.11.0` butuh API ini, karena API lama menolak dua isian itu. Tes otomatis lolos. Instruksinya sudah diukur dengan model sungguhan (67 dari 68 soal, lalu empat soal terkait diulang setelah perbaikan terakhir); mengukur lagi butuh izin pengelola. Sebelum migrasi, backup dibuat dan pemulihannya diperiksa. Sesudahnya jumlah akun, dompet, transaksi, dan tujuan sama, `/health/ready` menjawab, log tanpa galat, dan container layanan lain tetap berjalan. Formulir tujuan dilihat di lebar desktop dan 360 dengan API produksi, tanpa menyimpan apa pun. Sesudahnya Tanya ARTA dicoba dengan akun sungguhan, dan pengelola memastikan APK dan TalkBack di HP.
- `v0.13.0` **terpasang 2027-01-01** (permintaan pengelola), dalam dua bagian. Enam aturan gaji, kebutuhan, dan batas saran ([ADR 0013](docs/adr/0013-gaji-kebutuhan-dan-batas-saran.md)), dan Tanya ARTA yang mengerti dan ingat ([ADR 0014](docs/adr/0014-alat-hitung-dan-ingatan.md)): tool `calculate_money_left` dan `get_recurring`, nama hari, hal yang diingat setelah disetujui pengguna, dan instruksi yang dipendekkan. 83 dari 85 soal dan 57 dari 57 draf dengan model sungguhan. Dicoba di akun pengelola lewat Edge: gaji akhir bulan pindah ke periode berikutnya, biaya hidup diisi, rencananya cocok dengan rancangan, dan gambaran satu bulan dijawab dalam satu giliran. Yang masih meleset ada di [kekurangan](#kekurangan-tanya-arta-yang-diketahui). APK-nya belum dicoba di HP. Di branch `tahap-2-ai-yang-mengerti` riwayatnya lebih panjang; `main` memakai satu commit gabungan, jadi jangan menggabungkan branch itu lagi.

## Posisi sekarang

- Dokumen produk dan teknis ada di `docs/`.
- F1.0: repo publik [arta-api](https://github.com/Growth-with-ARTA/arta-api) dan [arta-app](https://github.com/Growth-with-ARTA/arta-app) sudah dibuat dan berisi dokumen.
- F1.1 **selesai**: kerangka API (config, router, health, `/docs`, migrasi ekstensi, Dockerfile, CI) dan kerangka aplikasi (tema gelap kaca, Figtree, MVVM, router, tata letak adaptif, klien API, ikon) sudah diuji lokal (API, web, build APK; belum di HP sungguhan). Di-push ke `main` dan CI hijau di kedua repo pada 2026-12-24.
- F1.2 **selesai**: `/auth/*` di API dan layar masuk, daftar, verifikasi, menunggu persetujuan, lupa password, dan atur ulang password di aplikasi. Diuji 2026-12-24 dengan tes otomatis dan di browser bersama Mailpit: daftar, verifikasi, "menunggu persetujuan", akun admin langsung masuk, atur ulang password, muat ulang halaman, dan dua tab sekaligus. APK rilis berhasil dibangun, belum dijalankan di HP. CI hijau.
- F1.3 **selesai**: `GET /me`, `/admin/registrations`, email antrean dan persetujuan, serta Beranda, Akun, dan Setujui pengguna baru di aplikasi. Diuji 2026-12-24 dengan tes otomatis dan di browser: akun disetujui dari aplikasi lalu bisa masuk, dan akun yang dicabut ditolak pada permintaan berikutnya; aplikasi kembali ke layar masuk saat dibuka lagi atau saat memanggil API.
- F1.4 **selesai** (ditutup pengelola 2026-12-24): API `v0.1.0` di VPS, web di Cloudflare Pages, dan [APK `v0.1.0`](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.1.0). Diperiksa: `/health/ready`, `/docs`, penolakan tanpa token, CORS hanya untuk alamat web, pendaftaran admin lewat email sungguhan, backup harian dan pemulihannya, serta tanda tangan APK. APK terpasang dan terbuka di Samsung A35 (Android 16).
- F2.0 **selesai** (2026-12-24): `/accounts`, `/categories`, `/sync`, `PATCH /me`, dan fungsi periode; di aplikasi SQLite dengan outbox, onboarding, Dompet dan utang, Kategori, serta Profil dan periode. Diuji dengan tes otomatis dan di Chrome memakai build dan header produksi: onboarding, catat tanpa koneksi, muat ulang saat API mati, kirim setelah tersambung, dua tab, konflik dengan perangkat lain, dan keluar. Total uang dan utang menunggu `/overview` di F2.3.
- F2.1 dan F2.2 **selesai** (2026-12-24): `/transactions`, saldo yang dihitung dari transaksi, dan `/accounts/{id}/reconcile` (migrasi 4 dan 5, keduanya hanya menambah tabel); di aplikasi lembar Catat, daftar, filter, dan detail transaksi, navigasi pil, serta cocokkan saldo. Diuji dengan tes otomatis (termasuk saldo terhadap 150 operasi acak) dan di browser pada lebar HP, HP miring, dan desktop: catat dalam 3 langkah, catat saat API mati lalu muat ulang dan terkirim sendiri, serta cocokkan saldo dengan sebagian rincian dicatat dulu.
- `v0.2.0` (F2.0 sampai F2.2) **terpasang 2026-12-24**: API dengan skema 5, web, dan [APK](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.2.0). Backup dan pemulihannya diperiksa sebelum migrasi. Diperiksa: `/health/ready`, `/docs`, penolakan tanpa token, layanan lain di VPS, dan web sampai layar masuk; build web yang sama, diarahkan ke API lokal, diuji di Chrome dengan header produksi.
- F2.3 **selesai** (2026-12-24): hitungan periode di `internal/analysis`, `GET /overview`, dan Beranda dengan total uang, ke mana uang pergi, serta dompet yang belum dicocokkan. Tidak ada migrasi baru. Diuji dengan tes otomatis (termasuk 500 periode acak: yang belum dialokasikan sama dengan perubahan uang harian) dan di browser pada lebar HP dan desktop.
- `v0.3.0` (F2.3) **terpasang 2026-12-24**: API, web, dan [APK](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.3.0). Backup dan pemulihannya diperiksa lebih dulu. Diperiksa: `/health/ready`, `/docs`, penolakan tanpa token, layanan lain di VPS, dan web sampai layar masuk. Di Samsung A35 aplikasi diperbarui langsung dari `v0.1.0`: sesi lama tetap masuk dan tersinkron.
- F2.4 **selesai**: `/auth/sessions`, `GET /me/export`, `DELETE /me`, uji pengguna A terhadap B di semua alamat API, dan di aplikasi Perangkat, Unduh data, Hapus akun, serta Kebijakan privasi. Kontaknya diberikan pengelola dan ada di `AppConfig.contactEmail`; alamat emailnya diganti 2026-12-24.
- F3.0 **selesai**: `/recurring` dengan `due`, `confirm`, dan `skip` (migrasi 6), jatuh tempo di "perhatian", serta tab Rencana. Notifikasi Android belum terlihat muncul di HP.
- F3.1 dan F3.2 **selesai**: `/budgets`, `/goals`, `/goals/order`, `/goal-entries`, status keluarga dan dana darurat di `PATCH /me`, serta hitungannya di `/overview` (migrasi 7 dan 8).
- F4.0 **selesai**: `/analysis/health` dan tab Wawasan. Bersamanya, atas permintaan pengelola: jenis kelamin, tempat dan tanggal lahir di `/me` (migrasi 9), serta harga dolar, emas, dan bitcoin di `/overview`.
- `v0.4.0` (F2.4 sampai F4.0) **terpasang 2026-12-24**: API dengan skema 9, web, dan [APK](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.4.0). Fase-fase itu diuji dengan tes otomatis dan di Chrome bersama API lokal. Sebelum migrasi, backup dibuat dan pemulihannya diperiksa. Sesudahnya diperiksa: `/health/ready`, `/docs`, penolakan tanpa token, CORS, layanan lain di VPS, sumber harga pasar dari VPS, serta web sampai layar masuk dan kebijakan privasi.
- F4.1 **selesai** (2026-12-24): `GET /analysis/benchmark` dan layar 50/30/20 di Wawasan. Tidak ada migrasi baru. Diuji dengan tes otomatis (termasuk 500 periode acak: rincian berjumlah sama dengan kebutuhan dan keinginan) dan di browser pada lebar HP dan desktop bersama API lokal. Belum dicoba di HP sungguhan.
- F4.2 **selesai** (2026-12-24): `GET /analysis/ladder`, layar 7 Tangga di Wawasan, serta atribusi dan disclaimer di Akun, Tentang & kredit. Tidak ada migrasi baru. Diuji dengan tes otomatis dan di browser pada lebar HP dan desktop bersama API lokal: posisi naik dari tangga 3 sampai 6 saat datanya diubah, dan tetap terbaca saat API mati. Belum dicoba di HP sungguhan.
- F4.3 **selesai** (2026-12-24): `GET /analysis/allocation` dan layar Rencana alokasi di Wawasan. Tidak ada migrasi baru. Diuji dengan tes otomatis (termasuk 2.000 kasus acak) dan di browser pada lebar HP dan desktop bersama API lokal. Belum dicoba di HP sungguhan.
- F4.4 **selesai** (2026-12-24): `POST /analysis/compounding` dan Simulator di Wawasan, dengan grafik pertama aplikasi. Tidak ada migrasi baru. Diuji dengan tes otomatis (termasuk 500 kasus acak yang dihitung ulang bulan demi bulan) dan di browser pada lebar HP dan desktop bersama API lokal. Belum dicoba di HP sungguhan.
- F5.0 **selesai** (2026-12-24): `internal/ai` (klien OpenRouter, persetujuan, kuota harian, anggaran bulanan), `PUT /me/ai-consent`, `ai_usage` (migrasi 10, hanya menambah tabel), serta layar persetujuan di Tanya dan di Akun. Diuji dengan tes otomatis terhadap penyedia tiruan dan di browser bersama API lokal. `aicheck` dijalankan pengelola 2026-12-24: awalnya 404, lalu lolos pada Cohere, Cloudflare, dan InferenceNet setelah setelan privasi akun OpenRouter diubah.
- F5.1 **selesai dibuat** (2026-12-24): `internal/chat` (`/conversations`, SSE, ringkasan), sepuluh tool baca di `internal/ledger/tools.go`, dan migrasi 11 (hanya menambah tabel). Di aplikasi: layar Tanya dan percakapan. Diuji dengan tes otomatis dan di browser terhadap penyedia tiruan. Satu pertanyaan fiktif juga dijawab model sungguhan dengan angka yang benar (2026-12-24, 4 detik). Yang menjawab **Google**, penyedia cadangan di luar `AI_PROVIDER_ORDER` yang memakai Safety Retention, karena saat itu ketiga penyedia pilihan tersaring setelan akun ([setelannya](docs/06-ai-rag.md#setelan-privasi-openrouter)). Yang belum diketahui: seberapa patuh model sungguhan pada instruksinya (memanggil tool yang tepat, tidak memakai Markdown, menjawab "tidak ada di data ARTA").
- F5.2 **selesai dibuat** (2026-12-24): `knowledge/`, `internal/rag` (indeks dan pencarian hybrid), embedding di `internal/ai`, ringkasan periode di `internal/ledger/records.go`, tool `search_knowledge` dan `search_my_notes`, sitasi, dan migrasi 12 (dua tabel dan satu kolom baru). Di aplikasi: sumber di bawah jawaban yang bisa diketuk. Mesin pencarinya lalu ditulis ulang di hari yang sama ([ADR 0011](docs/adr/0011-pencarian-menurut-makna.md)): recall@5 naik dari 0,88 menjadi 1,00 pada set evaluasi yang sama. Diuji dengan tes otomatis, evaluasi memakai model sungguhan, dan tujuh pertanyaan ke model bahasa sungguhan atas akun fiktif. Migrasi 13 mematikan persetujuan AI lama, atas keputusan pengelola, supaya setiap orang menyetujui teks yang baru.
- Diminta pengelola 2026-12-24: grafik harga dolar, emas, dan bitcoin (`GET /market/history`, layar `/harga/:asset`), per hari, minggu, bulan, 1 tahun, dan 5 tahun. Datanya dari Yahoo Finance yang bukan API resmi. Diuji dengan tes otomatis dan di browser dari laptop.
- `v0.5.0` (F4.1 sampai F5.1) **terpasang 2026-12-24**: API dengan skema 11, web, dan [APK](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.5.0). Sebelum migrasi, backup dibuat dan pemulihannya diperiksa. Sesudahnya diperiksa: jumlah akun, dompet, dan transaksi tidak berubah, `/health/ready`, `/docs`, penolakan tanpa token di alamat baru, CORS, container layanan lain, dan web sampai layar masuk. `AI_API_KEY` sudah diisi pengelola di server, tetapi **Tanya ARTA di produksi belum dicoba**, karena butuh akun yang masuk.
- `v0.6.0` (F5.2, grafik harga, traktir kopi) **terpasang 2026-12-24**: API dengan skema 13, web, dan [APK](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.6.0). Sebelum migrasi, backup dibuat dan pemulihannya diperiksa. Sesudahnya diperiksa: jumlah akun, dompet, dan transaksi tidak berubah, `/health/ready`, `/docs`, penolakan tanpa token, CORS, container layanan lain, materi terindeks (28 potongan), Yahoo Finance menjawab dari VPS, dan web sampai layar masuk. Semua persetujuan AI lama mati. Tanya ARTA di produksi belum dicoba, karena butuh akun yang masuk.
- F5.3 **selesai dibuat** (2026-12-25): `internal/insight`, data periode di `internal/ledger/facts.go`, `/insights`, dan migrasi 14 (satu tabel dan satu kolom baru). Persetujuan AI lama tetap berlaku, atas keputusan pengelola 2026-12-25, walau teks yang dulu disetujui belum menyebut angka periode yang dikirim tanpa diminta. Di aplikasi: Insight periode di Wawasan. Diuji dengan tes otomatis dan di Chrome pada lebar HP dan desktop, terhadap penyedia AI tiruan. Dengan model sungguhan dan data fiktif, 7 dari 8 tulisan lolos [pencocokan](docs/06-ai-rag.md#insight-berkala).
- `v0.7.0` (F5.3) **terpasang 2026-12-25**: API dengan skema 14, web, dan [APK](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.7.0). Sebelum migrasi, backup dibuat dan pemulihannya diperiksa. Sesudahnya diperiksa: jumlah akun, dompet, transaksi, dan persetujuan AI tidak berubah, `/health/ready`, `/docs`, penolakan tanpa token di alamat baru, CORS, container layanan lain, dan web sampai layar masuk. Insight di produksi belum dicoba, karena butuh akun yang masuk dan periode berakhir yang berisi catatan.
- F5.4 **selesai dibuat** (2026-12-25): insight otomatis per minggu, periode, dan tahun serta rentang pilihan (`kind`, migrasi 15), `PATCH /conversations/{id}`, dan `GET /recurring/calendar`. Aplikasi `v0.7.0` tetap bisa memakai API ini, karena `GET /insights` tanpa `kind` berarti bulanan. Diuji dengan tes otomatis dan di Chrome terhadap penyedia AI tiruan; jenis insight yang baru belum dicoba dengan model sungguhan. Migrasi 15 tidak menyentuh persetujuan AI: angka mingguan dan tahunan juga terkirim atas persetujuan yang sudah ada.
- `v0.8.0` (F5.4) **terpasang 2026-12-25**: API dengan skema 15, web, dan [APK](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.8.0). Sebelum migrasi, backup dibuat dan pemulihannya diperiksa. Sesudahnya diperiksa: jumlah akun, dompet, transaksi, dan persetujuan AI tidak berubah, `/health/ready`, `/docs`, penolakan tanpa token di alamat baru, CORS, container layanan lain, dan web sampai layar masuk. Persetujuan AI lama juga berlaku untuk angka mingguan dan tahunan, atas keputusan pengelola. Insight di produksi belum dicoba.
- `v0.8.1` **terpasang 2026-12-25**: pesan khusus saat kredit OpenRouter habis, tanpa migrasi. Backup dan pemulihannya diperiksa lebih dulu; sesudahnya jumlah data dan persetujuan AI tetap, `/health/ready`, `/docs`, penolakan tanpa token, dan container layanan lain diperiksa.
- F6.1 sampai F6.3 **selesai dibuat** (2026-12-25): angka jawaban dicocokkan di server, jatah harian pertanyaan dihapus (`AI_USER_DAILY_MESSAGES` diabaikan), dan `skip_balance` (migrasi 16, satu kolom baru). Diuji dengan tes otomatis, tiga putaran model sungguhan atas data fiktif (54 dari 54), dan di browser bersama API lokal: transaksi bertanggal sebelum saldo awal tercatat, saldo tetap, laporan bertambah.
- F7.0 **selesai dibuat** (2026-12-25): `draft_transaction` ([cara kerjanya](docs/06-ai-rag.md#draf-transaksi)), kolom `messages.draft` (migrasi 17, satu kolom baru), dan kartu draf di aplikasi. Sejak ini tool menolak argumen yang tidak dikenal. Dengan model sungguhan atas data fiktif: 39 dari 39 kalimat di tiga putaran, dan soal lama 54, 54, dan 53 dari 54 (sekali salah membaca "bulan sebelumnya lagi"). Dicoba di browser bersama API lokal dengan penyedia AI tiruan. Belum dicoba di HP.
- F8.0 **selesai dibuat** (2026-12-25): email ke admin saat backup gagal (`cmd/notify`, `deploy/arta-gagal@.service`) dan saat jatah AI hampir habis (`internal/ai/watch.go`, migrasi 18, satu tabel baru), serta pemantau dari GitHub Actions (`uptime.yml`, aktif sejak masuk `main`) ([cara kerjanya](docs/08-deployment.md#pemberitahuan)). Di laptop: dump gagal dan pengiriman gagal memicu unitnya di systemd sungguhan dalam container, `arta-notify` dari image mengirim ke Mailpit, dan saldo kunci tiruan yang rendah mengirim tepat satu email walau API dinyalakan ulang. Belum terbukti di produksi.
- F7.1 **selesai** (2026-12-25): beberapa draf per pesan, transfer, dan isian dari kebiasaan ([cara kerjanya](docs/06-ai-rag.md#draf-transaksi)); `messages.draft` menjadi `drafts` (migrasi 19). Model sungguhan atas data fiktif: 56, 57, dan 57 dari 57 kalimat; soal lama 54 dari 54 di tiga putaran; recall@5 76 dari 76.
- F8.1 **selesai** (2026-12-25): `cmd/loadtest`. Di laptop 100 pengguna lancar; macet pertama pada 800, saat 400 orang masuk dalam 10 detik ([hasilnya](docs/09-testing.md#uji-beban)).
- F8.2 **selesai, pemisahan database ditunda** (2026-12-25): `internal/leader`, batas percobaan, keadaan kredit AI, dan percobaan insight di database (migrasi 20). Dibuktikan dengan dua salinan pada satu database. CI menemukan bahwa pemimpin baru bisa mulai sebelum pemimpin lama berhenti; sekarang ia menunggu 15 detik.
- `v0.9.0` (F6.0 sampai F8.2) **terpasang 2026-12-25**: API dengan skema 20, web, dan [APK](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.9.0). Sebelum migrasi, backup dibuat dan pemulihannya diperiksa. Sesudahnya diperiksa: jumlah akun, dompet, transaksi, persetujuan AI, dan pesan tidak berubah, `/health/ready`, `/docs`, penolakan tanpa token, CORS, container layanan lain, pemimpin berjalan, dan materi terindeks ulang. Email kegagalan backup terpasang di systemd dan uji kirimnya berakhir tanpa galat. Fitur barunya di produksi belum dicoba, karena butuh akun yang masuk.
- F9.0 **selesai dibuat** (2026-12-26), dirilis di `v0.10.0`: `GET /analysis/spending` ([aturannya](docs/02-domain-rules.md#ke-mana-uang-pergi)), `count` di rincian 50/30/20, dan empat kategori bawaan baru untuk akun baru. Tidak ada migrasi. Diuji dengan tes otomatis (termasuk 500 periode acak: rincian berjumlah sama dengan total) dan di browser bersama API lokal. Diukur ulang dengan model sungguhan 2026-12-26 ([hasilnya](docs/06-ai-rag.md#jawaban)): jawaban 54, 53, dan 54 dari 54; draf 57 dari 57 di tiga putaran; insight mingguan, bulanan, dan tahunan 5 dari 6, rentang pilihan 6 dari 6; recall@5 76 dari 76. Tahun yang salah dan tujuan yang kosong di draf sudah diperbaiki di server.
- F9.0a **selesai dibuat** (2026-12-26), dirilis di `v0.10.0`: `supports_others` dan `employment` di `/me` (migrasi 21, hanya menambah kolom), yang ikut menentukan [pengali dana darurat](docs/02-domain-rules.md#dana-darurat). Akun yang belum mengisinya mendapat angka yang sama seperti sebelumnya.
- F9.1 **selesai dibuat** (2026-12-26), dirilis di `v0.10.0`: `/wishes` (migrasi 22, tabel baru), `wishes` di `/sync`, `/me/export`, dan `/overview`, serta jenis `wish` di "perhatian" ([aturannya](docs/02-domain-rules.md#jeda-beli)). Tes memastikan rencana alokasi dan total uang tidak berubah, dan tidak ada tool AI yang membacanya.
- F9.2 dan F9.3 **selesai dibuat** (2026-12-26), dirilis di `v0.10.0`. Keduanya hanya di aplikasi; API tidak berubah.
- `v0.10.0` **terpasang 2026-12-26**: API dengan skema 22 dan web, lalu web dan [APK `v0.10.2`](https://github.com/Growth-with-ARTA/arta-app/releases/tag/v0.10.2) di hari yang sama. Sebelum migrasi, backup dibuat, dikirim ke Google Drive, dan pemulihannya diperiksa. Sesudahnya jumlah akun, dompet, transaksi, kategori, persetujuan AI, dan pesan sama; `/health/ready`, `/docs`, penolakan tanpa token, CORS, dan container layanan lain juga diperiksa. Layar M9 di produksi belum dicoba, karena butuh akun yang masuk.
- VPS 2026-12-27: Docker `29.10.2`, containerd `2.4.3`, dan kernel `7.0.0-56` aktif setelah reboot. Tidak ada pembaruan paket yang menunggu. Backup dibuat sebelumnya; sesudahnya semua container, termasuk milik layanan lain, menyala dan jumlah datanya tidak berubah.
- Tampilan aplikasi: hitam netral dengan panel kaca, disetujui pengelola 2026-12-24. Logo gunungan disetujui di hari yang sama; begitu juga pembukaannya.
- 2026-12-24: disepakati Swagger wajib di `/docs`, offline-first dengan SQLite ([ADR 0009](docs/adr/0009-offline-first-sinkronisasi.md)), tema gelap kaca dengan Figtree, MVVM, dan pengembangan hanya lewat dev server web.
- Produksi: web `https://growth-with-arta.pages.dev`, API `https://arta.191.222.34.92.sslip.io`. API memakai sekitar 26 MB dari batas 256 MB.
- Tempat produksi: VPS 2 vCPU / 4 GB / 20 GB yang juga menjalankan layanan lain.
- Preflight 2026-12-24: `available` 2,0 GB (minimal 500 MB), disk kosong 7,3 GB (minimal 3 GB). Lolos.

## Langkah berikutnya

Fase dan tugas lengkap: [docs/10-roadmap.md](docs/10-roadmap.md). Di tiap fase, API dikerjakan lebih dulu.

1. Kunci OpenRouter dibatasi USD 0,5 per pekan (pengelola, 2026-12-25), sekitar USD 2 per bulan. `AI_GLOBAL_MONTHLY_BUDGET_USD` bawaannya 5, jadi batas kunci tercapai lebih dulu. Sejak `v0.8.1` pengguna lalu mendapat pesan bahwa jatah AI habis. Setelan privasinya sudah benar; jangan diubah kembali ([alasannya](docs/06-ai-rag.md#setelan-privasi-openrouter)).
2. Email uji "backup gagal" dari VPS sudah sampai (2026-12-25). Pemantau dijalankan dengan alamat yang tidak ada pada 2026-12-26 dan gagal seperti seharusnya; emailnya sampai ([siapa penerimanya](docs/08-deployment.md#pemberitahuan)). Pemantau lain dan milestone berikutnya dikesampingkan pengelola 2026-12-27: jangan diusulkan sampai pengelola memintanya. Setelah instruksi, tool, atau materi berubah, ukur lagi ([caranya](docs/06-ai-rag.md#jawaban)).
3. **[P]** Pakai `v0.12.0` beberapa hari dengan catatan sungguhan: catat beberapa transaksi lewat Tanya ARTA, buat satu insight, dan cocokkan angkanya dengan Beranda. Bila gagal, lihat baris `ai call` dan `no insight` di `docker logs arta-arta-api-1`.
4. Kunci terpisah untuk `RAG_EVAL_API_KEY` dibatalkan pengelola 2026-12-25. Ukur recall@5 di laptop setiap kali mesin pencari berubah ([caranya](docs/06-ai-rag.md#evaluasi)).
5. **[P]** Masuk di web dan pastikan catatan tampil sama dengan di HP.
6. **[P]** Isi jenis kelamin di Akun, Profil dan periode, supaya sapaannya memakai "Mas" atau "Mba".
7. Pengingat jatuh tempo di Android sudah dinyatakan selesai oleh pengelola (2026-12-25).

Urutan yang disepakati 2026-12-25: F6.0 (uji jawaban), F6.1 (perbaiki yang meleset), F6.2 (persetujuan dan jatah), F6.3 (catatan lama dan pengingat), lalu M7 (catat lewat chat).

### Sisa dari F1.4

- VPS dimulai ulang 2026-12-25 01:30 WIB: semua container sehat dalam sekitar satu menit, `/health/ready` menjawab, dan backup harian sesudahnya berhasil. Pembaruan paketnya selesai dipasang 2026-12-27.
- Salinan backup terenkripsi ke Google Drive **aktif sejak 2026-12-25** ([deployment](docs/08-deployment.md#salinan-di-google-drive)), dikirim sesudah backup harian 02.30 WIB. Diperiksa: berkas contoh, penghapusan salinan lama, backup pertama lewat service, lalu salinan itu diambil dari Drive dan dibuka di komputer pengelola. Isinya sama persis dengan dump di VPS, yang lolos `restore-check.sh`. Kegagalan kirim dikabarkan lewat email sejak `v0.9.0`.
- Pembukaan pertama setelah APK dipasang melewatkan sebagian garis cakrawala, karena mesin gambar baru disiapkan (terukur di A35). Pembukaan berikutnya mulus.

## Cara melanjutkan

Dipakai bila diminta "kerjakan fase berikutnya".

1. **Fase berikutnya** adalah fase pertama di [roadmap](docs/10-roadmap.md) yang masih punya tugas `arta-api` atau `arta-app` belum tercentang. Butir "Dari pengelola" dan pemeriksaan di HP sungguhan (misalnya notifikasi F3.0) yang belum beres dilaporkan, tetapi tidak membuat fase itu diulang. Kalau butir itu menahan pekerjaan, berhenti dan jelaskan.
2. Kerjakan **satu fase**, lalu berhenti dan laporkan: apa yang sudah jalan, cara mengujinya, yang harus dilakukan pengelola, dan fase berikutnya.
3. Centang tugas hanya setelah diuji, dalam commit yang sama dengan pekerjaannya. Kalau fase berhenti di tengah, catat posisinya di file ini.
4. Sebelum commit, cek `git remote -v` dan author (`ARTA <noreply@arta.invalid>`). Commit dan push hanya bila diminta.
5. Tanyakan dulu sebelum menyentuh VPS, membuat tag atau rilis, memakai rahasia, atau menghapus apa pun.

## Mencoba di laptop

Cek dulu `http://127.0.0.1:8080/health/ready` dan `http://localhost:8081`. Kalau belum menjawab, nyalakan sesuai [README](README.md#menjalankan-lokal), lalu `go run ./cmd/migrate up`.

Untuk akun uji: daftar di aplikasi dengan email `@example.com`, buka tautannya di Mailpit (`http://127.0.0.1:8025`), lalu setujui dari akun admin lokal atau ubah `users.status` menjadi `active` di database lokal. Hapus akunnya setelah selesai.

## Isian yang dibutuhkan dari pengelola

Diisi langsung di `.env`, tidak lewat chat. Di lokal hanya `ADMIN_EMAIL` yang perlu diisi, supaya ada akun yang bisa masuk, dan `AI_API_KEY` untuk Tanya ARTA; sisanya punya nilai bawaan. Selama `AI_API_KEY` terisi, pertanyaan dari server lokal benar-benar terkirim ke OpenRouter. Sejak F5.2 server juga mengirim catatan dan ringkasan semua akun lokal yang sudah menyetujui AI, tanpa menunggu pertanyaan, jadi pakai data fiktif.

| Fase | Dari pengelola | Bisa dibuat agen |
|---|---|---|
| F1.2 (lokal) | `ADMIN_EMAIL` | |
| F1.4 (VPS) | `ADMIN_EMAIL`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_FROM` | password di `DATABASE_URL`, `JWT_ACCESS_SECRET`, `TRUSTED_PROXIES`; `WEB_BASE_URL` dan `WEB_ORIGINS` setelah alamat Pages ada |
| F5.0 (AI) | `AI_API_KEY` | |

## Kekurangan Tanya ARTA yang diketahui

Ditemukan 2026-12-28 pada API `v0.12.1`. Pengelola memutuskan tidak mengerjakannya saat itu, jadi kerjakan hanya bila diminta.

Ditemukan 2027-01-01 di `v0.13.0`, belum dikerjakan:

- Model bisa menulis bahwa usulan untuk diingat ada di bawah jawaban, padahal `propose_memory` tidak dipanggil dan kartunya tidak ada. Server bisa memastikannya seperti angka dan nama tool.
- Tagihan yang disebut dengan nama lain ("kuota" untuk tagihan yang dicatat dengan nama produknya) terhitung dua kali, juga bila nominalnya sama persis. Jawabannya menyebut kemungkinan itu, tetapi sisa yang ditulis di depan tetap memakai hitungan ganda.
- Kebutuhan lain yang sudah tercatat, misalnya langganan, mengurangi jatah makan dan bensin dari "Biaya hidup sebulan", karena semua kategori kebutuhan dihitung sebagai bagiannya. Sisanya jadi terlalu besar sebanyak itu. Ini aturan hitung, jadi perlu keputusan.
- Sisa per hari pernah disebut sebagai batas belanja harian, padahal kebutuhan hidup sudah dikurangkan.

Ditemukan 2026-12-28:

- "Coba cek lagi" sesudah jawaban bahwa ARTA tidak bisa mencari tidak memicu `search_web`, walaupun sakelarnya sudah dinyalakan. Dugaannya, model terbawa jawaban lama di percakapan yang sama. Percakapan baru berjalan benar.
- Harga rata-rata dari halaman toko bisa tercampur barang bekas, dan jawabannya tidak menyebutkan itu.
- Pertanyaan tentang pilihan lain dijawab dengan varian barang yang sama, karena yang dicari hanya barang itu.
- Perkiraan `if_as_now` pernah ditulis sebagai "paling lambat".
- Di aplikasi, lembar formulir yang ditutup sebelum disimpan membuang isinya tanpa peringatan.

## Belum diverifikasi

- SQLite aplikasi di Safari iOS.
- Kepatuhan model sungguhan pada pertanyaan di luar soal uji.
- Tulisan insight pada catatan yang beragam. Tes model sungguhan baru memakai satu kategori pengeluaran.
- Kualitas pencarian pada catatan sungguhan. Evaluasinya memakai catatan fiktif yang dibuat orang yang sama dengan mesinnya.
- Grafik harga di produksi dengan akun yang masuk. Yahoo Finance menjawab 200 dari VPS (2026-12-24).
- Pengguna yang menyetujui AI di `v0.6.0` atau aplikasi yang belum diperbarui membaca teks lama, yang belum menyebut angka periode yang dikirim tanpa diminta. Teks barunya ada di Akun, Privasi dan AI, sejak `v0.7.0`.
- Data per 15 menit emas dari sumber itu bisa berlubang (24 Des: berhenti pukul 11.45 WIB selama berjam-jam). Titik grafik berjarak sama, jadi lubangnya tidak terlihat.

## Sudah disepakati (2026-12-23)

- Pendaftaran terbuka; akun baru aktif setelah disetujui admin ([ADR 0004](docs/adr/0004-auth-dan-email.md)).
- Identitas publik adalah ARTA; tidak ada nama atau email pribadi di repo, aplikasi, atau email.
- `applicationId` Android: `app.arta.finance` (belum ada listing dengan ID itu di Play Store saat dicek).
- Basis dana darurat 7 Tangga: default pengeluaran, bisa diganti pendapatan ([ADR 0008](docs/adr/0008-tujuh-tangga.md)).
- Dana darurat dihitung setelah Rp10 juta pertama, yang dipakai tangga 1.
- Kriteria lulus tiap tangga adalah interpretasi ARTA.
- Tiga tingkat prioritas tujuan: Keamanan, Penting, Keinginan.
- Batas AI: USD 5 per bulan, tanpa jatah harian pertanyaan (diubah 2026-12-25).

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

Lainnya:

- Bila jawaban `/auth/refresh` hilang di jalan, mencoba lagi setelah 10 detik dianggap pemakaian ulang dan pengguna harus masuk lagi. Ditinjau di F2.0: dibiarkan, karena catatan yang belum terkirim tetap ada setelah masuk lagi.
- Semua akses database memakai SQL langsung lewat `database/sql`. GORM ([ADR 0003](docs/adr/0003-stack-backend.md)) belum terpakai: dompet dan kategori pun butuh penguncian dan nomor urut.

## Rahasia (tidak pernah ada di repo)

| Apa | Disimpan di |
|---|---|
| Variabel lingkungan produksi, termasuk `ADMIN_EMAIL` | `/opt/arta/.env` di VPS, `chmod 600` |
| API key OpenRouter khusus ARTA, dengan batas kredit | `.env` VPS |
| Kredensial SMTP Brevo | `.env` VPS |
| Kredensial push image | GitHub Actions (`GITHUB_TOKEN`) |
