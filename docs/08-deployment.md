# Deployment

API `v0.12.0` terpasang sejak 2026-12-28; web di `https://growth-with-arta.pages.dev`. Berkas yang dipasang ada di [`deploy/`](../deploy/); dokumen ini urutannya. Preflight dijalankan di F1.0, lalu diulang sesaat sebelum deploy karena memori bebas berubah.

## Tempat

VPS 2 vCPU, 4 GB RAM, 20 GB NVMe di Jakarta yang sudah menjalankan stack lain. Caddy milik stack `sela-vps` sudah memegang port 80 dan 443, jadi ARTA **tidak** membawa Caddy sendiri.

- API: `https://arta.191.222.34.92.sslip.io/api/v1`
- Dokumentasi API: `https://arta.191.222.34.92.sslip.io/docs`

## Preflight

Jalankan di VPS sebelum deploy pertama.

```bash
free -h                   # kolom "available" minimal 500 MB
df -h /                   # ruang kosong minimal 3 GB
docker stats --no-stream  # memori tiap container
docker network ls         # harus ada sela-db dan sela-vps_default
```

Pada 2026-12-23 panel penyedia menunjukkan RAM terpakai 86%, kira-kira 550 MB tersisa. Angka panel bisa ikut menghitung cache, jadi yang menentukan adalah `available`. Kalau kurang dari 500 MB, kosongkan memori dulu sebelum deploy.

## Database dan `.env`

Instance Postgres `sela-db` dipakai bersama, dengan database dan peran sendiri. Ambil berkas deploy langsung di VPS:

```bash
mkdir -p /opt/arta && cd /opt/arta
for f in compose.yml setup.sh Caddyfile.arta backup-daily.sh backup-offsite.sh restore-check.sh arta-backup.service arta-backup.timer arta-gagal@.service; do curl -fsSLO "https://raw.githubusercontent.com/Growth-with-ARTA/arta-api/main/deploy/$f"; done
chmod 700 ./*.sh
```

Lalu:

```bash
./setup.sh https://growth-with-arta.pages.dev
```

[`setup.sh`](../deploy/setup.sh) membuat peran, database, dan ekstensi, membuat password database dan kunci JWT secara acak, mencari subnet Caddy, menanyakan email admin dan kunci Brevo, lalu menulis `/opt/arta/.env`. Nilai rahasia tidak ditampilkan. Bila `.env` sudah ada, skrip berhenti tanpa mengubah apa pun.

Cara manualnya, bila skrip tidak dipakai:

```bash
docker exec -it sela-db-postgres-1 psql -U postgres
```

```sql
CREATE ROLE arta_app LOGIN;
\password arta_app
CREATE DATABASE arta OWNER arta_app;
\connect arta
CREATE EXTENSION citext;
CREATE EXTENSION vector;
```

## Image

Jangan build di VPS; disk kecil. GitHub Actions membuat image saat ada tag `v*` dan mendorongnya ke `ghcr.io/growth-with-arta/arta-api`. Nama itu diisi di `ARTA_IMAGE`. Setelah push pertama, ubah visibilitas paket menjadi publik, atau jalankan `docker login ghcr.io` di VPS dengan token `read:packages`.

Cadangan tanpa registry: build di laptop, lalu `docker save` dan `docker load` di VPS.

## Compose (`/opt/arta/compose.yml`)

Berkasnya [`deploy/compose.yml`](../deploy/compose.yml), sudah terunduh di langkah sebelumnya.

> **Nama service harus `arta-api`, jangan `api`.** Stack `sela-vps` sudah punya service `api` di jaringan yang sama dan Caddy meneruskan ke `api:8080`. Dua container bernama `api` membuat sebagian trafiknya nyasar ke ARTA.

## Variabel lingkungan (`/opt/arta/.env`, `chmod 600`)

Ditulis oleh `setup.sh`, kecuali bagian `AI_*` (sejak F5.0). Tanpa `AI_API_KEY`, AI mati dan bagian lain tetap berjalan; variabel `AI_*` lainnya punya nilai bawaan seperti di bawah.

