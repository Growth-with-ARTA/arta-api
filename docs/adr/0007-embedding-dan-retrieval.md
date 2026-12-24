# ADR 0007: Embedding dan retrieval

Status: diterima, 2026-12-23. Model dan cara menggabungkan hasil digantikan oleh [ADR 0011](0011-pencarian-menurut-makna.md).

## Keputusan

- `baai/bge-m3`, 1024 dimensi, lewat OpenRouter.
- Hybrid search: pgvector (cosine) dan full-text Postgres, digabung dengan RRF.
- Rerank tersedia tetapi mati secara default.
- Tidak ada indeks HNSW dulu: pencarian persis, disaring per pengguna.

## Alasan embedding

| | `bge-m3` | `text-embedding-3-small` |
|---|---|---|
| Harga per 1 juta token | USD 0,01 | USD 0,02 |
| Penyedia ZDR di OpenRouter | 2 (Parasail, DeepInfra) | 1 (Azure) |
| Dimensi | 1024 | 1536, bisa dipotong |
| MIRACL rata-rata, nDCG@10 | 69,2 | 44,0 |
| MIRACL bahasa Indonesia | 56,1 | tidak ditemukan |

Angka `bge-m3` dari [makalahnya](https://arxiv.org/html/2402.03216); angka `3-small` berasal dari OpenAI yang [dikutip pihak ketiga](https://www.pinecone.io/learn/openai-embeddings-v3/). Protokolnya belum tentu sama, jadi keputusan ini diuji lagi dengan set evaluasi sendiri.

## Alasan tanpa HNSW

Benchmark di proyek sebelumnya (5.000 potongan untuk satu pengguna) menunjukkan B-tree filter lalu urut mencapai recall 1,0 dengan p50 sekitar 40 ms; HNSW tidak memperbaiki p50. Indeks vektor global juga disaring setelah pemindaian, sehingga bisa mengembalikan terlalu sedikit hasil.

**Tinjau ulang** bila satu pengguna melewati 50.000 potongan atau p95 retrieval melebihi 300 ms. Saat itu aktifkan `hnsw.iterative_scan` (pgvector 0.8 ke atas).

## Konsekuensi

Ganti model berarti indeks ulang penuh.
