# Pengujian dan CI

## Yang wajib diuji

| Area | Jenis | Contoh |
|---|---|---|
| Rumus domain (`analysis/`) | unit, tabel kasus | periode, 50/30/20, alokasi, tangga, compounding |
| Saldo | properti | total saldo = saldo awal + pemasukan − pengeluaran − biaya + penyesuaian; transfer tidak menambah uang |
| 50/30/20 | properti | `belum_dialokasikan` = perubahan dompet `daily` tanpa saldo awal dan penyesuaian (utang berpenanda kebutuhan hanya menerima pembayaran); rincian berjumlah sama dengan kebutuhan dan keinginan |
| Rencana alokasi | properti | kebutuhan + keinginan + tabungan = pendapatan + kekurangan; baris berjumlah sama dengan bagiannya; tidak melebihi sisa utang |
| Urungkan | integrasi | hapus lalu pulihkan transaksi mengembalikan saldo dan progres tujuan |
| Persetujuan AI | integrasi | tanpa persetujuan, kunci, kuota, atau anggaran, penyedia tiruan tidak menerima satu permintaan pun; dicabut di antara dua putaran; dua pertanyaan bersamaan tidak berebut jatah terakhir. Sejak F5.2: tidak ada pekerjaan embedding, dan pencabutan menghapus vektor |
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
