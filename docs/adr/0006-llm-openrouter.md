# ADR 0006: Model bahasa dan penyedia

Status: diterima, 2026-12-23

## Keputusan

- `deepseek/deepseek-v4.1-flash-1017` lewat OpenRouter.
- Penyedia berurutan: Cohere fp8, Cloudflare, InferenceNet fp8, dengan cadangan diizinkan.
- `zdr`, `data_collection: deny`, `require_parameters`, dan `max_price`.
- Model dan urutan penyedia diatur lewat variabel lingkungan.

## Alasan

Model ini punya banyak penyedia. Tiga penyedia teratas murah, mendukung tool calling, tanpa retensi data, dan uptime 1 hari di atas 99,8% pada 2026-12-23.

## Konsekuensi

- Perilaku bisa sedikit berbeda antar penyedia; catat penyedia tiap respons.
- Harga dan uptime berubah; tinjau bulanan.

## Alternatif

Satu penyedia saja (mati bila ia mati); penyedia termurah mutlak (beberapa tanpa ZDR atau berkuantisasi rendah); snapshot `-1214` (lebih baru, belum dievaluasi).
