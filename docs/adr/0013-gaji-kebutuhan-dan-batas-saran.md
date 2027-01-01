# ADR 0013: Gaji, kebutuhan, dan batas saran

Status: diterima, 2027-01-01. Dirilis di `v0.13.0`.

## Konteks

Periode dipotong menurut tanggal. Gaji yang masuk 30 November untuk bulan Desember membuat November punya dua gaji dan Desember tidak punya. Rata-rata kebutuhan ikut memakai bulan yang baru dicatat sejak tanggal 24, sehingga kebutuhan terlihat kecil dan saran menabung terlalu besar. Sarannya juga bisa melebihi uang yang ada, dan tagihan paylater tanpa cicilan baru muncul di tangga 2.

## Keputusan

- Pemasukan boleh punya tanggal mulai dihitung, `counts_on`. Saldo dan daftar transaksi tetap memakai tanggal uang masuk; hanya angka periode yang memakai `counts_on`. Pengguna yang memilihnya, server tidak menebak.
- Gaji dikenali dari nama kategorinya, di satu tempat di server, dan dikirim sebagai `salary` di kategori.
- Perkiraan pemasukan dan kebutuhan dihitung sekali, di `internal/ledger/baseline.go`, lalu dipakai rencana alokasi, dana darurat, indikator, Jeda beli, dan Tanya ARTA.
- Pengguna bisa mengisi `living_cost`, biaya hidup sebulan tanpa tagihan berulang. Tanpa itu dan tanpa periode yang dicatat penuh, rencana tidak dibuat.
- Rencana menyertakan `now`, yaitu yang bisa dipindahkan sekarang, yang tidak pernah melebihi uang harian.
- Yang terutang di kartu, paylater, atau pinjaman online pada awal periode jatuh tempo di periode itu, sebelum cadangan Rp10 juta.

Aturan lengkapnya di [Aturan domain](../02-domain-rules.md).

## Alasan

Menggeser tanggal awal periode tidak menyelesaikan gaji yang tanggalnya berubah tiap bulan, dan mengubah tanggal transaksinya membuat saldo di hari itu salah. Tagihan diambil dari saldo awal periode supaya membayarnya tidak mengubah rencana, dan belanja baru masuk ke tagihan berikutnya.

## Konsekuensi

- Saldo harian bisa berisi uang untuk periode berikutnya. `belum_dialokasikan` berbeda dari perubahan saldo harian sebesar pemasukan yang pindah periode.
- Aplikasi `v0.12.0` tetap bisa membaca jawabannya: `basis` tidak mendapat nilai baru, dan asal kebutuhan yang lebih rinci ada di `source`.
- Kategori gaji dengan nama lain tidak dikenali sampai pengguna bisa menandainya.
- Tanggal tagihan tidak diketahui. Semua yang terutang di awal periode dianggap jatuh tempo di periode itu, kecuali pengguna punya transaksi berulang untuk cicilannya.
