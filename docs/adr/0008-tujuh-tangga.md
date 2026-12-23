# ADR 0008: 7 Tangga Ternak Uang

Status: diterima, 2026-12-23. Basis dana darurat bisa diubah di pengaturan.

## Konteks

ARTA membantu pengguna memahami dan menerapkan 7 Tangga karya Ternak Uang (Timothy Ronald dan Kalimasada). Sumber menyebut nama tangga, tetapi jarang menyebut kriteria lulus. Untuk dana darurat, slide resmi menulis "3 sampai 6 kali total pendapatan", sedangkan artikel rujukan menulis 3 sampai 6 bulan pengeluaran.

## Keputusan

- Pakai nama dan urutan tangga dari sumber, dengan atribusi dan tanpa klaim afiliasi.
- Kriteria lulus ditetapkan ARTA ([aturan domain](../02-domain-rules.md#7-tangga-ternak-uang)).
- Basis dana darurat default **pengeluaran**, bisa diganti **pendapatan** di pengaturan.
- Tangga saat ini dihitung ulang dari data, bisa turun.

## Alasan

Basis pengeluaran sama dengan indikator "bertahan berapa bulan". Indikator, tujuan dana darurat, dan tangga 3 memakai `darurat_dihitung` yang sama, sehingga ketiga layar tidak bertentangan. Pengguna yang ingin mengikuti slide apa adanya tinggal mengganti basis.

## Konsekuensi

- Perlu data utang, status keluarga, dan peran dompet.
- Bila ARTA kelak dipakai publik atau komersial, minta izin pemilik kerangka.
