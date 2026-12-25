# Pengujian dan CI

## Yang wajib diuji

| Area | Jenis | Contoh |
|---|---|---|
| Rumus domain (`analysis/`) | unit, tabel kasus | periode, 50/30/20, alokasi, tangga, compounding |
| Saldo | properti | total saldo = saldo awal + pemasukan − pengeluaran − biaya + penyesuaian; transfer tidak menambah uang |
| 50/30/20 | properti | `belum_dialokasikan` = perubahan dompet `daily` tanpa saldo awal dan penyesuaian (utang berpenanda kebutuhan hanya menerima pembayaran); rincian berjumlah sama dengan kebutuhan dan keinginan |
| Rencana alokasi | properti | kebutuhan + keinginan + tabungan = pendapatan + kekurangan; baris berjumlah sama dengan bagiannya; tidak melebihi sisa utang |
| Urungkan | integrasi | hapus lalu pulihkan transaksi mengembalikan saldo dan progres tujuan |
| Persetujuan AI | integrasi | tanpa persetujuan, kunci, atau anggaran, penyedia tiruan tidak menerima satu permintaan pun; dicabut di antara dua putaran; dua insight bersamaan tidak berebut jatah terakhir. Sejak F5.2: tidak ada pekerjaan embedding, dan pencabutan menghapus vektor |
| Tanya ARTA | integrasi, penyedia tiruan | angka yang dikirim ke model sama dengan layar; `user_id` dari model diabaikan; percakapan A tidak terlihat B; kirim ulang tidak menggandakan; berhenti sampai ke penyedia; ringkasan menggantikan pesan lama |
| Insight | unit, integrasi, penyedia tiruan | angka atau arah yang tidak ada di datanya ditolak; ditulis ulang sekali; usang saat angkanya berubah; insight A tidak terlihat B; tanpa persetujuan tidak ada yang terkirim; pembuatan otomatis berhenti setelah 3 kali gagal; minggu, periode, tahun, dan rentang pilihan masing-masing punya batas dan pembanding sendiri |
| Constraint transaksi | integrasi | transfer ke dompet yang sama ditolak |
| Idempotensi | integrasi | POST dengan UUID sama tidak menggandakan |
| Otorisasi | integrasi | pengguna A tidak bisa mengakses data B, semua endpoint |
| Auth | integrasi | rotasi dan pemakaian ulang refresh token |
| Persetujuan akun | integrasi | akun `pending` tidak mendapat token; verifikasi tanpa password gagal; bukan admin mendapat 404 di `/admin`; respons admin tanpa data keuangan; `reject` mematikan sesi |
| RAG | evaluasi | recall@5, isolasi pengguna |
| Jawaban AI | evaluasi | angka berasal dari tool; "tidak ada" saat data kosong |

Kasus sinkron wajib: kirim ulang setelah respons hilang, dua ubahan berurutan pada baris yang sama, `version` basi, dan cursor `/sync` yang memuat arsip. Juga cursor yang memuat penghapusan, dan dompet yang ikut terkirim karena saldonya berubah.

Kasus periode wajib: tanggal awal 1 dan 28, pergantian tahun, tengah malam waktu Jakarta.

## Lokal

```powershell
docker compose up -d
```

Perintah itu menjalankan Postgres dan Mailpit (penangkap email lokal).

```powershell
go test ./...
```

Tes integrasi menjalankan `migrate down`, jadi pakai database tersendiri, bukan database pengembangan. Buat sekali:

```powershell
docker compose exec postgres createdb -U arta arta_test
```

```powershell
$env:TEST_DATABASE_URL = "postgres://arta:arta@127.0.0.1:5433/arta_test?sslmode=disable"
```

```powershell
go test -tags=integration ./...
```

