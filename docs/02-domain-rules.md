# Aturan domain

Semua angka yang tampil di ARTA dihitung backend dengan aturan di dokumen ini. AI hanya menjelaskannya.

## Prinsip

- Data aktual, target, estimasi, simulasi, dan saran selalu dibedakan.
- Saran tidak disajikan sebagai kepastian.
- Pengguna bisa melihat alasan di balik setiap status.

## Dompet

Satu dompet adalah satu tempat uang berada: rekening bank, e-wallet, kartu e-money, tunai, akun investasi, atau utang.

| Peran (`role`) | Arti | Contoh |
|---|---|---|
| `daily` | Uang harian | Rekening gaji, GoPay, ShopeePay, kartu e-money, tunai |
| `buffer` | Cadangan kas | Tabungan yang tidak dipakai harian |
| `emergency` | Dana darurat | Rekening atau kantong khusus |
| `goal` | Tabungan tujuan | Kantong "Laptop" |
| `investment` | Investasi | Reksa dana, emas |
| `debt` | Utang | Kartu kredit, paylater, cicilan, KPR |

Dompet utang punya jenis (`debt_type`): `credit_card`, `paylater`, `online_loan`, `installment`, `loan`, `mortgage` (KPR). Saldonya negatif selama masih berutang.

## Transaksi

| Jenis | Arti | Kategori |
|---|---|---|
| `income` | Uang masuk dari luar | Kategori pemasukan |
| `expense` | Uang keluar ke luar | Kategori pengeluaran |
| `transfer` | Pindah antar dompet sendiri | Tidak ada |
| `adjustment` | Koreksi hasil cocokkan saldo | Tidak ada |

Aturan:

- Nilai disimpan sebagai rupiah bulat yang benar-benar terpotong atau diterima. Untuk tagihan mata uang asing, nilai asli boleh disimpan sebagai keterangan.
- `fee` adalah biaya admin tambahan yang ditanggung dompet asal. Berlaku untuk `expense` dan `transfer`.
- Pada transfer: dompet asal berkurang `amount + fee`, dompet tujuan bertambah `amount`.

Contoh: top up GoPay dari BRI.

| Kejadian | `amount` | `fee` | BRI | GoPay |
|---|---|---|---|---|
| Admin ditambahkan di atas nominal | 100.000 | 1.000 | −101.000 | +100.000 |
| Admin dipotong dari nominal | 99.000 | 1.000 | −100.000 | +99.000 |

Aplikasi menyediakan sakelar "admin dipotong dari nominal" supaya pengguna tidak perlu menghitung sendiri.

Biaya admin dilaporkan sebagai "Biaya admin". Jika tujuan transfer adalah dompet utang, `fee` berarti bunga dan dilaporkan sebagai "Bunga dan biaya pinjaman".

## Saldo

```text
saldo(dompet) = saldo_awal
              + pemasukan
              − pengeluaran − biaya_pengeluaran
              − transfer_keluar − biaya_transfer
              + transfer_masuk
              + penyesuaian
```

Saldo dihitung dari transaksi, tidak disimpan sebagai angka yang diubah-ubah. Transaksi tidak boleh bertanggal sebelum tanggal saldo awal dompet, dan tanggal saldo awal tidak bisa digeser melewati transaksi yang sudah ada.

Pengecualiannya transaksi dengan **Saldo tetap** (`skip_balance`), untuk catatan lama yang sudah termasuk di saldo. Ia tidak masuk hitungan saldo dompet mana pun dan boleh bertanggal sebelum saldo awal, tetapi tetap dihitung di periodenya seperti transaksi lain. Rata-rata periode (dana darurat, indikator kesehatan, 7 Tangga) mulai dihitung dari transaksi biasa yang pertama, supaya satu catatan lama tidak membuat bulan-bulan sesudahnya terbaca kosong. Penyesuaian saldo tidak bisa memakainya.

**Total uang** = jumlah saldo dompet selain `debt`. **Total utang** = jumlah saldo negatif dompet `debt`. **Posisi bersih** = total uang − total utang. Dompet yang diarsipkan tidak ikut ketiganya, sama seperti di layar; transaksinya tetap dihitung di periode masing-masing.

## Transaksi berulang

Aturan berulang adalah rencana: jenis, dompet, nominal, dan jarak `every` × `unit` (hari, minggu, atau bulan). Tidak ada yang tercatat otomatis. Aturan yang `next_due`-nya hari ini atau sebelumnya, menurut zona waktu pengguna, menunggu jawaban pengguna.

- **Konfirmasi** membuat satu transaksi, dengan nominal yang boleh diubah untuk kali itu saja. Waktunya saat ini bila jatuh tempo hari ini, atau pukul 12.00 pada tanggal jatuh temponya bila sudah lewat.
- **Lewati** tidak mencatat apa pun.
- Keduanya memajukan `next_due` satu langkah dari tanggal jatuh temponya, bukan dari hari pengguna menjawab. Beberapa tanggal yang terlewat dijawab satu per satu, dari yang terlama.
- Bulanan mengikuti tanggal yang dipilih (`anchor_day`). Di bulan yang lebih pendek dipakai hari terakhir, lalu kembali lagi: 31 Januari, 28 Februari, 31 Maret.
- Kalender menghitung jatuh tempo mulai `next_due` dengan langkah yang sama, paling panjang 62 hari sekali minta. Tidak ada yang disimpan.
- Mengubah atau menghapus aturan tidak menyentuh transaksi yang sudah dicatat. Jenisnya tidak bisa diubah.

