# Kontrak API

Kontrak resmi adalah `internal/apidocs/openapi.yaml`, ditanam ke binary dan disajikan dengan **Swagger UI di `/docs`** (lokal: `http://127.0.0.1:8080/docs`). Dokumen ini rancangan untuk endpoint yang belum dibuat.

## Swagger wajib

- Setiap endpoint ada di `openapi.yaml`, diubah di commit yang sama dengan kodenya.
- Tiap operasi punya `tags`, `summary`, skema permintaan dan respons dengan contoh data fiktif, kebutuhan `Authorization`, dan daftar kode error.
- Endpoint belum selesai bila belum bisa dibaca dan dicoba dari `/docs`.
- CI `contract` memeriksa file itu dengan lint.

- Basis: `https://arta.191.222.34.92.sslip.io/api/v1`
- Dokumentasi: `https://arta.191.222.34.92.sslip.io/docs`

## Konvensi

- JSON, `snake_case`. Uang integer rupiah. Waktu RFC 3339, tanggal `YYYY-MM-DD`.
- Auth: `Authorization: Bearer <access_token>`. Tidak ada cookie.
- Periode: parameter `on=YYYY-MM-DD` berarti periode yang memuat tanggal itu (default hari ini). Respons menyertakan `period: {start, end}`.
- Daftar panjang memakai `cursor` dan `limit`.
- Error: `{"error": {"code": "validation_failed", "message": "...", "fields": {"amount": "..."}}}`.
- Data milik pengguna lain dijawab `404`, bukan `403`.

## Sinkronisasi

Untuk aplikasi offline-first ([ADR 0009](adr/0009-offline-first-sinkronisasi.md)).

| Metode | Path | Keterangan |
|---|---|---|
| GET | `/sync?cursor=&limit=` | `me`, lalu baris yang berubah sejak cursor (`accounts`, `categories`, `transactions`), `cursor` baru, `has_more`, dan `reset` |

`POST` menerima `id` dari klien. `PATCH` membawa `version`; bila basi, jawabannya `409 conflict` dengan data terbaru. Kecuali data server sudah sama dengan perubahan yang dikirim (kirim ulang setelah respons hilang): jawabannya berhasil. Aturan yang sama berlaku untuk `POST` dengan `id` yang sudah ada.

`409` membawa data terbaru di `current`. `reset: true` berarti cursor klien lebih maju daripada server (misalnya setelah pemulihan backup): buang salinan lokal dan pakai isi jawaban ini.

## Auth dan profil

| Metode | Path | Keterangan |
|---|---|---|
| POST | `/auth/register` | `email`, `password`, `display_name`; jawaban sama, email ada atau tidak |
| POST | `/auth/verify-email` | `token`, `password`; bila akun masuk antrean, admin diberi tahu lewat email (juga setelah `reset-password`) |
| POST | `/auth/resend-verification` | `email`; jawaban sama, email ada atau tidak |
| POST | `/auth/login` | token hanya untuk akun `active`; selain itu `email_unverified`, `account_pending`, atau `account_rejected`, dan hanya bila password benar |
| POST | `/auth/refresh` | refresh token dirotasi; `409 refresh_conflict` bila baru saja ditukar tab lain |
| POST | `/auth/logout` | `refresh_token` |
| POST | `/auth/forgot-password`, `/auth/reset-password` | jawaban sama, email ada atau tidak |
| GET, DELETE | `/auth/sessions`, `/auth/sessions/{id}` | perangkat yang sedang masuk (`current` menandai pengirimnya), dan mengeluarkan salah satunya |
| GET, PATCH | `/me` | `id`, `email`, `display_name`, `is_admin`, `period_start_day`, `period`, `marital_status`, `has_children`, `plans_children`, `supports_others`, `employment`, `income_note`, `living_cost`, `emergency_basis`, `emergency_multiplier`, `gender`, `birth_place`, `birth_date`, `age`, `ai_enabled`, `web_search_enabled`. PATCH menerima semuanya kecuali `id`, `email`, `is_admin`, `period`, `age`, `ai_enabled`, dan `web_search_enabled`, tanpa `version`, jadi hanya saat online. `emergency_multiplier` 0 berarti mengikuti status keluarga; `living_cost` 0 menghapusnya; teks kosong menghapus `income_note`, `gender`, `birth_place`, atau `birth_date` |
| PUT | `/me/ai-consent` | `{"enabled": true, "web_search": false}`; `web_search` boleh tidak dikirim dan selalu mati bila `enabled` false; jawabannya sama dengan `GET /me`. `false` juga menghapus indeks pencarian pengguna beserta antreannya |
| GET | `/me/export` | seluruh data dalam satu JSON, termasuk yang diarsipkan dan dihapus; tanpa password, sesi, dan tautan email. Termasuk sitasi pesan dan isi indeks pencarian (`rag_chunks`, tanpa vektornya) |
| DELETE | `/me` | `password`; salah dijawab `422`, bukan `401`, supaya aplikasi tidak memperbarui sesi lalu mengulang. Akun admin ditolak (`409 admin_account`) |

