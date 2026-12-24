# ADR 0010: Hapus dan kembalikan lewat `PATCH`

Status: diterima, 2026-12-24. Mengubah cara menghapus di [ADR 0009](0009-offline-first-sinkronisasi.md).

## Konteks

ADR 0009 merencanakan `DELETE` dan `/restore` untuk transaksi. Aplikasi menyimpan setiap perubahan di antrean sebagai "kolom yang berubah" dan `version` yang dilihat pengguna. Dua endpoint tambahan berarti dua jenis antrean baru, masing-masing dengan aturan kirim ulang dan konfliknya sendiri.

## Keputusan

Menghapus adalah `PATCH` dengan `deleted: true`, dan mengurungkannya `deleted: false`, sama seperti `archived` pada dompet dan kategori. Barisnya tetap ada dengan `deleted_at` dan tetap dikirim lewat `/sync`.

## Konsekuensi

- Antrean, kirim ulang, dan konflik memakai satu aturan untuk semua perubahan.
- `GET /transactions` tidak memuat yang dihapus; `GET /transactions/{id}` tetap menjawab dengan `deleted: true`.
- Data baru yang bisa dihapus mengikuti pola ini. `DELETE` tetap dipakai untuk yang tidak disinkronkan, misalnya sesi.
