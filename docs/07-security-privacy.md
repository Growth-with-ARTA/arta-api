# Keamanan dan privasi

Data ARTA adalah data keuangan pribadi. UU PDP (UU 27/2022) menggolongkannya sebagai data pribadi yang bersifat spesifik. Begitu orang lain mendaftar, pengelola ARTA bertindak sebagai pengendali data mereka.

## Kontrol

| Area | Aturan |
|---|---|
| Transport | HTTPS saja, HSTS |
| Password | Argon2id (awal: 19 MiB, 2 iterasi, 1 thread), minimal 10 karakter |
| Token | Access JWT 15 menit; refresh acak, disimpan sebagai hash, dirotasi, dicabut satu keluarga bila dipakai ulang. Kecuali dalam 10 detik setelah ditukar: dijawab `409` tanpa token, karena dua tab browser berbagi satu token |
| Pendaftaran | Terbuka; akun baru aktif setelah disetujui admin |
| Status akun | Diperiksa di setiap request dan pekerjaan latar, sehingga pencabutan akses langsung berlaku |
| Email | Wajib terverifikasi; halaman verifikasi meminta password |
| Admin | Email sama dengan `ADMIN_EMAIL` di server; hanya melihat nama, email, tanggal, dan status akun; akunnya tidak bisa dihapus dari aplikasi |
| Perangkat | Pengguna melihat dan mengeluarkan perangkatnya sendiri. Refresh token langsung mati; access token yang terlanjur dipegang berlaku sampai 15 menit |
| Penyalahgunaan | Batas per IP, batas harian email pendaftaran, akun belum terverifikasi dihapus setelah 7 hari |
| Otorisasi | Setiap query difilter `user_id` dari token; data orang lain dijawab 404 |
| Tebak akun | Daftar, kirim ulang, dan lupa password menjawab sama untuk email yang ada atau tidak; email dikirim di latar belakang supaya waktu jawabnya tidak membocorkan |
| Tautan email | Token di belakang `#`, sehingga tidak terkirim ke server web; disimpan sebagai hash; verifikasi 24 jam, reset 1 jam |
| Alamat email | Hanya ASCII, supaya huruf yang mirip tidak bisa menyamar sebagai `ADMIN_EMAIL` |
| Rate limit | Login, daftar, lupa password, chat, insight; alamat IP hanya dipercaya dari `TRUSTED_PROXIES`. Di database hanya ada HMAC dari IP atau email, bukan alamatnya |
| CORS | Daftar origin persis; tidak ada `*` |
| Rahasia | Hanya di `.env` server dan GitHub Actions; repo publik |
| Log | Tanpa nominal, catatan, isi chat, atau token |
| Backup | Izin file ketat; salinan di Google Drive dienkripsi sebelum keluar dari VPS, dan kunci pembukanya tidak ada di VPS |

## Hak pengguna

- **Akses dan portabilitas:** `GET /me/export`. Tes gagal bila ada tabel ber-`user_id` atau kolom `users` yang tidak ikut diekspor dan tidak disebut pengecualiannya.
- **Koreksi:** semua data bisa diubah dari aplikasi.
- **Data diri:** jenis kelamin, tempat lahir, dan tanggal lahir opsional dan bisa dikosongkan lagi. Dipakai hanya untuk sapaan dan umur di Akun; admin tidak melihatnya di aplikasi. Status keluarga, tanggungan, dan pekerjaan juga opsional, dan hanya menentukan pengali dana darurat. Tidak satu pun dari data ini dikirim ke AI; yang bisa terkirim hanya hasil hitungannya.
- **Penghapusan:** `DELETE /me` menghapus permanen transaksi, percakapan, insight, dan vektor. Salinan di backup server hilang setelah masa simpannya (14 hari); salinan di luar VPS dihapus paling lama 30 hari, dan itulah angka di kebijakan privasi. Tes memeriksa setiap tabel ber-`user_id` kosong sesudahnya.
- **Persetujuan AI:** tanpa persetujuan tidak ada data yang dikirim, termasuk untuk embedding. Bisa dicabut; antrean dibatalkan dan vektor pengguna dihapus. Percakapan dan insight yang sudah ada tetap bisa dibaca.

## AI

