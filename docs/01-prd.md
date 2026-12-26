# PRD ARTA

Versi 1.0, 2026-12-23. Dasar implementasi. Menggantikan draf Product Vision, Design Brief, Information Architecture, User Flows, Personas, dan Business Rules.

## 1. Ringkasan

ARTA membantu orang tahu ke mana uangnya pergi, menyusun rencana, dan bertumbuh. Pencatatan dilakukan manual, sistem yang menghitung, dan AI menjelaskan berdasarkan data pengguna sendiri.

> ARTA helps people understand, manage, and grow their financial well-being through adaptive financial planning and AI-powered insights.

## 2. Masalah

1. Orang tahu sisa saldonya, tetapi tidak tahu ke mana uangnya pergi. Uang tersebar di rekening bank, e-wallet, kartu e-money, dan tunai.
2. Biaya kecil seperti admin transfer dan top-up hilang tanpa tercatat.
3. 50/30/20 sering diterapkan kaku, padahal kondisi tiap orang berbeda.
4. Tujuan keuangan tidak diterjemahkan menjadi rencana dan progres yang terukur.
5. Dampak jangka panjang (compounding) sulit dibayangkan.
6. Data transaksi ada, tetapi tidak menjadi insight yang bisa ditindaklanjuti.

## 3. Prinsip produk

1. **Jelas lebih penting daripada lengkap.**
2. **Adaptif, tidak menggurui.** Benchmark bukan aturan universal.
3. **Insight yang bisa ditindaklanjuti.**
4. **Transparan.** Data aktual, estimasi, asumsi, dan saran selalu dibedakan.
5. **Pengguna memegang kendali** atas data dan keputusannya.
6. **Kemajuan, bukan kesempurnaan.** Tidak ada bahasa yang mempermalukan.

ARTA bukan sekadar pencatat pengeluaran, bukan aplikasi investasi, dan bukan penasihat keuangan.

## 4. Pengguna

Siapa saja boleh mendaftar, dan akun baru aktif setelah disetujui admin. Pengguna iOS ikut lewat web.

| Persona | Butuh | Implikasi |
|---|---|---|
| A. Pekerja awal karier | Tahu uang dipakai apa, panduan alokasi sederhana, dana darurat pertama | Input cepat, istilah sederhana, empty state yang mengarahkan |
| B. Pekerja dengan kewajiban | Anggaran per kategori, beberapa tujuan yang bersaing | Prioritas tujuan, perbandingan antar periode |
| C. Surplus besar | Alokasi sesuai kebutuhan nyata, simulasi jangka panjang | Nominal dan persentase, asumsi yang terbuka |

Persona adalah hipotesis dan belum divalidasi lewat riset.

## 5. Sehat secara finansial

