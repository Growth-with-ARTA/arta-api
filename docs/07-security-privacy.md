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
| Admin | Email sama dengan `ADMIN_EMAIL` di server; hanya melihat nama, email, tanggal, dan status akun |
| Penyalahgunaan | Batas per IP, batas harian email pendaftaran, akun belum terverifikasi dihapus setelah 7 hari |
| Otorisasi | Setiap query difilter `user_id` dari token; data orang lain dijawab 404 |
| Tebak akun | Daftar, kirim ulang, dan lupa password menjawab sama untuk email yang ada atau tidak; email dikirim di latar belakang supaya waktu jawabnya tidak membocorkan |
| Tautan email | Token di belakang `#`, sehingga tidak terkirim ke server web; disimpan sebagai hash; verifikasi 24 jam, reset 1 jam |
| Alamat email | Hanya ASCII, supaya huruf yang mirip tidak bisa menyamar sebagai `ADMIN_EMAIL` |
| Rate limit | Login, daftar, lupa password, chat, insight; alamat IP hanya dipercaya dari `TRUSTED_PROXIES` |
| CORS | Daftar origin persis; tidak ada `*` |
| Rahasia | Hanya di `.env` server dan GitHub Actions; repo publik |
| Log | Tanpa nominal, catatan, isi chat, atau token |
| Backup | Izin file ketat; salinan di luar VPS |

## Hak pengguna

- **Akses dan portabilitas:** `GET /me/export`.
- **Koreksi:** semua data bisa diubah dari aplikasi.
- **Penghapusan:** `DELETE /me` menghapus permanen transaksi, percakapan, insight, dan vektor. Salinan di backup hilang setelah masa retensi (14 hari).
- **Persetujuan AI:** tanpa persetujuan tidak ada data yang dikirim, termasuk untuk embedding. Bisa dicabut; antrean dibatalkan dan vektor pengguna dihapus.

## AI

- Hanya endpoint tanpa retensi data (`zdr`) dan `data_collection: deny`, untuk model bahasa, embedding, dan rerank.
- Tool hanya membaca dan selalu dibatasi ke pemilik sesi, sehingga instruksi tersembunyi di catatan transaksi tidak bisa mengubah atau membocorkan data pengguna lain.

## Risiko yang diterima untuk MVP

| Risiko | Catatan |
|---|---|
| Refresh token di web tersimpan di penyimpanan browser | Rentan bila ada XSS. Tidak memuat skrip pihak ketiga; CSP ditambahkan setelah diuji dengan Flutter web |
| Salinan data di perangkat (SQLite, tanpa enkripsi tambahan) | Siapa pun yang menguasai perangkat atau profil browser bisa membacanya; dipisah per akun dan dihapus saat pengguna keluar sendiri; sesi yang berakhir sendiri tidak menghapus data lokal, supaya catatan yang belum terkirim tidak hilang |
| VPS tunggal | Gangguan VPS berarti ARTA mati; data dilindungi backup |
| Postgres dipakai bersama stack lain | Database dan peran terpisah |

## Wajib sebelum membagikan alamat aplikasi

- [ ] Akun admin sudah terdaftar.
- [ ] Email uji sudah diperiksa: pengirim ARTA, footer tanpa data pribadi.
- [ ] Halaman kebijakan privasi singkat di aplikasi, dengan kontak pengelola berupa alamat khusus ARTA (UU PDP memberi pengguna hak tahu siapa yang memegang datanya).
- [ ] Uji otorisasi: pengguna A tidak bisa membaca atau mengubah data B di semua endpoint.
- [ ] Hapus akun dan ekspor sudah dicoba.
- [ ] Restore backup sudah dicoba sekali.

ARTA bukan nasihat keuangan atau investasi. Kalimat ini tampil di halaman Wawasan dan chat.