- Tombol mata hanya menyamarkan tampilan di perangkat. Yang dikirim ke AI dan yang ada di unduhan data tidak berubah.
- Tujuan dikirim ke AI beserta "Untuk apa" dan "Yang dipakai sekarang"; formulirnya menyebutkan itu.
- `income_note` (Penghasilan ke depan) dikirim ke AI, dan formulirnya menyebutkan itu. Status keluarga, tanggungan, dan pekerjaan tetap tidak dikirim.
- `living_cost` (Biaya hidup sebulan) dikirim ke AI sebagai bagian dari rencana alokasi. Formulir, teks persetujuan, dan kebijakan privasi di aplikasi harus menyebutkannya sebelum isian ini dirilis.
- Pencarian internet mati sampai pengguna menyalakannya. Mesin pencari hanya menerima kata kunci, tetapi bisa menyimpannya, karena `zdr` tidak berlaku di sana ([ADR 0012](adr/0012-pencarian-internet.md)). Server menolak kata kunci berisi nama pengguna, nominal lengkap, atau kata tentang uangnya, dan hanya mengizinkan satu putaran per jawaban supaya halaman yang dibaca tidak bisa menyuruh model mengirim data lewat pencarian berikutnya. Saringan ini tidak bisa menjamin model tidak pernah menulis hal pribadi lain.
- `memories` (Yang ARTA tahu tentang Anda) dikirim ke AI di setiap pertanyaan. Isinya hanya yang disimpan pengguna; kartu usulan dan layarnya menyebut bahwa AI membacanya. Nomor panjang ditolak server. Bisa diubah dan dihapus satu per satu, ikut di ekspor, dan hilang bersama akunnya.
- Keinginan di Jeda beli tidak dikirim ke AI: tool, insight, dan pencarian tidak membacanya. `TestWishesStayAwayFromAI` memeriksa semua tool.
- Hanya endpoint tanpa retensi data (`zdr`) dan `data_collection: deny`, untuk model bahasa, embedding, dan rerank. Akun OpenRouter juga harus menolak Safety Retention ([setelannya](06-ai-rag.md#setelan-privasi-openrouter)).
- Tanpa persetujuan, kunci, sisa kuota, atau sisa anggaran, tidak ada permintaan yang keluar. `TestNothingLeaves` menghitung permintaan yang sampai ke penyedia tiruan: harus nol.
- `ai_usage` dan log hanya memuat jumlah, penyedia, dan biaya, bukan isi pertanyaan. Pesan galat dari penyedia tidak dicatat, karena bisa mengulang isinya.
- Tool hanya membaca atau menyiapkan draf yang disimpan sendiri oleh pengguna, dan selalu dibatasi ke pemilik sesi, sehingga instruksi tersembunyi di catatan transaksi tidak bisa mengubah atau membocorkan data pengguna lain.

## Risiko yang diterima untuk MVP

| Risiko | Catatan |
|---|---|
| Refresh token di web tersimpan di penyimpanan browser | Rentan bila ada XSS. Tidak memuat skrip pihak ketiga; CSP ditambahkan setelah diuji dengan Flutter web |
| Salinan data di perangkat (SQLite, tanpa enkripsi tambahan) | Siapa pun yang menguasai perangkat atau profil browser bisa membacanya; dipisah per akun dan dihapus saat pengguna keluar sendiri; sesi yang berakhir sendiri tidak menghapus data lokal, supaya catatan yang belum terkirim tidak hilang. Karena itu, mengeluarkan perangkat lain atau menghapus akun tidak menghapus salinan di perangkat lain; aplikasi menyebutkannya |
| VPS tunggal | Gangguan VPS berarti ARTA mati; data dilindungi backup |
| Postgres dipakai bersama stack lain | Database dan peran terpisah |

## Wajib sebelum membagikan alamat aplikasi

- [x] Akun admin sudah terdaftar.
- [ ] Email uji sudah diperiksa: pengirim ARTA, footer tanpa data pribadi.
- [x] Halaman kebijakan privasi singkat di aplikasi, dengan kontak pengelola berupa alamat khusus ARTA (UU PDP memberi pengguna hak tahu siapa yang memegang datanya).
- [x] Uji otorisasi: pengguna A tidak bisa membaca atau mengubah data B di semua endpoint. `TestEveryRouteKeepsUsersApart` membaca daftar alamat dari router, jadi endpoint baru tanpa kasus uji membuatnya gagal.
- [x] Hapus akun dan ekspor sudah dicoba (lokal, lewat aplikasi, 2026-12-24).
- [x] Restore backup sudah dicoba sekali.

ARTA bukan nasihat keuangan atau investasi. Kalimat ini tampil di halaman Wawasan dan chat.
