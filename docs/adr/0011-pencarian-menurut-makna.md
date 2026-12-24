# ADR 0011: Pencarian menurut makna catatan

Status: diterima, 2026-12-24. Menggantikan pilihan model dan cara menggabungkan hasil di [ADR 0007](0007-embedding-dan-retrieval.md). Pencarian persis tanpa HNSW tetap berlaku.

## Konteks

Set evaluasi pertama (30 pertanyaan) lolos semua, jadi tidak bisa membedakan mesin yang baik dan yang kurang. Set yang lebih sulit menambahkan 180 hari kebiasaan (kopi, ojek, minimarket), salah ketik, pertanyaan "terakhir", dan pertanyaan bertanggal. Di situ mesin lama gagal dengan pola yang jelas: catatan kembar memenuhi kelima tempat, dan tanggal tidak berpengaruh.

## Keputusan

- Vektor dibuat dari **makna** catatan saja: jenis, kategori, tempat, dan isi catatannya. Tanggal, jumlah, dan dompet tidak ikut. Kebiasaan yang sama dikirim ke penyedia satu kali dan memakai satu vektor.
- Catatan bermakna sama menempati satu tempat di hasil, diwakili yang paling cocok lalu yang terbaru, dengan berapa kali ia dicatat.
- Tanggal disaring di SQL lewat `from` dan `to` pada tool, bukan ditebak dari vektor.
- Tiga peringkat digabung dengan RRF: makna, kata, dan ejaan (`pg_trgm`). Catatan dan ringkasan periode diperingkat terpisah.
- Bila penyedia embedding gagal atau lewat 5 detik, kata dan ejaan tetap mencari.
- Model embedding `qwen/qwen3-embedding-8b`, dipotong ke 1024 dimensi, dengan instruksi di depan pertanyaan.
- Tanpa rerank.

## Alasan

Model dan rerank dibandingkan 2026-12-24 pada 58 pertanyaan yang sama, hanya dengan vektor makna (tanpa kata, ejaan, dan tanggal):

| | recall@5 | MRR |
|---|---|---|
| `baai/bge-m3` | 54/58 | 0,87 |
| `qwen/qwen3-embedding-4b` | 57/58 | 0,88 |
| `qwen/qwen3-embedding-8b` | 58/58 | 0,93 |
| `bge-m3` lalu `cohere/rerank-5-fast` | 54/58 | 0,85 |
| `bge-m3` lalu `cohere/rerank-5-pro` | 58/58 | 0,94 |
| `bge-m3` lalu `nvidia/nemotron-3.5-rerank-8b` | 58/58 | 0,95 |

Rerank menambah sekitar 0,9 detik dan satu pengiriman data per pencarian, untuk hasil yang hampir sama dengan mengganti model. Harga `qwen3-embedding-8b` USD 0,01 per 1 juta token, sama dengan `bge-m3`, dengan tiga penyedia ZDR di OpenRouter.

Hasil seluruh mesin ada di [06-ai-rag.md](../06-ai-rag.md#evaluasi).

## Konsekuensi

- Mengubah jumlah atau tanggal sebuah catatan tidak memanggil penyedia. Mengubah tempat atau isinya memanggil sekali.
- Pencarian yang tidak punya jawaban tetap bisa mengembalikan potongan yang mirip. Nilai kemiripannya tidak terpisah bersih dari yang benar, jadi ambangnya longgar (jarak 0,7) dan model yang memutuskan "tidak ada".
- Mengurutkan 5.000 catatan yang semuanya berbeda memakan sekitar 250 ms di laptop. Batas tinjau ulang ADR 0007 (p95 300 ms) tetap berlaku.