## Admin

Hanya untuk akun admin; selain itu `404`. Respons hanya berisi `id`, `display_name`, `email`, `status`, `created_at`, `decided_at`. Akun admin tidak muncul di daftar dan tidak bisa diubah (`409 admin_account`). Mengulang keputusan yang sama tidak mengubah apa pun.

| Metode | Path | Keterangan |
|---|---|---|
| GET | `/admin/registrations?status=pending` | antrean; `active` dan `rejected` juga bisa dilihat |
| POST | `/admin/registrations/{id}/approve` | mengaktifkan (juga yang pernah ditolak) dan mengirim email ke pengguna |
| POST | `/admin/registrations/{id}/reject` | menolak, atau mencabut akses akun aktif dan mematikan sesinya |

## Uang

| Metode | Path |
|---|---|
| GET, POST | `/accounts` |
| GET, PATCH | `/accounts/{id}` |
| POST | `/accounts/{id}/reconcile` |
| GET, POST | `/categories` |
| GET, PATCH | `/categories/{id}` |
| GET, POST | `/transactions` (filter `from`, `to`, `type`, `category_id`, `account_id`, `q`) |
| GET, PATCH | `/transactions/{id}` |

Mengarsipkan dompet atau kategori lewat `PATCH` dengan `archived`; menghapus dan mengembalikan transaksi lewat `PATCH` dengan `deleted` ([ADR 0010](adr/0010-hapus-lewat-patch.md)). Dengan begitu semuanya ikut aturan `version` yang sama. Jenis transaksi tidak bisa diubah, dan `adjustment` hanya bisa diubah catatannya.

Daftar transaksi urut dari yang terbaru. Lanjutkan dengan `cursor` dari `next_cursor`. `from` dan `to` adalah tanggal dalam zona waktu pengguna, keduanya ikut terhitung. `occurred_at` disimpan sampai detik dan dijawab dalam UTC.

Transfer dengan admin:

```http
POST /api/v1/transactions
{
  "id": "7f1c2a9e-...",
  "type": "transfer",
  "account_id": "<bri>",
  "to_account_id": "<gopay>",
  "amount": 100000,
  "fee": 1000,
  "occurred_at": "2026-12-23T09:15:00+07:00",
  "note": "isi saldo"
}
```

Cocokkan saldo, pertama hanya melihat selisihnya:

```http
POST /api/v1/accounts/{id}/reconcile
{ "actual_balance": 245000 }

200
{ "recorded_balance": 260000, "actual_balance": 245000, "difference": -15000, "reconciled_at": null, "adjustment_id": null }
```

Lalu menyimpannya, dengan `id` baru dan saldo tercatat yang dilihat pengguna:

```http
POST /api/v1/accounts/{id}/reconcile
{ "id": "7f1c2a9e-...", "actual_balance": 245000, "recorded_balance": 260000 }

201
{ "recorded_balance": 260000, "actual_balance": 245000, "difference": -15000, "reconciled_at": "2026-12-23T12:00:00Z", "adjustment_id": "..." }
```

Bila saldo tercatat berubah di antara keduanya, jawabannya `409` dengan dompet terbaru di `current`. Kirim ulang dengan `id` yang sama tidak menyesuaikan dua kali.

## Rencana

