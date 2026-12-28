# ADR 0012: Pencarian internet

Status: diterima, 2026-12-28

## Konteks

Tanya ARTA tidak bisa memeriksa harga pasar atau membandingkan barang. OpenRouter punya pencarian web, tetapi [`zdr` tidak berlaku untuknya](https://openrouter.ai/docs/guides/features/zdr): mesin pencarinya memakai aturan penyimpanan sendiri. Persetujuan AI yang sudah ada menjanjikan penyedia yang tidak menyimpan isi.

## Keputusan

- Izin terpisah, `web_search_enabled`, mati sejak awal dan ikut mati saat persetujuan AI dicabut. Tanpa izin, tool-nya tidak ditawarkan.
- Model percakapan memanggil tool kita, `search_web`. Server mengirim permintaan terpisah berisi satu instruksi tetap dan kata kuncinya, jadi catatan dan percakapan tidak ikut.
- Mesin `exa`, ditulis eksplisit. `auto` bisa memilih mesin yang belum ditinjau.
- Kata kunci diperiksa server. Satu putaran per jawaban, paling banyak dua pencarian, 20 per pengguna per hari.
- Yang dibaca adalah kutipan halaman dari hasil pencarian, bukan ringkasan model kedua. Halaman yang dipakai menjadi sumber jawaban (`kind: web`).
- Biayanya masuk anggaran bulanan yang sama.

## Alasan

Dua mesin dicoba 2026-12-28 dengan kata kunci yang sama: Exa USD 0,0071 dalam 3,5 detik dengan kutipan pendek dari toko, Parallel USD 0,0053 dalam 4,6 detik dengan kutipan panjang yang memuat banyak tautan lain. Exa dipilih karena yang masuk ke konteks lebih sedikit dan lebih relevan.

## Konsekuensi

- Satu pencarian berharga sekitar 20 kali satu jawaban biasa.
- Server tool OpenRouter masih beta, jadi bentuknya bisa berubah. Bila gagal, jawaban tetap dibuat tanpa hasilnya.
- Harga di internet bisa salah atau tentang varian lain. Jawaban menyebut sumbernya dan menyuruh memeriksa di toko.
