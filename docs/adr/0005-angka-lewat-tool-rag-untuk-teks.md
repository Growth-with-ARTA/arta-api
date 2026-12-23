# ADR 0005: Angka lewat tool, RAG untuk teks

Status: diterima, 2026-12-23

## Konteks

Pengguna ingin bertanya lewat chat dan dijawab berdasarkan data. Model bahasa sering salah menjumlahkan, dan pencarian kemiripan tidak menjamin semua transaksi terambil.

## Keputusan

- Angka dihitung backend dan diberikan ke model lewat tool calling.
- RAG hanya untuk teks: materi edukasi, catatan transaksi, ringkasan periode.
- Tool hanya membaca, `user_id` diisi server.

## Konsekuensi

- Jawaban angka bisa diuji terhadap hasil tool.
- Model tidak pernah mendapat akses database.
- Pertanyaan jenis baru mungkin butuh tool baru.

## Alternatif

Seluruh transaksi di-embed lalu dijumlahkan model (tidak akurat); text-to-SQL (risiko keamanan dan kebocoran antar pengguna).