## Cocokkan saldo

Pengguna memasukkan saldo asli sebuah dompet. Setiap pencocokan dicatat, termasuk yang selisihnya nol. Selisih `asli − tercatat` disimpan sebagai `adjustment`. Penyesuaian tidak dihitung sebagai pemasukan atau pengeluaran. Selisih negatif berarti ada pengeluaran yang belum tercatat.

Rincian yang diingat dicatat dulu sebagai transaksi biasa, dan hanya sisanya yang menjadi penyesuaian. Penyesuaian yang sudah tersimpan dipecah dengan menghapusnya, mencatat rinciannya, lalu mencocokkan lagi. Dompet yang penyesuaiannya dihapus tidak lagi dianggap cocok oleh pencocokan itu.

Beranda mengingatkan dompet aktif selain utang yang belum dicocokkan pada periode berjalan. Dompet dengan tanggal saldo awal di periode itu tidak diingatkan, karena saldonya baru saja diisi.

## Periode

Pengguna memilih tanggal awal periode, biasanya tanggal gajian, antara 1 dan 28. Gajian tanggal 29 sampai 31 memakai 28. Periode berjalan dari tanggal itu sampai sehari sebelum tanggal yang sama bulan berikutnya, dalam zona waktu pengguna (default Asia/Jakarta).

"Periode tertutup" adalah periode yang sudah berakhir. Rata-rata selalu memakai tiga periode tertutup terakhir, atau lebih sedikit bila belum ada tiga, dengan label "data belum lengkap".

Periode **dicatat penuh** bila transaksi biasa yang pertama ada di sepersepuluh awalnya atau sebelumnya. Untuk bulan 30 hari itu berarti paling lambat tanggal 4.

### Pemasukan yang dihitung nanti

Gaji sering masuk beberapa hari sebelum periode yang dibiayainya. Pemasukan boleh punya `counts_on`, tanggal mulai dihitung, paling lama 31 hari sesudah uangnya masuk. Kosong berarti dihitung pada hari masuknya.

- Saldo, total uang, dan daftar transaksi memakai tanggal uang masuk.
- Semua angka periode memakai `counts_on`, di semua jenis rentang.
- Mengubah tanggal masuk mengosongkan `counts_on`, karena pilihannya dibuat untuk tanggal lama.

### Perkiraan pemasukan

Satu angka `I` dipakai di rencana alokasi, porsi kewajiban tetap, Jeda beli, dan contoh setoran di Tanya ARTA.

- Gaji sudah dihitung di periode ini: `I` = semua pemasukan periode ini.
- Belum: `I` = yang terbesar dari pemasukan yang tercatat dan rata-ratanya.

Gaji adalah pemasukan yang nama kategorinya memuat gaji, gajian, upah, salary, payroll, payday, honor, atau honorarium.

Rata-ratanya dari tiga periode tertutup terakhir. Sejak transaksi biasa yang pertama semua periode ikut, juga yang tanpa pemasukan. Sebelum itu hanya periode yang punya gaji, sehingga riwayat gaji dengan "Saldo tetap" ikut dipakai. Batas pengeluaran kecil dan dana darurat berbasis pendapatan selalu memakai rata-rata ini.

### Perkiraan kebutuhan

Satu angka `N` dipakai di rencana alokasi, dana darurat, indikator, dan Tanya ARTA.

```text
A = rata-rata kebutuhan periode yang dicatat penuh, paling banyak 3
R = kebutuhan dari transaksi berulang, dengan biaya admin dan cicilan utang
    yang dihitung sebagai kebutuhan
L = biaya hidup sebulan yang diisi pengguna (living_cost), untuk makan,
    transportasi, dan belanja harian, tanpa tagihan
    berulang dan cicilan
N = max(A, R, L + R)
```

Tanpa `A` dan `L`, `N` belum diketahui dan semua yang memakainya "belum bisa dihitung". Aplikasi lalu meminta biaya hidup sebulan.

Kebutuhan yang belum terjadi di periode berjalan:

```text
bila N = L + R:  max(0, L − kebutuhan harian yang tercatat)
               + max(0, R − kebutuhan berulang yang tercatat)
selain itu:      max(0, N − semua kebutuhan yang tercatat)
```

- Kebutuhan harian adalah pengeluaran berkelompok kebutuhan yang nama kategorinya memuat makan, minum, jajan, transport, bensin, BBM, ojek, parkir, belanja, dapur, sembako, pasar, food, atau groceries, dan tidak dibuat transaksi berulang.
- Kebutuhan berulang adalah yang dibuat transaksi berulang yang masih ada, dan pembayaran utang yang dihitung sebagai kebutuhan.
- Kebutuhan lain, misalnya langganan sekali bayar atau sedekah, tidak mengurangi jatah makan dan bensin ([ADR 0015](adr/0015-biaya-hidup-untuk-kebutuhan-harian.md)).

