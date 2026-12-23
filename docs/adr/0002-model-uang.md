# ADR 0002: Model uang

Status: diterima, 2026-12-23

## Konteks

Uang tersebar di banyak dompet, semua dicatat manual, dan pemindahan sering dipotong admin. Draf awal meminta "saldo" tetapi hanya mengenal pemasukan dan pengeluaran. 7 Tangga juga butuh data utang.

## Keputusan

- Setiap tempat uang adalah dompet dengan peran; utang adalah dompet dengan saldo negatif.
- Empat jenis transaksi: `income`, `expense`, `transfer` (dengan `fee`), `adjustment`.
- Uang disimpan sebagai integer rupiah.
- Saldo dihitung dari transaksi, tidak disimpan.
- Satu tabel transaksi, bukan double-entry penuh.

## Konsekuensi

- Top up lalu belanja tidak terhitung dua kali.
- Utang tidak butuh modul terpisah.
- "Cocokkan saldo" membuat pengeluaran yang terlupa terlihat.
- Menghitung saldo dari transaksi cukup cepat pada skala pribadi; bila lambat, tambahkan cache saldo per bulan.

## Alternatif

Double-entry penuh (lebih kuat, tetapi berlebihan untuk satu pengguna dengan input manual); hanya pemasukan dan pengeluaran (tidak bisa menjawab di mana uang berada).