```env
ARTA_IMAGE=ghcr.io/growth-with-arta/arta-api
ARTA_VERSION=v0.12.0
APP_ENV=production
APP_PORT=8080
APP_BASE_URL=https://arta.191.222.34.92.sslip.io
WEB_BASE_URL=https://growth-with-arta.pages.dev
WEB_ORIGINS=https://growth-with-arta.pages.dev
TRUSTED_PROXIES=GANTI-SUBNET-CADDY
ADMIN_EMAIL=GANTI
REGISTRATION_EMAILS_PER_DAY=30
DATABASE_URL=postgres://arta_app:GANTI@sela-postgres:5432/arta?sslmode=disable
DATABASE_MAX_OPEN_CONNS=5
GOMEMLIMIT=200MiB
JWT_ACCESS_SECRET=GANTI-32-KARAKTER-ACAK
JWT_ACCESS_TTL=15m
JWT_REFRESH_TTL=720h
SMTP_HOST=smtp-relay.brevo.com
SMTP_PORT=587
SMTP_USERNAME=GANTI
SMTP_PASSWORD=GANTI
SMTP_FROM=ARTA <GANTI>
AI_BASE_URL=https://openrouter.ai/api/v1
AI_API_KEY=
AI_MODEL=deepseek/deepseek-v4.1-flash-1017
AI_PROVIDER_ORDER=cohere/fp8,cloudflare,inference-net/fp8
AI_MAX_PRICE_PROMPT=0.30
AI_MAX_PRICE_COMPLETION=1.20
AI_GLOBAL_MONTHLY_BUDGET_USD=5
```

`TRUSTED_PROXIES` adalah subnet jaringan yang dipakai bersama Caddy. Tanpa nilai yang benar, semua pengguna tampak berasal dari satu alamat dan berbagi satu batas percobaan. Cari dengan:

```bash
docker network inspect sela-vps_default -f '{{range .IPAM.Config}}{{.Subnet}}{{end}}'
```

F5.2 tidak menambah variabel: model embedding ada di kode. Begitu versinya terpasang dan `AI_API_KEY` terisi, catatan semua akun yang sudah menyetujui AI diindeks dengan sendirinya. Migrasi 13 mematikan persetujuan lama, jadi tiap pengguna menyetujui lagi lebih dulu. Ekstensi `pg_trgm` dipasang oleh migrasi 12; pemilik database boleh memasangnya sendiri.

API menolak menyala di produksi bila variabel akun, email, atau proxy masih kosong.

`WEB_BASE_URL` dipakai untuk tautan di email. `ADMIN_EMAIL` hanya ada di file ini; jangan pernah ditulis di repo.

## Reverse proxy

Tambahkan blok [`deploy/Caddyfile.arta`](../deploy/Caddyfile.arta) (disalin ke `/opt/arta/`) ke Caddyfile **yang sedang dipakai** di VPS. File di server berisi blok milik stack lain yang tidak ada di repo mana pun, jadi **jangan menimpanya dengan salinan dari repo**.

```bash
cd /opt/sela-server/deploy/vps
cp Caddyfile "Caddyfile.bak-arta-$(date -u +%Y%m%d%H%M%S)"
cat /opt/arta/Caddyfile.arta >> Caddyfile
docker cp Caddyfile sela-vps-caddy-1:/tmp/Caddyfile.new
docker exec sela-vps-caddy-1 caddy validate --config /tmp/Caddyfile.new --adapter caddyfile
docker exec sela-vps-caddy-1 caddy reload --config /tmp/Caddyfile.new --adapter caddyfile
```

Berkas `/etc/caddy/Caddyfile` di dalam container bisa tertinggal dari berkas di server, karena mount satu file tidak mengikuti file yang diganti. Yang aktif adalah hasil `reload` terakhir. Sebelum menambah blok, pastikan `/tmp/Caddyfile.new` di container sama dengan berkas di server.

Kalau `validate` gagal, pulihkan dari cadangan dan jangan reload. CORS ditangani API, bukan Caddy. `/docs` disajikan oleh binary Go (file ditanam), karena Caddy bersama tidak punya mount untuk file ARTA.

## Jalankan dan periksa

```bash
cd /opt/arta
docker compose pull
docker compose up -d
docker compose ps
curl -fsS https://arta.191.222.34.92.sslip.io/health/ready
```

Periksa juga bahwa layanan lain di VPS masih menjawab.

**Memperbarui:** jalankan `backup-daily.sh` dan uji hasilnya dengan `restore-check.sh`, ubah `ARTA_VERSION`, lalu ulangi perintah di atas. API dipasang sebelum web dan APK yang membutuhkannya. `docker compose pull` bisa makan beberapa menit; API lama tetap melayani selama itu.

**Rollback:** set `ARTA_VERSION` ke versi sebelumnya, lalu jalankan API saja:

```bash
docker compose up -d --no-deps arta-api
```