Skor jawaban Tanya ARTA diukur di laptop dengan model sungguhan ([caranya](06-ai-rag.md#jawaban)); jalankan setiap kali instruksi, tool, atau materi berubah.

Tes `internal/ai`, `auth`, `chat`, `ledger`, `rag`, dan `eval` membuat database sementara sendiri (`internal/testdb`) di server yang sama lalu menghapusnya, jadi peran di `TEST_DATABASE_URL` harus boleh membuat database.

Database uji memakai image `pgvector/pgvector:pg17`, sama dengan produksi.

### Uji beban

`cmd/loadtest` memainkan pengguna dan penyedia AI sekaligus. Ia butuh API dan database tersendiri bernama `arta_load`, yang diisinya dengan akun fiktif berisi 540 transaksi. Jangan mengarahkannya ke produksi. API-nya dijalankan dari image dengan batas produksi (`--cpus 2 --memory 256m`, `GOMEMLIMIT=200MiB`, 5 koneksi database), `AI_BASE_URL` ke alamat loadtest port 9098, dan `TRUSTED_PROXIES` berisi jaringan Docker-nya, karena tiap pengguna mengirim alamat IP sendiri.

```powershell
go run ./cmd/loadtest -api http://127.0.0.1:8090 -db "postgres://arta:arta@127.0.0.1:5433/arta_load?sslmode=disable" -stages 100,200,400,800,800
```

Tiap pengguna membuka Beranda, mencatat, dan menyinkronkan dengan jeda 2 sampai 6 detik, dan kira-kira tiap tiga putaran bertanya ke Tanya ARTA. Angka yang sama dua kali menunjukkan keadaan sesudah semua orang masuk. Batasnya ditetapkan sebelum mengukur: macet bila p95 lebih dari 1 detik (di luar waktu tunggu AI) atau galat lebih dari 1 persen.

Hasil 2026-12-25, di laptop 12 inti dengan Postgres dibatasi 2 CPU, tanpa galat di semua tahap:

| Pengguna | Beranda p95 | Catat p95 | Sinkron p95 | Keterangan |
|---|---|---|---|---|
| 100 | 8 ms | 14 ms | 14 ms | |
| 200 | 8 ms | 12 ms | 13 ms | |
| 400 | 15 ms | 22 ms | 23 ms | 200 orang masuk dalam 10 detik |
| 800, sambil masuk | 1,3 s | 1,0 s | 1,8 s | **macet**: 400 orang masuk dalam 10 detik |
| 800, sudah masuk | 10 ms | 14 ms | 12 ms | API 1,5 CPU, Postgres 1,1 CPU |
| 1.600, sudah masuk | 0,6 s | 0,6 s | 0,8 s | **macet** di Tanya ARTA (jawaban selesai 4,3 detik lebih lambat); CPU API dan Postgres penuh |

- Titik macet pertama adalah pemeriksaan password. Argon2id sengaja berat, dan bila ratusan orang masuk bersamaan ia menghabiskan CPU yang dibutuhkan permintaan lain. Orang yang sudah masuk tidak mengulanginya, karena sesinya diperbarui dengan token.
- Titik kedua adalah CPU API dan Postgres, di antara 800 dan 1.600 pengguna. Memori tidak pernah menjadi masalah: puncaknya sekitar 190 dari 256 MB saat banyak orang masuk, dan sekitar 50 MB selebihnya.
- Ini bukan hasil VPS. Di VPS, dua vCPU dibagi antara API, Postgres, dan layanan lain, sedangkan di sini API dan Postgres mendapat dua inti masing-masing. Anggap kapasitasnya paling banyak setengahnya.

## CI (GitHub Actions)

| Job | Isi |
|---|---|
| quality | `go mod tidy` tanpa perubahan, `gofmt`, `go vet`, `go build`, `go test -race` |
| integration | layanan `pgvector/pgvector:pg17`, `go test -tags=integration` |
| contract | lint `openapi.yaml` |
| security | `govulncheck` |
| rag-eval | workflow terpisah, saat `internal/rag`, `internal/ai`, `internal/ledger/records.go`, `knowledge/`, atau `eval/` berubah; butuh secret `RAG_EVAL_API_KEY`, tanpa itu hanya memberi peringatan |
| image | saat tag `v*`: build dan push ke `ghcr.io/growth-with-arta/arta-api` (harus huruf kecil, jadi jangan memakai `${{ github.repository }}` mentah) |

Dockerfile: `golang:1.27.5-alpine` untuk build, `gcr.io/distroless/static-debian12:nonroot` untuk runtime.
