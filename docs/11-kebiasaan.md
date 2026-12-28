# Rancangan M9: Kebiasaan

Ditulis 2026-12-26. Status: **urutannya disetujui pengelola 2026-12-26**. Status semua fase ada di [roadmap](10-roadmap.md#ringkasan).

## Latar belakang

Sampai `v0.9.0`, ARTA bisa mencatat, menghitung, menilai, dan menjelaskan. Hampir semuanya melihat ke belakang, sesudah uangnya keluar. Tiga masalah belum terjawab:

1. **"Uang saya ke mana?"** Banyak pembelian kecil yang masing-masing wajar menghabiskan sebagian besar gaji. Sepatu, parfum, kabel, dan jaket semuanya masuk kategori "Belanja", jadi jawabannya tetap kabur.
2. **Membeli terasa ringan, membayar terasa berat.** Cicilan menyembunyikan harga penuh. Keputusannya terjadi sebelum transaksi, saat ARTA belum ikut.
3. **Menabung dari sisa.** Setelah cicilan lunas, uang yang bebas mudah habis lagi bila tidak langsung disisihkan saat gajian.

Yang ingin dicapai: pengguna tahu ke mana uangnya pergi, berpikir sebentar sebelum membeli, dan menyisihkan uang sejak hari gajian. Tidak ada yang dilarang atau dihakimi.

## Prinsip dan penerapannya

| Prinsip | Rujukan | Di ARTA |
|---|---|---|
| Perilaku lebih menentukan daripada pengetahuan | *The Psychology of Money* ([ringkasan](https://www.shortform.com/blog/the-psychology-of-money-book/)) | Semua fitur M9 ada di saat keputusan dibuat, bukan materi bacaan baru |
| Kekayaan adalah uang yang tidak dibelanjakan | *The Psychology of Money* ([ulasan](https://yourstory.com/2026/09/lesson-morganhousel-wealth)) | F9.1 mencatat keinginan yang batal dibeli |
| Sisihkan dulu, belanja kemudian | *Rich Dad Poor Dad* ([ringkasan](https://www.shortform.com/blog/pay-yourself-first-rich-dad-poor-dad/)) | F9.2. Tagihan dan cicilan tetap dibayar tepat waktu; saran menunda tagihan tidak diambil |
| Barang bisa terus memakan biaya | *Rich Dad Poor Dad* ([ringkasan](https://www.shortform.com/blog/rich-dad-poor-dad-assets-and-liabilities/)) | Usulan: biaya kepemilikan |
| Bedakan kebutuhan dan keinginan | *Ngomongin Uang* ([ulasan](https://mediaasuransinews.co.id/majalah/mendefinisikan-ulang-kekayaan-versi-anda/)) | Sudah ada di 50/30/20; F9.0 memperjelas isinya |
| Kerjakan berurutan: cadangan, utang, dana darurat, investasi | [7 Tangga Ternak Uang](02-domain-rules.md#7-tangga-ternak-uang) | Tetap dipakai. F9.2 mengisi tangga yang sedang dikerjakan |
| Hasil berkembang bersama waktu | [Compounding](02-domain-rules.md#compounding) | Simulator sudah ada dan cukup |
| Hindari riba | Keyakinan pengguna | Bunga dan biaya pinjaman ditampilkan apa adanya. ARTA tidak memberi fatwa |

Rujukan di atas adalah ringkasan pihak lain, bukan teks bukunya. ARTA mengambil gagasannya dan tidak mengutip isinya di aplikasi.

## Yang berubah dari rancangan sebelumnya

| Rancangan | Keputusan | Alasan |
|---|---|---|
| Model uang, dompet, transfer, cocokkan saldo | Tetap | Dasar semua angka |
| 7 Tangga, 50/30/20, rencana alokasi | Tetap, tidak ditambah | Aturannya cukup; yang kurang adalah ajakan bertindak |
| Catat lewat chat | Tetap | Mencatat harus makin ringan |
| Dua kolom "Saat ini" dan "Alasan" di tujuan | **Diganti** F9.1 | Tujuan aktif masuk rencana alokasi, sedangkan keinginan yang masih dipikirkan belum boleh |
| Layar jalan keluar utang | **Tidak dikerjakan sekarang** | Dompet utang, Tangga 2, dan urutan pelunasan di rencana alokasi sudah cukup |
| Memisahkan database (F8.2) | **Ditunda** | Uji beban belum menunjukkan perlu, dan butuh server berbayar |
| Domain sendiri, dompet keluarga | Tetap usulan | Tidak menjawab ketiga masalah di atas |
| Impor mutasi | Usulan terdepan setelah M9 | Satu-satunya cara menjawab bulan-bulan yang tidak tercatat |

## F9.0 Ke mana uang saya

**Kategori.** "Belanja" dipecah menjadi Pakaian dan Aksesori, Gadget dan Elektronik, Perawatan Diri, dan Rumah dan Perabot. Semuanya kelompok keinginan, dan kelompoknya bisa diubah seperti biasa.

- Akun baru langsung mendapat keempatnya, dan "Belanja" tetap ada untuk sisanya.
- Akun lama ditawari sekali: "Pecah Belanja?". Tidak ada migrasi yang mengubah data pengguna tanpa diminta.
- Transaksi lama tetap di "Belanja" sampai pengguna memindahkannya. Beberapa transaksi bisa dipilih dan dipindah sekaligus.
- Anggaran "Belanja" tetap hanya menghitung "Belanja". Tawaran tadi menyebutkannya, karena realisasinya akan tampak turun.
- Lembar Catat menaruh kategori yang sering dipakai di depan, supaya tetap [tiga langkah](01-prd.md#6-fitur-mvp).

**Layar "Ke mana uang saya"**, dibuka dari kartu di Beranda. Isinya, untuk satu periode:

1. Pengeluaran per kategori: jumlah uang, berapa kali, dan perubahan dari periode sebelumnya.
2. **Kecil tetapi sering:** pengeluaran paling besar sebatas "kecil" yang muncul minimal 3 kali, dikelompokkan menurut merchant, atau kategori bila merchant kosong. Batas kecil adalah 1% rata-rata pendapatan, dan minimal Rp50.000 ([aturannya](02-domain-rules.md#ke-mana-uang-pergi)). Batas bawahnya ditambahkan saat dikerjakan: dengan pendapatan Rp3.000.000, 1% hanya Rp30.000 dan banyak jajan akan terlewat.
3. **Belum tercatat:** selisih dari cocokkan saldo, supaya pengguna tahu seberapa lengkap jawabannya.

Contoh fiktif: "Kopi, 14 kali, Rp310.000".

**Batasnya.** Layar ini menjawab untuk uang yang tercatat. Bulan-bulan sebelum memakai ARTA butuh impor mutasi.

## F9.1 Jeda beli

Tempat menaruh keinginan sebelum menjadi pembelian.

| Isian | Wajib | Contoh fiktif |
|---|---|---|
| Yang diinginkan | ya | Sepeda lipat baru |
| Harga penuh | ya | Rp4.000.000 |
| Yang dipakai sekarang | tidak | Sepeda lama, rem aus |
| Biaya memperbaiki | tidak | Rp250.000 |
| Alasan | tidak | Dipakai ke kantor tiap hari |
| Lama menunggu | ya | 7, 14, atau 30 hari |

Lama menunggu bawaannya 7 hari, atau 30 hari bila harganya minimal 10% rata-rata pendapatan. Pengguna bebas mengubahnya.

Kartunya menampilkan yang sekarang di samping yang diinginkan, harga memperbaiki di samping harga baru, dan harga penuh sebagai persentase rata-rata pendapatan. Cicilan per bulan tidak ditampilkan. ARTA tidak menulis "jangan beli".

Setelah waktunya habis, Beranda (dan notifikasi Android) bertanya apakah masih ingin:

| Pilihan | Akibatnya |
|---|---|
| Beli | Lembar Catat terbuka dengan isian terisi |
| Tabung dulu | Menjadi tujuan prioritas Keinginan, lalu masuk rencana alokasi |
| Tunggu lagi | Waktu baru |
| Batal beli | Masuk jumlah "Batal beli" |

"Batal beli" menjumlahkan harga keinginan yang dibatalkan. Labelnya "perkiraan", dan angkanya tidak pernah masuk total uang, tabungan, atau simulator, karena uangnya belum tentu ada.

**Data.** Tabel baru `wishes`, terpisah dari `goals`, ikut sinkronisasi, ekspor, dan hapus akun. Keinginan tidak dikirim ke AI di versi pertama, karena alasannya bisa pribadi dan teks persetujuan belum menyebutnya.

**Ditambahkan saat dikerjakan.**

- Keputusan boleh diambil sebelum waktunya lewat "Putuskan sekarang", karena keinginan bisa berubah menjadi kebutuhan.
- "Beli" baru dianggap dibeli setelah transaksinya disimpan. Menutup lembar Catat tidak mengubah apa pun.
- Yang sudah dibeli atau batal bisa dipikirkan lagi.

## F9.2 Hari gajian

Setelah pemasukan berkategori Gaji dicatat, atau gaji berulang dikonfirmasi, muncul satu lembar: "Sisihkan dulu?".

- Nominalnya dari porsi tabungan di [rencana alokasi](02-domain-rules.md#rencana-alokasi-adaptif), dengan tujuan sesuai tangga saat ini.
- Bila rencana belum bisa dihitung atau perangkat sedang offline, pakai nominal terakhir, atau pengguna mengisi sendiri.
- Bila dompet cadangan belum ada, lembarnya menawarkan untuk membuatnya.
- Yang tersimpan adalah transfer biasa. **ARTA hanya mencatat**, jadi lembarnya mengingatkan untuk memindahkan uangnya di aplikasi bank.
- Bisa dilewati, dan hanya muncul sekali per periode.

Yang diputuskan saat dikerjakan:

- Nominalnya satu baris pertama porsi tabungan yang bukan cicilan rutin: cadangan, pelunasan utang, dana darurat, atau investasi. Porsi tabungan penuh tidak dipakai, karena di dalamnya ada cicilan dan beberapa tujuan sekaligus.
- Rencana tidak dikurangi uang yang sudah dipindahkan, jadi tabungan yang sudah tercatat di periode itu ikut disebutkan.
- Dompet yang belum ada dibuat bersama transfernya dalam satu ketukan.
- "Sekali per periode" dihitung per perangkat, juga bila lembarnya dilewati. Gaji dari periode lalu dan yang memakai "Saldo tetap" tidak memunculkannya.
- Gaji dikenali dari nama kategorinya: yang memuat kata gaji, gajian, upah, honor, honorarium, salary, payroll, atau payday. Nama lain tidak memunculkan lembar ini.

## F9.3 Tombol mata

Satu tombol di kartu Total uang menyamarkan nominal di seluruh aplikasi menjadi `Rp••••••`, dengan jumlah titik yang selalu sama.

- Pilihannya diingat di perangkat. Bawaannya terlihat.
- Tersamar: saldo, transaksi, anggaran, tujuan, utang, angka grafik keuangan, draf, serta nominal di jawaban Tanya ARTA, insight, dan notifikasi.
- Tetap terlihat: nama, tanggal, persentase, harga pasar, dan nominal yang sedang diketik.
- Pembaca layar menyebut "nominal disembunyikan".
- Ini melindungi dari orang yang melirik, bukan dari orang yang memegang HP. Kunci sidik jari adalah fitur lain.

Penyamaran dibuat di satu tempat, dan tes menjaga supaya tidak ada layar yang terlewat.

Yang diputuskan saat dikerjakan:

- Isian yang sudah terisi, seperti saat mengubah transaksi, ikut tersamar sampai disentuh untuk diketik.
- Di teks bebas, yang disamarkan adalah angkanya: "Rp1.500.000", "18rb", "1,5 juta", "25000". Nominal dengan kata juga, seperti "dua juta lima ratus ribu" dan "sejuta"; tanpa ribu, juta, atau miliar, seperti "lima ratus perak", masih terlihat.
- Isi notifikasi memang tidak pernah menyebut nominal, jadi tidak ada yang perlu disamarkan.
- Pilihannya tetap berlaku setelah keluar dari akun.
- Selain di Beranda, ada tab mata di tepi kanan setiap layar yang memuat nominal (diminta pengelola 2026-12-26). Di tepi ia hanya digeser naik turun; ketukan atau tarikan ke tengah mengeluarkannya menjadi tombol melayang, dan hanya tombol itu yang menyamarkan nominal. Dilempar ke tepi, ia menempel lagi (`v0.10.1`).

## Risiko dan ukuran berhasil

**Risiko utama: semua ini bergantung pada kebiasaan mencatat.** Bila catatannya bolong, F9.0 menjawab salah dengan rapi. Karena itu "belum tercatat" selalu tampil, dan fase berikutnya baru dimulai setelah fase sebelumnya dipakai.

Setelah dua periode pemakaian, melengkapi [ukuran di PRD](01-prd.md#9-ukuran-keberhasilan):

- Mencatat minimal 5 hari per minggu.
- "Ke mana uang saya?" terjawab dari Beranda tanpa chat, dengan kelengkapan minimal 90%.
- Setidaknya satu keinginan melewati masa tunggu sampai diputuskan.
- Uang disisihkan paling lambat 2 hari setelah gaji dicatat.

Bila mencatat minimal 5 hari per minggu tidak tercapai, impor mutasi didahulukan daripada fitur baru.

Rumus dan batas di dokumen ini pindah ke [aturan domain](02-domain-rules.md) dalam commit yang sama dengan kodenya.