ARTA tidak memberi satu skor. Kondisi dibaca dari empat indikator (rumus di [02-domain-rules.md](02-domain-rules.md#indikator-kesehatan)):

1. Surplus per periode.
2. Dana darurat, dalam bulan pengeluaran esensial.
3. Porsi kewajiban tetap terhadap pendapatan.
4. Kelengkapan pencatatan, yaitu seberapa cocok catatan dengan saldo asli.

## 6. Fitur MVP

| ID | Fitur | Selesai bila |
|---|---|---|
| AKUN-1 | Daftar bebas, verifikasi email, masuk, lupa password | Email terkirim lewat Brevo; akun belum bisa masuk sebelum disetujui |
| AKUN-2 | Kelola sesi, ekspor data, hapus akun | Hapus akun menghilangkan data, chat, dan vektor |
| AKUN-3 | Persetujuan pendaftaran: setujui, tolak, cabut akses | Menu hanya tampil di akun admin; admin tidak melihat data keuangan siapa pun |
| DMP-1 | Banyak dompet dengan saldo awal; saldo per dompet dan total | Saldo sama dengan hasil rumus |
| DMP-2 | Cocokkan saldo | Selisih menjadi transaksi penyesuaian |
| DMP-3 | Dompet utang: kartu kredit, paylater, pinjol, cicilan, pinjaman, KPR | Sisa utang tampil terpisah dari uang yang dimiliki |
| TRX-1 | Pemasukan, pengeluaran, transfer dengan biaya admin | Admin terlacak sebagai biaya |
| TRX-2 | Kategori yang bisa diatur, dengan kelompok kebutuhan atau keinginan | |
| TRX-3 | Ubah, hapus dengan urungkan, filter periode, jenis, kategori, dompet | |
| TRX-4 | Pengeluaran biasa selesai dalam 3 langkah: nominal, kategori, simpan | |
| RUT-1 | Transaksi berulang dengan interval hari, minggu, atau bulan | Jatuh tempo dikonfirmasi satu ketuk, tidak tercatat otomatis |
| ANG-1 | Anggaran total dan per kategori, dengan status | |
| TUJ-1 | Tujuan dengan prioritas, progres, kontribusi, estimasi per periode | |
| WAW-1 | Empat indikator kesehatan | |
| WAW-2 | Evaluasi 50/30/20 dan rencana alokasi adaptif | Setiap angka saran punya alasan |
| WAW-3 | 7 Tangga Ternak Uang dengan progres dari data | Atribusi tampil |
| WAW-4 | Simulator compounding | Total setoran dan hasil dipisah, asumsi terlihat |
| WAW-5 | Insight AI berkala per periode | Menyebut periode, temuan, saran, dan batasan |
| AI-1 | Tanya ARTA: percakapan baru atau lanjutan | Angka berasal dari sistem; sumber teks disitasi |
| AI-2 | Persetujuan AI, batas biaya | Tanpa persetujuan, tidak ada data yang dikirim ke model |

## 7. Di luar MVP

- Integrasi rekening bank atau pembacaan mutasi otomatis.
- Transfer uang atau payment gateway. ARTA hanya mencatat.
- Eksekusi atau rekomendasi produk investasi.
- Aplikasi iOS native. Pengguna iOS memakai web yang dipasang ke layar utama.
- Akuntansi multi-mata uang. Nilai asli dalam mata uang lain hanya disimpan sebagai keterangan.

Sesudah MVP, M6 sampai M8 di [roadmap](10-roadmap.md) sudah dirilis, termasuk catat lewat chat dengan konfirmasi. Arah berikutnya adalah [M9: Kebiasaan](11-kebiasaan.md), yang membantu sebelum uang keluar, bukan hanya sesudahnya. Impor mutasi dan dompet bersama keluarga masih usulan.

## 8. Platform

Android (APK, dipasang langsung) dan web (Cloudflare Pages, bisa dipasang sebagai PWA di iOS), responsif dari lebar HP sampai desktop.

Aplikasi bersifat **offline-first**: bisa dibuka dan mencatat tanpa koneksi, lalu menyinkronkan sendiri ([ADR 0009](adr/0009-offline-first-sinkronisasi.md)).

## 9. Ukuran keberhasilan

Untuk pengguna pertama, setelah dua periode pemakaian:

- Mencatat pada minimal 5 hari per minggu.
- Saldo dicocokkan minimal sekali per periode, kelengkapan 90% atau lebih.
- Pertanyaan "ke mana uang saya periode ini?" terjawab dari Beranda tanpa perlu chat.
- Jawaban AI tidak pernah memuat angka yang tidak berasal dari sistem (diuji otomatis).

## 10. Risiko

| Risiko | Penanganan |
|---|---|
| Malas mencatat manual | Input cepat, transaksi berulang, pengingat cocokkan saldo |
| Biaya AI naik karena pengguna lain | Persetujuan admin, kuota per pengguna, batas biaya global |
| Pendaftaran terbuka disalahgunakan | Batas per IP dan per hari; akun belum terverifikasi dihapus setelah 7 hari |
| Data keuangan orang lain (UU PDP) | Persetujuan, isolasi data, ekspor dan hapus akun |
| Kapasitas VPS dipakai bersama | Satu proses, batas memori, preflight sebelum deploy |
| 7 Tangga milik pihak lain | Atribusi, tanpa klaim afiliasi; kriteria ARTA ditandai sebagai interpretasi |

## 11. Perubahan dari draf awal

| Draf | Sekarang |
|---|---|
| Web responsive, native di luar MVP | Flutter Android dan web |
| Neon, Redis, Cloud Run, R2 | Postgres di VPS sendiri; R2 hanya opsi backup |
| Saldo diminta tanpa model uang | Dompet, transfer, biaya admin, penyesuaian, utang |
| "Review" sebelum simpan transaksi | Langsung simpan, ada urungkan |
| 7 Tangga menunggu aturan, compounding opsional | Keduanya masuk MVP dengan aturan final |
| Belum ada rancangan AI | Tool calling untuk angka, RAG untuk teks |
