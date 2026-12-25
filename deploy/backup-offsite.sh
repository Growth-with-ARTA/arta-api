#!/usr/bin/env bash
# Mengirim dump terbaru ke Google Drive, dienkripsi sebelum keluar dari VPS.
# Dijalankan arta-backup.service sesudah backup-daily.sh. Kunci pembukanya
# tidak ada di VPS, jadi dari sini salinan itu tidak bisa dibaca kembali.
set -euo pipefail
umask 077

dir=${BACKUP_DIR:-/opt/arta/backups}
key=${BACKUP_PUBLIC_KEY:-/opt/arta/backup.pub}
remote=${BACKUP_REMOTE:-gdrive:arta-backup}
export RCLONE_CONFIG=${RCLONE_CONFIG:-/opt/arta/rclone.conf}

dumps=("$dir"/daily-*.dump)
dump=${dumps[-1]}
test -s "$dump"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
out=$tmp/$(basename "$dump").age
age -R "$key" -o "$out" "$dump"
rclone copy "$out" "$remote"
# Kebijakan privasi menjanjikan paling lama 30 hari. Jalan sekali sehari, jadi
# batasnya 28. Tanpa tempat sampah, karena isinya masih bertahan 30 hari lagi.
rclone delete "$remote" --include 'daily-*.dump.age' --min-age 28d --drive-use-trash=false
echo "Terkirim: $(basename "$out")"
