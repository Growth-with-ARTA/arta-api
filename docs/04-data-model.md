# Model data

PostgreSQL 17 dengan ekstensi `citext` dan `vector`. Semua tabel data pengguna punya `user_id`. Nilai uang `BIGINT` rupiah. Waktu `timestamptz` (UTC).

## Relasi

```mermaid
erDiagram
  users ||--o{ accounts : memiliki
  users ||--o{ categories : memiliki
  users ||--o{ transactions : mencatat
  accounts ||--o{ transactions : asal
  accounts |o--o{ transactions : tujuan_transfer
  accounts ||--o{ reconciliations : dicocokkan
  categories |o--o{ transactions : mengelompokkan
  users ||--o{ recurring : memiliki
  users ||--o{ budgets : memiliki
  categories |o--o{ budgets : dibatasi
  users ||--o{ wishes : memiliki
  users ||--o{ goals : memiliki
  goals ||--o{ goal_entries : terisi
  transactions |o--o{ goal_entries : memicu
  users ||--o{ conversations : memiliki
  conversations ||--o{ messages : berisi
  users ||--o{ memories : menyetujui
  users ||--o{ insights : menerima
  users ||--o{ rag_chunks : memiliki
```

## Sinkronisasi

Tabel data yang disimpan juga di perangkat (`accounts`, `categories`, `transactions`, dan yang menyusul) punya `version int`, `updated_at`, `change_seq bigint` (nomor urut untuk `/sync`), dan `deleted_at` bila barisnya bisa dihapus ([ADR 0009](adr/0009-offline-first-sinkronisasi.md)).

- Kuncinya `(user_id, id)`, karena `id` dibuat aplikasi: `id` yang kebetulan sama milik pengguna lain tidak bertabrakan dan tidak ketahuan.
- `users.change_seq` menyimpan nomor terakhir. Mengambil nomor mengunci baris pengguna itu, jadi tulisan satu pengguna bergantian dan tidak ada nomor yang terlewat.
- `version` hanya naik bila pengguna mengubah barisnya. Saldo yang berubah karena transaksi atau pencocokan memperbarui `change_seq` saja, supaya tidak menjadi konflik palsu.

## Akun dan sesi

| Tabel | Kolom penting |
|---|---|
| `users` | `id uuid`, `email citext unique`, `password_hash`, `display_name`, `email_verified_at`, `status` (`pending`, `active`, `rejected`), `decided_at`, `timezone` (default `Asia/Jakarta`), `period_start_day` (1 sampai 28), `change_seq`, `marital_status` (`single`, `married`, null), `has_children`, `plans_children`, `emergency_basis` (`expense`, `income`), `emergency_multiplier` (3 sampai 6), `supports_others`, `employment` (`employee`, `contract`, `freelance`, `business`, `student`, `none`, null; keduanya opsional, migrasi 21), `gender` (`male`, `female`, null), `birth_place`, `birth_date` (ketiganya opsional, migrasi 9), `ai_enabled`, `ai_consent_at`, `income_note` (paling banyak 300 karakter) dan `web_search_enabled` (migrasi 24), `living_cost` (rupiah per periode, opsional, migrasi 25) |
| `refresh_tokens` | `user_id`, `family_id`, `token_hash`, `user_agent`, `created_at`, `expires_at`, `revoked_at` |
| `email_tokens` | `user_id`, `purpose` (`verify`, `reset`), `token_hash`, `created_at`, `expires_at`, `used_at` |

Umur tidak disimpan; server menghitungnya dari `birth_date`. `emergency_multiplier` kosong berarti memakai default menurut keluarga, tanggungan, dan pekerjaan ([aturan domain](02-domain-rules.md)). Token yang sudah dicabut tetap disimpan sampai kedaluwarsa, karena dari situ pemakaian ulang ketahuan. Jumlah baris `verify` dalam 24 jam terakhir menjadi hitungan batas email pendaftaran.

Antrean persetujuan adalah akun dengan `email_verified_at` terisi dan `status = pending`. Admin ditentukan dari `ADMIN_EMAIL`, bukan dari kolom.

## Uang

### `accounts`