Tanpa `--no-deps`, `arta-migrate` versi lama berhenti dengan `no migration found for version ...` dan API tidak menyala (dicoba 2026-12-24, `v0.1.0` di atas skema 5). Migrasi expand-contract membuat API versi lama tetap jalan di skema baru. Pengecualian: `v0.7.0` di atas skema 15 tidak bisa menyimpan insight, karena batas uniknya berganti; bagian lain tetap jalan.

## Akun admin

Tautan verifikasi membuka aplikasi web, jadi akun admin baru bisa dibuat setelah API **dan** web sama-sama hidup, serta `WEB_BASE_URL` sudah diisi. Lakukan segera, sebelum alamat aplikasi dibagikan: daftar dengan alamat `ADMIN_EMAIL`, buka email verifikasi, isi password, lalu masuk. **Setujui pengguna baru** muncul di Akun.

## Backup

Salin `backup-daily.sh`, `backup-offsite.sh`, `restore-check.sh`, `arta-backup.service`, `arta-backup.timer`, dan `arta-gagal@.service` dari [`deploy/`](../deploy/) ke `/opt/arta/`, lalu:

```bash
chmod 700 /opt/arta/*.sh
cp /opt/arta/{arta-backup.service,arta-backup.timer,arta-gagal@.service} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now arta-backup.timer
systemctl start arta-backup.service
ls -l /opt/arta/backups
```

Timer berjalan setiap 02.30 WIB dan menyimpan 14 hari. Uji pemulihannya sekali setelah deploy; skrip memakai database sementara dan tidak menyentuh `arta`:

```bash
/opt/arta/restore-check.sh "$(ls -t /opt/arta/backups/daily-*.dump | head -1)"
```

### Salinan di Google Drive

