# ADR 0009: Sinkronisasi untuk aplikasi offline-first

Status: diterima, 2026-12-24. Dibangun di F2.0 untuk dompet dan kategori, dan di F2.1 untuk transaksi. Cara menghapus diubah oleh [ADR 0010](0010-hapus-lewat-patch.md).

## Konteks

Aplikasi harus bisa dibuka dan mencatat tanpa koneksi ([ADR 0005 aplikasi](https://github.com/Growth-with-ARTA/arta-app/blob/main/docs/adr/0005-offline-first-sqlite.md)). Server tetap sumber kebenaran dan satu-satunya yang menghitung.

## Keputusan

- **ID dari klien.** Semua data yang bisa dibuat pengguna (dompet, kategori, transaksi, dan seterusnya) memakai UUID buatan aplikasi. `POST` dengan ID yang sama tidak menggandakan.
- **Versi.** Setiap tabel yang disinkronkan punya `version`, `updated_at`, dan, bila bisa dihapus, `deleted_at` sebagai penanda hapus.
- **Menarik perubahan.** `GET /sync?cursor=` mengembalikan baris yang berubah sejak cursor, termasuk yang dihapus, beserta cursor baru. Cursor adalah nomor urut perubahan dari server, bukan jam perangkat. Penulisan per pengguna diserialkan agar nomor tidak terlewat.
- **Konflik.** `PATCH` dan `DELETE` mengirim `version` yang dilihat klien. Bila server sudah berubah, jawabannya `409` dengan data terbaru, dan pengguna memilih. Menghapus yang sudah terhapus dianggap berhasil. Tidak ada "tulisan terakhir menang" untuk data uang.
- **Kirim ulang setelah respons hilang.** Bila `version` basi tetapi data server sudah sama dengan perubahan yang dikirim, jawabannya berhasil, bukan `409`.
- **Server mundur.** Bila cursor klien lebih maju daripada server (database dipulihkan dari backup), jawabannya `reset: true` dan klien mengambil ulang semuanya.
- **Tetap wajib online:** daftar, masuk, mengubah profil dan periode (tidak punya `version`), persetujuan admin, ekspor, hapus akun, cocokkan saldo (selisihnya dihitung server), konfirmasi dan lewati transaksi berulang (tanggal berikutnya dihitung server; ditambahkan di F3.0), chat, dan insight.

## Konsekuensi

- Migrasi sejak F2.0 harus membawa kolom sinkron, dan `/sync` masuk `openapi.yaml`.
- Saldo dan analisis dihitung server, jadi tanpa koneksi angkanya berasal dari sinkron terakhir.
