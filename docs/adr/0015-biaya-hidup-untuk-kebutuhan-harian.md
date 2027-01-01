# ADR 0015: Biaya hidup hanya untuk kebutuhan harian

Status: diterima, 2027-01-01. Dirilis di `v0.13.1`. Melengkapi [ADR 0013](0013-gaji-kebutuhan-dan-batas-saran.md).

## Konteks

Isian "Biaya hidup sebulan" meminta makan, bensin, dan kebutuhan harian. Setiap pengeluaran berkelompok kebutuhan mengurangi sisanya, juga langganan dan sedekah. Uang untuk makan jadi terlihat lebih kecil dari yang masih dibutuhkan, dan sisa uangnya terlalu besar.

## Keputusan

- Biaya hidup hanya dikurangi makan, transportasi, dan belanja harian yang tercatat. Tagihan berulang dikurangi pembayarannya sendiri. Kebutuhan lain tidak mengurangi keduanya ([rumusnya](../02-domain-rules.md#perkiraan-kebutuhan)).
- Aturan ini dipakai di rencana alokasi dan `calculate_money_left`, hanya bila kebutuhan dihitung dari biaya hidup. Rata-rata periode yang dicatat penuh sudah memuat semua kebutuhan, jadi tetap dikurangi semuanya.
- Kategorinya dikenali dari namanya, seperti gaji.

## Konsekuensi

- Kategori kebutuhan dengan nama lain, misalnya "Warung", tidak mengurangi biaya hidup sampai namanya diganti.
- Kebutuhan yang sudah terjadi di luar biaya hidup dan tagihan tidak mengubah porsi keinginan di rencana satu periode. Batas yang bisa dipindahkan hari ini sudah memperhitungkannya.