Sesudah dump harian berhasil, service yang sama menjalankan `backup-offsite.sh`: dump terbaru dienkripsi dengan `age`, dikirim dengan `rclone` ke folder `arta-backup`, lalu salinan yang lebih tua dari 28 hari dihapus permanen. Kalau pengiriman gagal, service berstatus gagal, admin mendapat email ([pemberitahuan](#pemberitahuan)), dan dump di VPS tetap ada.

1. **Kunci.** Di komputer pengelola, di luar folder repo: `age-keygen -o arta-backup.key`. Simpan dua salinan di tempat yang bukan folder backup. Tanpa kunci ini semua salinan di Drive tidak bisa dibuka. Hanya kunci publiknya (`age-keygen -y arta-backup.key`) yang masuk ke `/opt/arta/backup.pub`.
2. **Client ID.** Di Google Cloud Console: aktifkan Google Drive API, buat layar persetujuan dengan cakupan `drive.file` saja, ubah statusnya ke **In production**, lalu buat OAuth client jenis Desktop. Lakukan ini sebelum memberi izin: izin yang dibuat saat status Testing berakhir setelah seminggu. Client ID bawaan `rclone` dihentikan selama 2026.
3. **Izin.** Di VPS, `apt-get install --no-install-recommends age rclone`. Pengelola menjalankan sendiri `rclone config` lewat SSH dengan `-L 53682:127.0.0.1:53682`, menamai remote `gdrive`, dan memilih cakupan `drive.file`. Konfigurasinya di `/opt/arta/rclone.conf` dengan izin 600, dan harus bisa ditulis karena `rclone` memperbarui token di sana.

Biarkan `rclone` membuat folder `arta-backup` sendiri: dengan cakupan `drive.file` ia tidak melihat folder yang dibuat lewat web.

Untuk memulihkan, unduh berkasnya dari Drive dan buka di komputer pengelola, bukan di VPS:

```bash
age -d -i arta-backup.key -o arta.dump daily-TANGGAL.dump.age
PG_CONTAINER=arta-postgres-1 PG_USER=arta deploy/restore-check.sh arta.dump
```

Hapus `arta.dump` sesudahnya.

Salinan lain yang dibuat dengan tangan juga dihapus paling lama 30 hari; kebijakan privasi menjanjikannya. Memulihkan backup juga mengembalikan akun yang dihapus sesudah backup itu dibuat, dan tidak ada catatan akun mana saja, jadi pakai backup terbaru dan beri tahu pengguna.

Backup stack lain tidak mencakup database `arta`.

## Email

Pengirim memakai nama ARTA dan **alamat khusus ARTA**, bukan email atau domain pribadi, karena penerima bisa melihatnya. Kotak surat dan akun Brevo khusus ARTA sudah dibuat; alamatnya diisi di `SMTP_FROM`, kunci SMTP hanya di `.env`. Tanpa domain, Brevo mengganti pengirim Gmail dengan alamat milik Brevo, sehingga email bisa terlihat asing atau masuk spam. IP VPS juga perlu diizinkan di Brevo.

Paket gratis Brevo: [300 email per hari](https://www.brevo.com/features/email-api/), dan [logo Brevo ditempel di footer](https://help.brevo.com/hc/en-us/articles/209429285-Will-my-contacts-know-that-I-m-using-Brevo) (artikelnya membahas kampanye). Sebelum membagikan aplikasi, kirim email uji dan periksa pengirim serta footer: tidak boleh ada alamat rumah, nomor telepon, atau nama pribadi.

### Pelacakan Brevo

Email ARTA berupa teks biasa tanpa gambar pelacak. Diperiksa di Gmail pada email verifikasi produksi (2026-12-25): tautannya langsung ke `growth-with-arta.pages.dev`, tidak lewat Brevo. Di hari yang sama pengelola menyimpan setelan [pelacakan anonim](https://help.brevo.com/hc/en-us/articles/11643306229906-Can-I-anonymize-the-tracking-of-opens-and-clicks-for-my-emails) di **Settings > Automations > Transactional emails > Tracking**. Periksa lagi bila email diubah menjadi HTML: arahkan kursor ke tautannya dan lihat tujuannya.

## Pemberitahuan

Tiga hal dikabarkan tanpa ada yang harus memeriksa server (F8.0):

| Yang terjadi | Yang mengirim | Kapan |
|---|---|---|
| Backup atau pengirimannya ke Google Drive gagal | `arta-gagal@.service`, lewat `OnFailure` di `arta-backup.service` | saat itu juga |
| Jatah AI tinggal 20% atau kurang, atau OpenRouter menolak karena kredit habis | API, ke `ADMIN_EMAIL` | diperiksa tiap jam |
| `/health/ready` tidak menjawab dari luar VPS | GitHub Actions, [`uptime.yml`](../.github/workflows/uptime.yml) | dijadwalkan tiap 30 menit, nyatanya beberapa kali sehari |

**Backup.** Emailnya dikirim `arta-notify`, program kecil di image yang sama, lewat container sendiri, jadi tetap terkirim saat API mati. Image yang berisi `arta-notify` harus terpasang sebelum kedua berkas service disalin. Kalau emailnya gagal terkirim, dicoba lagi tiap lima menit, paling banyak lima kali. Backup yang tidak pernah dimulai, misalnya karena timer dimatikan, tidak dikabarkan.

Menguji jalur emailnya tanpa merusak backup:

```bash
systemctl start arta-gagal@arta-backup.service.service
journalctl -u 'arta-gagal@*' -n 20 --no-pager
```

**Jatah AI.** Yang diperiksa anggaran bulanan (`AI_GLOBAL_MONTHLY_BUDGET_USD`) dan batas kunci OpenRouter (`GET /key`). Satu email per kejadian: tabel `alerts` menyimpan yang sudah dikabarkan, dan barisnya dihapus setelah jatah pulih. Saldo akun OpenRouter tidak bisa dibaca dengan kunci biasa, jadi saldo yang habis baru diketahui setelah satu permintaan ditolak.

**Pemantau.** Dianggap mati setelah tujuh percobaan selama sekitar empat menit gagal. Selama mati, setiap pemeriksaan yang gagal bisa mengirim email lagi. Batasnya:

- GitHub mengirim emailnya ke [akun yang membuat atau terakhir mengubah jadwalnya](https://docs.github.com/en/actions/concepts/workflows-and-actions/notifications-for-workflow-runs), bukan ke `ADMIN_EMAIL`. Pemilik akun itu harus menyalakan email untuk Actions di setelan notifikasi GitHub.
- Jadwal sering terlewat. Pada 25 dan 26 Desember 2026 ia hanya berjalan empat kali dalam sekitar 15 jam, dengan jarak empat sampai tujuh jam. Mati sebentar bisa tidak ketahuan, dan mati lama bisa baru dikabarkan berjam-jam kemudian. Pemantau yang tepat waktu butuh layanan lain dan akun baru; dikesampingkan pengelola 2026-12-27.
- Di repo publik, jadwal [dimatikan setelah 60 hari tanpa aktivitas](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule). Nyalakan lagi di tab Actions.

Mengujinya: tab Actions, Uptime, **Run workflow**, lalu isi alamat yang tidak ada.

## Catatan stack bersama

- `docker compose down` pada stack `sela-vps` akan memperingatkan jaringan masih dipakai ARTA. Itu wajar.
- Memulai ulang `sela-db` memutus ARTA sebentar; API harus mencoba sambung ulang.
- Jangan menjalankan model AI apa pun di VPS.