### Rentang insight

| Jenis | Rentang | Pembanding |
|---|---|---|
| `week` | Senin sampai Minggu | minggu sebelumnya |
| `month` | periode pengguna | periode sebelumnya |
| `year` | 1 Januari sampai 31 Desember | tahun sebelumnya |
| `custom` | dipilih pengguna, paling lama 366 hari, berakhir paling lambat hari ini | jumlah hari yang sama tepat sebelumnya |

- Di bawah 28 hari, pengeluaran tidak dibandingkan dengan pemasukan dan "Belum dialokasikan" tidak ditulis, karena gaji biasanya masuk sebulan sekali.
- Pembanding hanya dipakai bila rentangnya dicatat penuh. Kalau tidak, kenaikannya hanya berarti pencatatan baru dimulai, dan insight mengatakannya di Batasan.
- Rentang yang sendirinya tidak dicatat penuh, minimal 28 hari: "Belum dialokasikan" dan persentase terhadap pemasukan tidak ditulis, dan Batasan menyebut kapan catatan dimulai. Ringkasan periode untuk Tanya ARTA mengikuti aturan yang sama.

## Kategori

Kategori pengeluaran punya kelompok `needs` (kebutuhan) atau `wants` (keinginan). Kelompok bisa diubah pengguna.

Bawaan kebutuhan: Makan dan Minum, Transportasi, Tempat Tinggal, Tagihan dan Langganan, Kesehatan, Pendidikan, Keluarga, Sedekah dan Donasi.
Bawaan keinginan: Pakaian dan Aksesori, Gadget dan Elektronik, Perawatan Diri, Rumah dan Perabot, Belanja, Hiburan, Hobi, Lainnya.
Bawaan pemasukan: Gaji, Bonus dan THR, Freelance, Lainnya.

Akun dari sebelum F9.0 tidak mendapat empat kategori belanja yang pertama dengan sendirinya. Aplikasi menawarkannya sekali, dan transaksi lama tetap di Belanja sampai pengguna memindahkannya.

Tabungan bukan kategori. Tabungan dihitung dari pergerakan dompet.

## 50/30/20

Untuk satu periode:

```text
pendapatan = Σ pemasukan
kebutuhan  = Σ pengeluaran kategori needs
           + Σ biaya admin dan bunga
           + Σ transfer ke dompet utang yang "dihitung sebagai kebutuhan"
keinginan  = Σ pengeluaran kategori wants
tabungan   = perubahan saldo dompet buffer, emergency, goal, investment
           + penurunan bersih utang yang tidak dihitung sebagai kebutuhan
             (negatif bila utangnya bertambah)
             (dari transaksi dalam periode; saldo awal dan penyesuaian
             tidak dihitung)
belum_dialokasikan = pendapatan − kebutuhan − keinginan − tabungan
```

- Dompet utang punya pilihan "pembayaran dihitung sebagai kebutuhan".
  - Default **menyala** untuk `installment` dan `mortgage`, karena barangnya tidak dicatat sebagai pengeluaran.
  - Default **mati** untuk `credit_card`, `paylater`, `loan`, dan `online_loan`, karena belanjanya sudah tercatat sebagai pengeluaran. Pelunasannya terhitung di tabungan sebagai penurunan utang.