| Kolom | Tipe | Keterangan |
|---|---|---|
| `id` | uuid | |
| `user_id` | uuid | |
| `name` | text | |
| `kind` | text | `bank`, `ewallet`, `emoney`, `cash`, `investment`, `debt` |
| `role` | text | `daily`, `buffer`, `emergency`, `goal`, `investment`, `debt` |
| `debt_type` | text null | `credit_card`, `paylater`, `online_loan`, `installment`, `loan`, `mortgage` |
| `counts_as_need` | bool | hanya utang |
| `paid_in_full` | bool | hanya kartu kredit dan paylater |
| `opening_balance` | bigint | negatif untuk utang |
| `opening_date` | date | |
| `sort_order` | int | urutan dibuat |
| `archived_at` | timestamptz null | dompet tidak dihapus bila punya transaksi |

### `categories`

`id`, `user_id`, `name`, `type` (`income`, `expense`), `bucket` (`needs`, `wants`, null untuk pemasukan), `sort_order`, `archived_at`. Unik per `(user_id, type, lower(name))` untuk yang belum diarsipkan. Kategori bawaan dibuat pada permintaan pertama akun yang belum punya kategori sama sekali, jadi akun lama juga mendapatkannya.

### `transactions`

| Kolom | Tipe | Keterangan |
|---|---|---|
| `id` | uuid | dibuat klien, menjadi kunci idempotensi |
| `user_id` | uuid | |
| `type` | text | `income`, `expense`, `transfer`, `adjustment` |
| `account_id` | uuid | dompet asal (atau satu-satunya) |
| `to_account_id` | uuid null | hanya transfer |
| `amount` | bigint | positif; `adjustment` boleh negatif, tidak boleh 0 |
| `fee` | bigint | default 0, tidak negatif |
| `category_id` | uuid null | wajib untuk income dan expense |
| `occurred_at` | timestamptz | |
| `counts_on` | date null | migrasi 25, hanya `income`; tanggal mulai dihitung di angka periode ([aturan](02-domain-rules.md#pemasukan-yang-dihitung-nanti)) |
| `merchant`, `note` | text | |
| `skip_balance` | boolean | migrasi 16, default false; saldo dompet sudah termasuk transaksi ini ([aturan](02-domain-rules.md)) |
| `created_at`, `updated_at`, `deleted_at` | timestamptz | hapus lunak untuk urungkan |

`recurring_id` (null, migrasi 6) menunjuk aturan berulang yang dikonfirmasi; hanya server yang mengisinya. `original_currency` dan `original_amount` menunggu ada layar yang memakainya.

Constraint (ditegakkan di database, bukan hanya di kode):

- `transfer`: `to_account_id` terisi dan berbeda dari `account_id`, `category_id` kosong.
- `income` dan `expense`: `category_id` terisi, `to_account_id` kosong. `income` punya `fee = 0`.
- `adjustment`: `fee = 0`, tanpa kategori, tanpa tujuan, dan tanpa `skip_balance`.
- Dompet dan kategori dirujuk bersama `user_id`, jadi baris tidak bisa menunjuk data pengguna lain.

Indeks: `(user_id, occurred_at desc, id desc)`, `(user_id, account_id, occurred_at)`, `(user_id, to_account_id, occurred_at)`, semuanya `where deleted_at is null`.

### Lainnya

| Tabel | Kolom penting |
|---|---|
| `recurring` (migrasi 6) | `type`, `account_id`, `to_account_id`, `amount`, `fee`, `category_id`, `merchant`, `note`, `unit` (`day`, `week`, `month`), `every`, `anchor_day` (diisi server dari `next_due`), `next_due`, `deleted_at` |
| `budgets` (migrasi 7) | `category_id` (null = total), `amount`, `deleted_at`; unik per kategori selama belum dihapus |
| `wishes` (migrasi 22) | `name`, `price`, `current` (yang dipakai sekarang), `repair_cost` (null bila tidak diisi), `reason`, `wait_until`, `status` (`waiting`, `bought`, `saved`, `cancelled`), `deleted_at` |
| `goals` (migrasi 8) | `name`, `kind` (`general`, `emergency`, `education`), `target_amount` (null untuk darurat), `deadline`, `priority` (1 sampai 3), `sort_order` (null sampai pengguna mengatur urutan), `status`, `purpose` dan `current` (migrasi 23: untuk apa dan yang dipakai sekarang, opsional, dibaca AI); hanya satu dana darurat di luar arsip |
| `goal_entries` (migrasi 8) | `goal_id`, `amount` (bertanda, mengikuti transaksinya), `transaction_id`, `occurred_on`, `note`, `deleted_at`; unik per transaksi selama belum dihapus |
| `reconciliations` | `account_id`, `reconciled_at`, `recorded_balance`, `actual_balance`, `adjustment_id` (null bila selisih nol) |

Entri tujuan milik transaksi yang dihapus lunak tetap disimpan dan diabaikan, sehingga "urungkan" mengembalikan progresnya.

## AI

| Tabel | Kolom penting |
|---|---|
| `conversations` (migrasi 11) | kunci `(user_id, id)`, `title`, `summary` dan `summary_until` (sampai pesan mana), `updated_at` |
| `messages` (migrasi 11) | kunci `(user_id, id)`, `conversation_id`, `position`, `role` (`user`, `assistant`), `content`, `reply_to` (unik: satu jawaban per pertanyaan), `tool_calls jsonb` (nama dan argumen, tanpa hasilnya), `cut`, `model`, `provider`, `tokens_in`, `tokens_out`, `cost_usd`; `citations jsonb` (migrasi 12: sumber yang disitasi, seperti saat jawaban dibuat); `drafts jsonb` (migrasi 17 dan 19: daftar transaksi yang disiapkan jawaban, atau NULL); `memories jsonb` (migrasi 26: hal yang diusulkan untuk diingat, atau NULL) |
| `memories` (migrasi 26) | kunci `(user_id, id)`, `content` (1 sampai 200 karakter), `created_at`, `updated_at`. Hanya yang disimpan pengguna; paling banyak 30. Tidak ikut `/sync` |
| `insights` (migrasi 14) | `(user_id, id)`, `kind` (`week`, `month`, `year`, `custom`; migrasi 15), `period_start`, `period_end` (satu per jenis dan rentang), `data jsonb` (angka yang dikirim ke model), `content jsonb` (temuan, penafsiran, saran), `model`, `provider`, `tokens_in`, `tokens_out`, `cost_usd`. Usang tidak disimpan: `data` dibandingkan dengan hitungan terbaru saat dibaca |
| `ai_usage` (migrasi 10) | `(user_id, day)`, `requests`, `insights` (migrasi 14, yang diminta sendiri), `web_searches` (migrasi 24), `tokens_in`, `tokens_out`, `cost_usd`; `day` menurut zona waktu pengguna |
| `rag_chunks` (migrasi 12) | `user_id` (null = materi bersama), `source_type` (`knowledge`, `note`, `period_summary`), `source_id` (id transaksi, hari pertama periode, atau `file#judul`), `title`, `content`, `content_hash`, `meaning_hash` (catatan bermakna sama berbagi satu vektor), `first_day` dan `last_day` (null untuk materi), `embedding_model`, `embedding vector(1024)`, `tsv` |
| `alerts` (migrasi 18) | `name`, `sent_at`: keadaan yang belum pulih dan kapan dikabarkan ke admin; NULL bila belum (migrasi 20). Tanpa data pengguna |
| `insight_attempts` (migrasi 20) | `(user_id, kind, period_start)`, `attempts`: berapa kali insight otomatis gagal dibuat |
| `rate_limits` (migrasi 20) | `key` (HMAC dari jenis batas dan IP atau email), `count`, `reset_at`. Tidak memuat alamat yang bisa dibaca; dihapus paling lama sekitar satu jam sesudah jendelanya habis, dan isinya tidak ikut backup |
| `embedding_jobs` (migrasi 12) | satu baris per pengguna: `user_id`, `seen` (keadaan data yang terakhir diindeks), `attempts`, `run_after`, `last_error` |

```sql
tsv tsvector GENERATED ALWAYS AS (to_tsvector('simple', title || ' ' || content)) STORED
-- unik, NULLS NOT DISTINCT: (user_id, source_type, source_id, embedding_model)
-- indeks: btree (user_id, embedding_model), GIN (tsv)
```

`user_id` ikut dalam kunci unik karena id transaksi dibuat klien, jadi dua pengguna bisa punya id yang sama.

Belum ada indeks vektor. Alasan dan ambang peninjauannya ada di [ADR 0007](adr/0007-embedding-dan-retrieval.md). Migrasi 12 juga memasang ekstensi `pg_trgm`. Migrasi 13 mematikan persetujuan AI lama, karena teks yang dulu disetujui tidak menyebut bahwa catatan dikirim sebelum pengguna bertanya. Migrasi 14 dan 15 tidak mematikannya; keduanya keputusan pengelola: persetujuan dari `v0.6.0` juga berlaku untuk insight, walau teksnya waktu itu belum menyebut angka periode yang dikirim tanpa diminta.

## Migrasi

`golang-migrate`, file berurutan di `migrations/`. Pola expand lalu contract: tambah dulu, pindahkan data, baru hapus, supaya versi sebelumnya tetap bisa dijalankan.
