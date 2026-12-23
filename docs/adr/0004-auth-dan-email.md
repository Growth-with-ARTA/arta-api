# ADR 0004: Auth, persetujuan pendaftaran, dan email

Status: diterima, 2026-12-23

## Konteks

Siapa saja boleh mendaftar, tetapi akun baru harus disetujui admin, karena biaya AI ditanggung pengelola. Pengguna iOS memakai web lewat Safari. Web ada di `*.pages.dev` dan API di `*.sslip.io`, sehingga keduanya berbeda situs.

## Keputusan

- Email dan password (Argon2id). Verifikasi email wajib, dan halaman verifikasi meminta password. Orang yang mendaftarkan alamat milik orang lain jadi tidak bisa mengaktifkannya.
- Reset password juga menandai email terverifikasi dan mencabut semua sesi.
- Alur akun: daftar → verifikasi email → `pending` → disetujui admin → `active`. Tidak ada token sebelum `active`.
- Admin mendapat email saat ada pendaftaran terverifikasi; pengguna mendapat email saat disetujui.
- Admin adalah akun terverifikasi yang emailnya sama dengan `ADMIN_EMAIL` di `.env` server. Akun itu aktif tanpa persetujuan. Alamatnya tidak pernah ditulis di repo.
- Access token JWT 15 menit dan refresh token yang dirotasi, lewat header dan body. Tidak memakai cookie.
- Email dikirim lewat SMTP Brevo, dari alamat khusus ARTA.

## Konsekuensi

- Login berjalan di Safari, yang memblokir cookie lintas situs.
- Di web, refresh token tersimpan di penyimpanan browser; XSS menjadi ancaman utama.
- Akun admin didaftarkan segera setelah deploy pertama.
- Pendaftaran terbuka bisa dipakai membanjiri email verifikasi, jadi dibatasi per IP dan per hari.
- Menu persetujuan dibutuhkan sejak F1.3; tanpanya tidak ada orang lain yang bisa masuk.

## Alternatif

Kode undangan (ditolak: pendaftaran ingin bebas); terbuka tanpa persetujuan (biaya AI tidak terkendali); kolom peran di database (berguna bila admin lebih dari satu, belum dibutuhkan); cookie HttpOnly (butuh web dan API satu situs); login Google (bisa ditambahkan nanti).