- Uang pinjaman yang cair dicatat sebagai transfer dari dompet utang, bukan pemasukan.
- Persentase dihitung terhadap pendapatan dan dibulatkan. Bila pendapatan 0, tampilkan "belum ada pemasukan".
- `belum_dialokasikan` sama dengan perubahan saldo dompet `daily` dalam periode (di luar saldo awal dan penyesuaian), selama dompet utang yang pilihannya menyala hanya menerima pembayaran dan tidak ada pemasukan yang [dihitung di periode lain](#pemasukan-yang-dihitung-nanti). Nilainya boleh negatif.
- **Belum tercatat** berdiri di luar perhitungan ini, dalam dua angka: uang keluar (jumlah penyesuaian negatif) dan uang masuk (jumlah penyesuaian positif) dalam periode. Keduanya tidak saling mengurangi, supaya kenaikan nilai investasi tidak menutupi pengeluaran yang terlupa.
- 50/30/20 adalah pembanding, bukan aturan. Tampilkan aktual di samping benchmark, tanpa label gagal.
- Nominal pembanding adalah 50%, 30%, dan 20% dari pendapatan periode itu, dibulatkan ke rupiah; tabungan mendapat sisa pembulatannya supaya ketiganya berjumlah sama dengan pendapatan.
- Rincian memuat pengeluaran per kategori, semua biaya admin dan bunga sebagai satu baris kebutuhan, dan pembayaran utang yang dihitung sebagai kebutuhan. Jumlahnya selalu sama dengan kebutuhan dan keinginan di atas.
- Periode sebelumnya ditampilkan sebagai banding bila ada catatan di sana. Yang hanya ada di periode sebelumnya ikut di rincian dengan nominal 0. Kelompok kategori yang dipakai adalah kelompoknya sekarang, juga untuk periode lalu.

## Ke mana uang pergi

Untuk periode berjalan, dan periode sebelumnya bila ada catatan di sana:

- **Total** = kebutuhan + keinginan dari [50/30/20](#503020). Rinciannya sama, ditambah jumlah transaksi, dan persentasenya terhadap total ini.
- **Kecil** adalah pengeluaran yang nominalnya, tanpa biaya admin, paling besar 1% [rata-rata pendapatan](#perkiraan-pemasukan). Batasnya tidak pernah di bawah Rp50.000, juga saat rata-ratanya belum ada.
- **Kecil tetapi sering** adalah yang muncul minimal 3 kali dalam periode itu, dikelompokkan menurut merchant tanpa membedakan huruf besar dan spasi. Yang merchant-nya kosong dikelompokkan menurut kategori. Tampil paling banyak 10, dari yang paling sering, lalu yang jumlah uangnya terbesar.
- **Belum tercatat** sama dengan uang keluar dari penyesuaian saldo di 50/30/20. Ia tidak masuk total.
- Periode sebelumnya dihitung penuh, bukan sampai tanggal yang sama, dan layarnya mengatakannya.

## Indikator kesehatan

| Indikator | Rumus |
|---|---|
| Surplus | `pendapatan − kebutuhan − keinginan` |
| Dana darurat (bulan) | [`darurat_dihitung`](#dana-darurat) ÷ [`N`](#perkiraan-kebutuhan) |
| Porsi kewajiban tetap | pengeluaran berulang kelompok kebutuhan + pembayaran utang berulang (kecuali kartu atau paylater yang selalu lunas), dinormalkan per periode ÷ [`I`](#perkiraan-pemasukan) |
| Kelengkapan pencatatan | `tercatat ÷ (tercatat + Σ\|penyesuaian\|)`, dengan `tercatat = kebutuhan + keinginan` |

Surplus dan kelengkapan memakai periode berjalan. Rata-rata dari kurang dari tiga periode diberi keterangan "data belum lengkap". Tanpa `N` atau `I`, indikatornya "belum bisa dihitung".

Kewajiban tetap dinormalkan ke periode sepanjang seperdua belas tahun (365 ÷ 12 hari): nominal dan biaya admin dibagi jumlah bulannya, atau untuk aturan harian dan mingguan dikali 365 ÷ 12 ÷ jumlah harinya. Bulan dana darurat (satu desimal) dan persentase kelengkapan dibulatkan ke bawah.

Kelengkapan hanya ditampilkan bila semua dompet aktif selain utang sudah dicocokkan dalam periode itu. Kalau belum, tampilkan "cocokkan saldo dulu". Tanpa syarat ini angkanya akan tampak sempurna padahal belum pernah dicek.

Indikator tidak digabung menjadi satu skor.

## Harga pasar

Harga 1 dolar AS, 1 gram emas, dan 1 bitcoin dalam rupiah hanya informasi. Tidak ada saldo, target, atau indikator yang dihitung darinya. Emas adalah harga dunia per troy ounce dibagi 31,1034768 gram, jadi berbeda dari harga jual toko. Tanggal harganya selalu ikut ditampilkan.

Grafik harga memakai sumber lain ([arsitektur](03-architecture.md#komponen)), jadi angka terakhirnya bisa sedikit berbeda dari Beranda, terutama emas yang di grafik memakai harga kontrak berjangka COMEX. Harga emas dan bitcoin di grafik dikalikan kurs dolar terakhir pada saat yang sama atau sebelumnya. Rentang `1d` adalah 24 jam sebelum harga terbaru, `1w` 7 hari, dan `1m` 31 hari. Perubahan adalah harga terbaru dibandingkan harga pertama di rentang itu. Bila data per jam atau harian dari sumbernya tertinggal, harga terbaru yang dilaporkannya menjadi titik terakhir.

## Anggaran

Anggaran berlaku per periode, bisa total atau per kategori pengeluaran.

| Status | Realisasi |
|---|---|
| Aman | di bawah 80% |
| Hampir | 80% sampai 100% |
| Melebihi | di atas 100% |

Status ditampilkan dengan teks dan ikon, bukan warna saja. Persentasenya dibulatkan ke bawah, jadi 100% berarti tidak ada sisa.

- Anggaran total menghitung semua kebutuhan dan keinginan, termasuk biaya admin.
- Anggaran per kategori menghitung pengeluaran kategori itu tanpa biaya admin, yang dilaporkan terpisah.
- Paling banyak satu anggaran total dan satu per kategori. Kategorinya tidak bisa diganti.

## Tujuan

Field: nama, target, tenggat (opsional), prioritas, status (`active`, `achieved`, `paused`, `archived`).

### Prioritas

| Tingkat | Nama | Isi | Dibayar dari |
|---|---|---|---|
| 1 | Keamanan | Cadangan, dana darurat, melunasi utang | Porsi tabungan |
| 2 | Penting | Kursus, sertifikasi, alat kerja, pendidikan | Porsi tabungan |
| 3 | Keinginan | Gadget, hobi, liburan | Porsi keinginan |

Urutan dalam satu tingkat: urutan manual bila ada, lalu tenggat terdekat (tanpa tenggat di belakang), lalu yang dibuat lebih dulu.

### Perkiraan tujuan

Dipakai Tanya ARTA (`get_decision_plan`, `internal/analysis/outlook.go`). Ini pengandaian, bukan ramalan. Tiga kemungkinan dihitung sekaligus:

| | Setoran per bulan | Tanpa setoran di awal | Harga naik per tahun |
|---|---|---|---|
| Lebih berat | tiga perempatnya | 6 bulan | 10% |
| Seperti sekarang | yang disebut pengguna, atau 20% pemasukan | tidak ada | 3% |
| Lebih baik | satu setengah kalinya | tidak ada | 3% |

- Pengguna bisa mengandaikan pemasukan baru, lama tanpa pemasukan, dan kenaikan harga lain. Lama dan kenaikan yang lebih besar ikut dipakai di kemungkinan lebih berat.
- Harga naik dihitung dari target, lalu dikurangi yang sudah terkumpul. Cadangan Rp10 juta tidak ikut naik.
- Waktu tiap tujuan dihitung dua kali, yaitu bila setorannya hanya untuk itu, dan bila menunggu semua yang didahulukan.
- Bulan disebut hanya sampai 5 tahun. Sesudahnya "5 sampai 10 tahun", lalu "lebih dari 10 tahun, atau tidak terkejar".
- Kurs tidak diramal; pengaruhnya diwakili kenaikan harga.
- Lama uang bertahan tanpa pemasukan = total uang dibagi [`N`](#perkiraan-kebutuhan).

### Progres

- Kontribusi dicatat sebagai entri tujuan, biasanya terhubung ke transfer. Menyisihkan tanpa memindahkan uang juga boleh.
- Belanja memakai uang tujuan mengurangi progres.
- Tujuan dana darurat tidak memakai entri: progresnya `darurat_dihitung`, targetnya dari rumus di bawah.
- Entri yang terhubung ke transaksi selalu sebesar nominal transaksinya, juga setelah transaksi itu diubah. Satu transaksi hanya dihitung untuk satu tujuan.
- Persentase progres dibulatkan ke bawah, jadi 100% berarti sudah terkumpul.
- Entri milik transaksi yang dihapus diabaikan, dan dihitung lagi bila penghapusan diurungkan.
- Estimasi per periode = `(target − terkumpul) ÷ sisa periode`, dibulatkan ke atas, diberi label estimasi. Sisa periode menghitung periode ini dan periode tenggatnya. Tidak ada estimasi tanpa tenggat atau setelah tenggatnya lewat.

### Konteks tujuan

Tujuan boleh diberi keterangan "Untuk apa" dan "Yang dipakai sekarang", masing-masing paling panjang 200 karakter. Keduanya tidak mengubah hitungan apa pun. Gunanya supaya Tanya ARTA membedakan yang diinginkan dari yang sudah dimiliki, dan dua barang sejenis yang berbeda kegunaannya. Memilih "Tabung dulu" di Jeda beli tidak menyalin alasannya ke tujuan, karena isi Jeda beli tidak dikirim ke AI.

## Jeda beli

Keinginan yang ditunda (`wishes`) terpisah dari tujuan. Selama menunggu, dan setelah dibeli atau batal, ia tidak masuk angka lain mana pun: total uang, tabungan, rencana alokasi, dan simulator tidak berubah.

- Pembandingnya pendapatan satu periode, [`I`](#perkiraan-pemasukan). Tanpa pemasukan, persentase dan saran 30 hari tidak ada.
- Persentase harga = harga ÷ `I`, dibulatkan ke yang terdekat, minimal 1%.
- Lama menunggu yang disarankan: 30 hari bila harganya minimal 10% dari `I`, selain itu 7 hari. Pengguna bebas memilih 7, 14, atau 30 hari.
- Mulai tanggal `wait_until`, menurut zona waktu pengguna, keinginan masuk "perhatian".
- "Tabung dulu" membuat tujuan prioritas 3 sebesar harganya. Sejak itu tujuannya yang dihitung.
- "Batal beli" adalah jumlah harga keinginan yang batal, selalu berlabel perkiraan.

## Dana darurat

```text
darurat_dihitung = max(0, saldo_emergency − max(0, 10.000.000 − saldo_buffer))
target           = pengali × basis
```

`darurat_dihitung` dipakai sama di indikator, tujuan dana darurat, dan tangga 3, sehingga Rp10 juta dari tangga 1 tidak dihitung dua kali. Layar menjelaskannya dalam satu baris: "Rp10 juta pertama dihitung untuk tangga 1; sisanya dana darurat."

- `pengali` 3 sampai 6, disimpan per pengguna. Default-nya yang terbesar dari yang berlaku; yang belum diisi dianggap tidak berlaku:

  | Keadaan | Pengali |
  |---|---|
  | lajang, karyawan tetap, pelajar, tidak bekerja | 3 |
  | menikah, menanggung orang lain (misalnya orang tua), karyawan kontrak | 4 |
  | punya anak, pekerja lepas, punya usaha | 6 |

  Status keluarga berasal dari 7 Tangga. Tanggungan lain dan pekerjaan adalah tambahan ARTA (2026-12-26), karena pendapatannya bisa berhenti atau naik turun.
- `basis` default: kebutuhan per periode, [`N`](#perkiraan-kebutuhan). Pilihan lain: rata-rata pendapatan (lihat catatan di 7 Tangga).
- Rata-rata dari kurang dari tiga periode: target tetap tampil dengan keterangan "data belum lengkap".
- `N` belum diketahui, atau jumlahnya nol: tampilkan "belum bisa dihitung".

## 7 Tangga Ternak Uang

Kerangka oleh **Ternak Uang (Timothy Ronald dan Kalimasada)**. Sumber: [unggahan @ternakuang.id, 9 Juni 2025](https://www.instagram.com/p/DKrZ1fyyc4c/) dan [ringkasan di ajakteman.com](https://www.ajakteman.com/2025/06/penjelasan-tangga-ternak-uang-timothy.html). ARTA tidak berafiliasi dengan Ternak Uang. Nama tangga mengikuti sumber; **kriteria lulus adalah interpretasi ARTA**, karena sumber hanya menyebut sebagian.

| # | Tangga (menurut sumber) | Kriteria ARTA | Tidak berlaku bila |
|---|---|---|---|
| 1 | Pegang setidaknya Rp10 juta sebagai aset likuid | saldo `buffer` + `emergency` ≥ Rp10.000.000 | |
| 2 | Lunasi semua utang kecil, kecuali KPR | sisa semua utang selain `mortgage` = 0. Kartu atau paylater yang ditandai "selalu lunas tiap tagihan" tidak dihitung | |
| 3 | Dana darurat 3 sampai 6 kali | `darurat_dihitung ≥ target` | |
| 4 | Investasikan minimal 20% pendapatan | transfer bersih ke dompet `investment` ÷ pendapatan ≥ 20%, dijumlahkan selama 3 periode tertutup | |
| 5 | Siapkan dana pendidikan anak | ada tujuan `education` yang tercapai, atau aktif dengan kontribusi di periode ini atau dua periode sebelumnya | tidak punya dan tidak berencana punya anak |
| 6 | Lunasi KPR secepat mungkin | sisa dompet `mortgage` = 0 | tidak punya dompet KPR |
| 7 | Kekayaan abadi dan berbagi | tidak pernah ditandai selesai otomatis | |

Rincian perhitungan:

- Dompet yang diarsipkan tidak dihitung, sama seperti di Beranda.
- Tangga 2: sisa utang dijumlahkan per dompet. Kelebihan bayar di satu kartu tidak menutup utang di dompet lain. Tanpa utang berarti terpenuhi.
- Tangga 3 memakai `darurat_dihitung` dari [Dana darurat](#dana-darurat). Targetnya dihitung walau tujuan dana darurat belum dibuat. Dengan rata-rata dari 1 atau 2 periode, tangga tetap dinilai dengan catatan "data belum lengkap"; tanpa `N`, "belum bisa dinilai".
- Tangga 4: yang dihitung adalah transfer dari dompet lain ke dompet investasi, dikurangi transfer keluar. Transfer antar dompet investasi, pemasukan, dan penyesuaian di dalamnya tidak dihitung. Kurang dari 3 periode tertutup atau tanpa pendapatan: "belum bisa dinilai".
- Tangga 5: jawabannya dari pertanyaan status keluarga di dana darurat. Belum dijawab berarti "belum bisa dinilai", kecuali tujuan pendidikannya sudah memenuhi syarat. Tujuan yang aktif dan sudah terkumpul penuh dianggap tercapai; tujuan yang dijeda atau diarsipkan tidak dihitung.

**Perbedaan sumber.** Slide resmi menulis dana darurat 3 sampai 6 kali **total pendapatan**. Artikel menulis 3 sampai 6 bulan **pengeluaran** (lajang 3, menikah 4 sampai 5, punya anak 6). ARTA memakai pengeluaran sebagai default agar sama dengan indikator kesehatan, dan pengguna bisa memilih basis pendapatan.

Slide juga menyebut aset likuid stabil 5 sampai 6% per tahun (tangga 3) dan aset bertumbuh 10 sampai 15% per tahun (tangga 4). Itu klaim sumber, bukan jaminan, dan ARTA tidak merekomendasikan produk.

### Status

- **Tangga saat ini** = tangga pertama yang berlaku dan belum terpenuhi. Tangga yang belum bisa dinilai juga menahan di situ. Tangga 7 tidak pernah selesai, jadi selalu ada tangga saat ini.
- Tangga setelahnya boleh ditandai "sudah terpenuhi", tetapi tangga saat ini tidak meloncat.
- Status dihitung ulang dari data terbaru, jadi bisa turun. Tampilkan dengan bahasa netral.
- Data kurang (misalnya belum 3 periode untuk tangga 4): "belum bisa dinilai", bersama data apa yang kurang.

## Rencana alokasi adaptif

Saran untuk periode berjalan. Pengguna bebas mengabaikannya.

```text
I = perkiraan pemasukan
N = perkiraan kebutuhan
C = cicilan berulang dan tagihan ke utang yang tidak dihitung sebagai kebutuhan
W = min(30% × I, max(0, I − N − max(20% × I, C)))     porsi keinginan
S = max(0, I − N − W)                                 porsi tabungan
```

- [`I`](#perkiraan-pemasukan) dan [`N`](#perkiraan-kebutuhan) sama dengan yang dipakai layar lain. Selama gaji belum masuk (`salary_arrived` false), rencananya perkiraan yang menunggu gaji.
- Cicilan dibatasi sisa utangnya. Utang yang diarsipkan tidak dihitung.
- **Tagihan** adalah yang terutang pada awal periode di `credit_card`, `paylater`, atau `online_loan` yang tidak ditandai selalu lunas, tidak dihitung sebagai kebutuhan, dan tidak punya pembayaran berulang. Nominalnya tetap sepanjang periode: membayarnya tidak mengubah rencana dan hanya mengisi `paid` di barisnya, dan belanja baru masuk tagihan periode berikutnya. Penyesuaian saldo dianggap memperbaiki yang sudah terutang.
- Saran berlaku untuk satu periode penuh dan tidak dikurangi uang yang sudah dipindahkan. Karena itu ringkasan periode berjalan ikut dikirim dan ditampilkan di sampingnya.

`N` belum diketahui, atau `I` = 0: tampilkan "belum bisa dihitung". Bila `N > I`, tampilkan "kebutuhan melebihi pendapatan" tanpa nada menghakimi.

`C` diambil dari `S` lebih dulu, di tangga mana pun; kartu atau paylater yang selalu lunas tidak masuk `C`. Utangnya diurutkan dari yang terkecil, dan tagihan memakai alasan `smallest_debt`. Bila `S < C`, tampilkan "cicilan belum tertutup". Sisa `S` dibagi menurut tangga saat ini:

| Tangga | Urutan pembagian `S` |
|---|---|
| 1 | `buffer` sampai `buffer` + `emergency` mencapai Rp10 juta, sisanya ke tujuan |
| 2 | pelunasan utang selain KPR (sisa terkecil dulu), di luar cicilan dan tagihan yang sudah masuk `C` atau `N`; sisanya ke tujuan |
| 3 | `emergency` sampai target, sisanya ke tujuan |
| 4 ke atas | investasi sampai 20% × I, lalu tujuan sesuai estimasi per periode, sisanya investasi |

"Tujuan" di tabel berarti tujuan aktif prioritas 1 lalu 2, selain dana darurat. Di tangga 1 sampai 3 tujuan diisi berurutan sampai targetnya. Di tangga 4 ke atas hanya sebesar estimasinya, jadi tujuan tanpa tenggat tidak mendapat baris.

Tujuan prioritas 3 disarankan diambil dari `W`, sesuai estimasi per periode. Sisa `W`, dan sisa `S` di tangga 1 sampai 3, menjadi baris "sisa", sehingga jumlah baris selalu sama dengan `S` dan `W`. Setiap baris hasil menyertakan tujuan, nominal, dan alasan.

### Yang bisa dipindahkan sekarang

Rencana berlaku untuk satu periode penuh, sedangkan uangnya mungkin belum ada. `now` menyebut batasnya hari ini:

```text
tersedia = saldo dompet harian
         − pemasukan yang sudah masuk tetapi untuk periode berikutnya
         − yang terutang di kartu dan paylater yang selalu lunas
         − kebutuhan yang belum terjadi
sekarang = min(tersedia, S − tabungan yang sudah tercatat)
```

Keduanya tidak pernah di bawah 0. Belanja baru dengan kartu atau paylater tidak mengurangi "tabungan yang sudah tercatat", dan belanja yang langsung dilunasi di periode yang sama tidak menambahnya. Pembayaran kartu yang selalu lunas juga tidak dihitung sebagai tabungan di sini.

### Sisa uang menurut percakapan

Dipakai Tanya ARTA lewat `calculate_money_left`. Periodenya yang berjalan, atau yang berikutnya bila itu yang ditanyakan.

```text
sisa = saldo dompet harian
     − pemasukan yang sudah masuk tetapi untuk periode berikutnya (hanya untuk periode berjalan)
     − tagihan kartu, paylater, dan pinjaman online yang belum dibayar
     − transaksi berulang yang jatuh tempo sampai akhir periode itu
     − kebutuhan hidup lainnya
     − biaya yang disebut pengguna
```

- Tanpa biaya dari pengguna, dan tanpa transaksi berulang untuk keinginan atau utang, hasilnya sama dengan `tersedia` di atas dikurangi tagihan yang belum dibayar. Bedanya hanya bila transaksi berulang yang jatuh tempo lebih besar dari jatah sebulannya, misalnya tagihan tiga bulanan: di sini nominalnya dikurangkan penuh.
- Kebutuhan hidup lainnya adalah [kebutuhan yang belum terjadi](#perkiraan-kebutuhan), setelah bagian selain `L` dikurangi yang jatuh tempo sebagai transaksi berulang. Jatah dari `L` tidak ikut terpotong. Bila `N` belum diketahui, yang dipakai adalah kebutuhan harian yang disebut pengguna. Bila keduanya tidak ada, hasilnya menyebut bahwa kebutuhan hidup belum dikurangkan.
- Kebutuhan harian yang disebut pengguna adalah bagian dari `N`, jadi yang dipakai adalah yang lebih besar. Bila pengguna mengatakan itu sudah semuanya, angka pengguna yang dipakai. Tiap biaya ditulis sebagai baris sendiri, kecuali bila sebagian sudah tercatat: yang tersisa lalu menjadi satu baris.
- Biaya dengan nama sebuah tagihan atau transaksi berulang menggantikan baris itu. Yang sudah tercatat di periode berjalan tidak dikurangkan lagi.
- Tagihan atau langganan dengan nama lain dianggap sama dengan satu-satunya transaksi berulang yang nominalnya sama persis, dan anggapan itu disebut di jawaban. Barang yang dibeli, kebutuhan harian, dan utang tidak dicocokkan menurut nominal.
- Sisa per hari adalah uang bebas di luar kebutuhan harian yang sudah dikurangkan, jadi bukan batas belanja harian.
- Biaya per hari dikalikan jumlah hari yang tersisa, per minggu dibagi 7 lalu dikalikan hari yang sama. Biaya per bulan dihitung satu kali; untuk kebutuhan harian dikurangi kebutuhan harian yang sudah tercatat.
- Untuk periode berikutnya, kebutuhan sampai akhir periode berjalan ikut dikurangkan. Pemasukan yang belum masuk disebut terpisah dan tidak ditambahkan ke sisa.
- Uang di dompet tabungan, cadangan, dan dana darurat hanya ikut bila pengguna memintanya. Utang yang belum jatuh tempo disebut, tetapi tidak dikurangkan.

## Compounding

Simulasi, bukan saldo dan bukan janji.

| Parameter | Default | Batas |
|---|---|---|
| Setoran awal | jumlah saldo dompet investasi yang aktif | ≥ 0 |
| Setoran per bulan | baris investasi di rencana alokasi; 0 di tangga 1 sampai 3 | ≥ 0 |
| Imbal hasil per tahun | 5%, berlabel "asumsi" | 0 sampai 30% |
| Frekuensi | bulanan, setoran di akhir bulan | |
| Durasi | 10 tahun | 1 sampai 40 |
| Inflasi per tahun | 0, opsional | 0 sampai 20% |

```text
r = imbal hasil tahunan ÷ 12,  n = 12 × tahun
FV = P(1+r)^n + PMT × ((1+r)^n − 1) ÷ r        bila r > 0
FV = P + PMT × n                               bila r = 0
nilai_riil = FV ÷ (1 + inflasi)^tahun
```

Hasil yang mencapai Rp1.000 triliun ditolak.

Hasil menampilkan total setoran, hasil pengembangan, nilai akhir, nilai riil, dan tabel per tahun. Selalu disertai catatan bahwa hasil nyata bisa berbeda.

## Aturan untuk AI

AI boleh: menjelaskan pola, merangkum perubahan, menyoroti anggaran atau tujuan, menjelaskan 50/30/20, 7 Tangga, dan compounding, serta membantu mengeksplorasi skenario.

Bila ditanya soal pinjaman, AI menjawab layak dipertimbangkan, tunggu dulu, atau sebaiknya tidak, dengan alasan dari data pengguna dan `knowledge/pinjaman.md`. Patokan cicilan paling banyak sekitar 30% pemasukan adalah patokan umum, bukan hitungan ARTA.

AI tidak boleh: mengarang angka atau transaksi, mengubah data tanpa konfirmasi, menjanjikan keuntungan, menyajikan simulasi sebagai hasil nyata, merekomendasikan produk investasi, atau mengambil keputusan atas nama pengguna.

## Keputusan terbuka dari draf, sekarang ditutup

| # | Pertanyaan | Jawaban |
|---|---|---|
| 1 | Definisi 7 Tangga | [7 Tangga](#7-tangga-ternak-uang) |
| 2 | Klasifikasi transaksi | Empat jenis; kategori dengan kelompok; admin terpisah |
| 3 | Cara menghitung tabungan | Perubahan saldo dompet cadangan, darurat, tujuan, investasi, ditambah penurunan utang yang tidak dihitung sebagai kebutuhan |
| 4 | Ambang status anggaran | Aman < 80%, Hampir 80 sampai 100%, Melebihi > 100% |
| 5 | Target dana darurat | 3 sampai 6 kali basis; default pengeluaran |
| 6 | Default compounding | Bulanan, 5% berlabel asumsi, 10 tahun, inflasi opsional |
