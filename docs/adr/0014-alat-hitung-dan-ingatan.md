# ADR 0014: Alat hitung dan ingatan Tanya ARTA

Status: diterima, 2027-01-01. Dirilis di `v0.13.0`.

## Konteks

Pengguna menyebut biayanya di percakapan, lalu bertanya sisanya. Model tidak boleh menghitung sendiri ([ADR 0005](0005-angka-lewat-tool-rag-untuk-teks.md)), dan tidak ada tool yang menerima biaya itu. Hasilnya angka yang benar pun ditolak, lalu peringatan dari server ikut terbaca di giliran berikutnya sebagai pendapat ARTA sendiri. Transaksi berulang tidak terlihat oleh model, nama hari ditebak, dan hal yang sudah diceritakan ditanyakan lagi di percakapan baru.

## Keputusan

- `calculate_money_left` menerima biaya yang disebut pengguna dan mengembalikan sisa beserta rinciannya. Hitungannya di `internal/ledger/remainder.go`, dengan uang, tagihan, dan kebutuhan yang sama dengan rencana alokasi.
- Nominal di argumennya harus pernah ditulis pengguna, ada di hal yang ia setujui untuk diingat, atau ada di hasil tool di jawaban yang sama. Yang lain ditolak tanpa menyebut ulang angkanya, supaya model tidak bisa mengesahkan angka karangannya sendiri.
- Ingatan adalah tabel `memories` berisi kalimat pendek. Model hanya mengusulkan lewat `propose_memory`; yang menyimpan adalah pengguna. Biaya hidup diusulkan sebagai angka dan disimpan ke `living_cost`, karena sebagai kalimat ia tidak mengubah hitungan mana pun.
- Tool usulan hanya diberikan bila aplikasi mengirim `memories: true`.
- Yang bisa dipastikan kode dikerjakan kode: nama hari di samping tanggal, tanggal ISO, tanda Markdown, dan nama kolom yang bocor ke jawaban.
- Aturan tentang keinginan, urutan, dan pinjaman baru dikirim sesudah model membaca tujuan atau rencana keputusan, sebagai bagian instruksi sistem.

## Alasan

Ingatan yang ditulis model sendiri bisa salah tanpa diketahui pengguna, dan isinya ikut ke penyedia di setiap pertanyaan. Kalimat yang disetujui, terlihat, dan bisa dihapus lebih mudah dipertanggungjawabkan. Tabelnya tidak ikut sinkronisasi offline karena hanya Tanya ARTA yang membacanya, dan Tanya ARTA butuh koneksi.

## Konsekuensi

- Persetujuan AI lama tetap berlaku: tabelnya mulai kosong, dan kartu usulan serta layarnya menyebut bahwa isinya dibaca AI sebelum pengguna menyimpannya. Ini mengikuti keputusan untuk isian tujuan (2026-12-28).
- Paling banyak 30 hal, masing-masing 200 karakter. Nomor panjang seperti nomor kartu ditolak, tetapi hal sensitif yang ditulis dengan kata tidak bisa dikenali server.
- Dua nama dianggap satu hal bila katanya mirip, misalnya "kuota" dan "Kuota HP". Tagihan dengan nama yang jauh berbeda dicocokkan menurut nominalnya sejak `v0.13.1`; bila nominalnya juga berbeda, ia terhitung dua kali dan terlihat sebagai dua baris di rinciannya.
- Model bisa menyebut usulan tanpa memanggil `propose_memory`. Sejak `v0.13.1` server memintanya menulis ulang satu kali, lalu mengganti kalimatnya bila usulannya tetap tidak ada.