| Metode | Path |
|---|---|
| GET, POST | `/recurring` |
| GET, PATCH | `/recurring/{id}` (hapus lewat `deleted`) |
| GET | `/recurring/due` |
| GET | `/recurring/calendar` dengan `from` dan `to`: jatuh tempo per tanggal, paling panjang 62 hari |
| POST | `/recurring/{id}/confirm` dengan `id` transaksi baru, `due` yang dilihat pengguna, dan `amount` bila berbeda |
| POST | `/recurring/{id}/skip` dengan `due` |
| GET, POST | `/budgets` (GET menyertakan realisasi, sisa, dan status) |
| GET, PATCH | `/budgets/{id}` |
| GET, POST | `/wishes` ([jeda beli](02-domain-rules.md#jeda-beli); GET mendahulukan yang masih menunggu) |
| GET, PATCH | `/wishes/{id}` |
| GET, POST | `/goals` (GET menyertakan progres dan estimasi, tanpa yang diarsipkan) |
| GET, PATCH | `/goals/{id}` |
| POST | `/goal-entries` |
| GET, PATCH | `/goal-entries/{id}` |
| PUT | `/goals/order` |

`confirm` dan `skip` hanya menyelesaikan `due` yang masih menjadi `next_due`. Bila perangkat lain lebih dulu, `confirm` menjawab `409` dengan aturan terbaru di `current`, jadi satu jatuh tempo tidak tercatat dua kali. Kirim ulang dengan `id` yang sama menjawab `200` dengan transaksi yang sudah ada.

## Ringkasan dan analisis

| Metode | Path | Isi |
|---|---|---|
| GET | `/overview` | total uang, total utang, posisi bersih, ringkasan periode, belum tercatat, anggaran, tujuan dalam urutan tampil, asal target dana darurat, keinginan yang ditunda, perhatian, dan `market` (harga pasar, null bila belum ada). Saldo per dompet ada di `/accounts` dan `/sync` |
| GET | `/market/history` | [harga](02-domain-rules.md#harga-pasar) `asset` (`usd`, `gold`, `btc`) selama `range` (`1d`, `1w`, `1m`, `1y`, `5y`): titik harga, `change`, `change_percent`, `low`, `high`. `503 market_unavailable` bila sumbernya belum pernah menjawab |
| GET | `/analysis/health` | [empat indikator](02-domain-rules.md#indikator-kesehatan); yang belum bisa dihitung bernilai null |
| GET | `/analysis/benchmark` | [50/30/20](02-domain-rules.md#503020): aktual, pembanding, rincian kebutuhan dan keinginan, serta periode sebelumnya (null bila tanpa catatan) |
| GET | `/analysis/spending` | [ke mana uang pergi](02-domain-rules.md#ke-mana-uang-pergi): `periods` berisi periode berjalan, lalu periode sebelumnya bila ada catatan di sana. Tiap periode punya rincian dengan jumlah kali, pengeluaran kecil yang sering, dan belum tercatat |
| GET | `/analysis/allocation` | [rencana alokasi](02-domain-rules.md#rencana-alokasi-adaptif) satu periode dengan alasan tiap baris (`reason`), ringkasan periode berjalan, dan yang bisa dipindahkan sekarang (`plan.now`); `plan` bernilai null bila belum bisa dihitung |
| GET | `/analysis/ladder` | status [7 Tangga](02-domain-rules.md#7-tangga-ternak-uang), dengan asal target dana darurat dan atribusi |
| POST | `/analysis/compounding` | [simulasi](02-domain-rules.md#compounding), tidak disimpan: `initial`, `monthly`, `return_percent`, `years`, `inflation_percent`. Yang tidak dikirim memakai bawaannya; `scenario` menyebut angka yang dipakai dan `rows` berisi satu baris per tahun |

Contoh respons `/analysis/ladder` (dipotong):

```json
{
  "current_step": 3,
  "steps": [
    {"number": 1, "applicable": true, "met": true,
     "progress": {"value": 14500000, "target": 10000000, "percent": 145}},
    {"number": 3, "applicable": true, "met": false,
     "progress": {"value": 4500000, "target": 12000000, "percent": 37}},
    {"number": 5, "applicable": true, "met": null, "progress": null},
    {"number": 6, "applicable": false, "met": null, "progress": null},
    {"number": 7, "applicable": true, "met": false, "progress": null}
  ],
  "emergency": {"multiplier": 3, "basis": "expense", "average": 4000000, "periods": 3},
  "attribution": "Ternak Uang (Timothy Ronald, Kalimasada)"
}
```

`met: null` pada tangga yang berlaku berarti belum bisa dinilai. `progress` dalam rupiah dengan persen dibulatkan ke bawah; untuk utang (tangga 2 dan 6) `value` adalah sisanya, `target` 0, dan `percent` null.

## Insight dan chat

| Metode | Path | Keterangan |
|---|---|---|
| GET, POST | `/insights` | GET `kind` (`week`, `month`, `year`, `custom`; bawaannya `month`): [rentang](02-domain-rules.md#rentang-insight) yang sudah berakhir beserta insight-nya, atau untuk `custom` yang pernah dibuat. POST `kind` dan `period_start`, ditambah `period_end` untuk `custom`, membuat satu (201); yang masih cocok dijawab apa adanya (200) tanpa memakai jatah |
| GET | `/insights/{id}` | `outdated: true` bila angka periode itu atau pembandingnya berubah |
| GET | `/conversations` | yang terakhir dipakai lebih dulu |
| PATCH | `/conversations/{id}` | mengganti `title`, 1 sampai 60 karakter; urutan daftarnya tidak berubah |
| DELETE | `/conversations/{id}` | menghapus permanen beserta pesannya |
| GET, POST | `/conversations/{id}/messages` | POST `{id, content}` menjawab secara streaming. `drafts` dan `memories` bernilai true bila aplikasi bisa menampilkan draf dan usulan ingatan |
| GET, POST | `/memories` | hal yang disetujui pengguna untuk diingat Tanya ARTA. POST `{id, content}`; `id` dari usulan, dan mengirimnya lagi tidak menggandakan. Lebih dari 30 dijawab 409 `memories_full` |
| PATCH, DELETE | `/memories/{id}` | mengganti `content`, atau menghapusnya permanen |

Tidak ada `POST /conversations`: klien membuat UUID percakapan, dan pertanyaan pertama membuatnya. Mengirim pertanyaan dengan `id` yang sama lagi tidak menggandakannya. Membaca, mengganti nama, dan menghapus tidak butuh persetujuan AI, begitu juga semua alamat `/memories`.

Streaming memakai Server-Sent Events:

```text
event: tool
data: {"name": "get_spending_by_category"}

event: token
data: {"text": "Bulan ini "}

event: done
data: {"message": {"id": "...", "role": "assistant", "content": "...", "tools": ["get_spending_by_category"], "citations": [], "drafts": [], "memories": [], "cut": false, "created_at": "..."}}

event: error
data: {"code": "ai_failed", "message": "..."}
```

Sesudah `tool`, klien membuang teks `token` yang sudah tampil: itu bukan jawabannya. Aliran yang berakhir tanpa `done` atau `error` berarti terputus. Kuota habis dan penolakan lain sebelum pertanyaan tersimpan dijawab JSON dengan statusnya, bukan aliran.

Sitasi ada di `message.citations`: `n` (nomor yang tertulis `[n]` di teks), `kind` (`knowledge`, `note`, `period_summary`), `source_id`, `title`, dan `text`. Teks di `done` yang berlaku: nomor yang tidak merujuk sumber mana pun sudah dibuang, jadi teksnya bisa berbeda dari gabungan `token`.

Kode galat AI, sama untuk semua fitur yang memakai model:

| Kode | Status | Artinya |
|---|---|---|
| `ai_unavailable` | 503 | `AI_API_KEY` belum diisi |
| `ai_consent_required` | 403 | pengguna belum menyetujui AI, atau sudah mencabutnya |
| `quota_exceeded` | 429 | jatah pengguna hari ini habis; `Retry-After` sampai tengah malam di zona waktunya |
| `ai_budget_spent` | 503 | anggaran bulan ini, atau kredit kunci OpenRouter, habis untuk semua pengguna; `message` membedakannya |
| `ai_failed` | 502 | penyedia gagal menjawab |

## Lainnya

Tanpa awalan `/api/v1`: `GET /health/live`, `GET /health/ready` (cek database), `GET /docs`, `GET /docs/openapi.yaml`.

## Pembatasan

| Endpoint | Batas awal |
|---|---|
| login, hapus akun | bersama-sama 30 per 15 menit per IP dan 10 per 15 menit per email |
| verify-email, reset-password | berbagi batas per IP dengan login; verify-email juga 10 per 15 menit per akun |
| register, resend-verification, forgot-password | bersama-sama 20 per jam per IP dan 5 per jam per email |
| email verifikasi | 30 per 24 jam untuk semua pendaftar (`REGISTRATION_EMAILS_PER_DAY`) |
| insight manual | 3 per pengguna per hari |

Yang melewati batas dijawab `429` dengan `Retry-After`. Batas per IP dan per email dihitung di database, bersama untuk semua salinan API. IPv6 dihitung per /64.
