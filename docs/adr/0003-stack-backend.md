# ADR 0003: Stack backend

Status: diterima, 2026-12-23

## Keputusan

- Go 1.27.5 di `go.mod`, versi patch dipatok. Go di laptop tidak perlu diganti: `GOTOOLCHAIN=auto` mengunduh toolchain yang diminta proyek.
- Gin, pgx, `golang-migrate`, GORM untuk CRUD sederhana, SQL eksplisit untuk agregasi keuangan dan pencarian.
- Satu proses `arta-api` berisi HTTP dan worker, ditambah `arta-migrate` sekali jalan.
- Antrean pekerjaan disimpan di Postgres.

## Alasan

Pustaka dan polanya sudah dikenal. Satu proses menghemat memori di VPS bersama.

## Konsekuensi

- Pekerjaan latar berbagi CPU dengan API; pisahkan bila mengganggu.
- Hanya satu replika yang boleh menjalankan penjadwal. Antrean memakai `FOR UPDATE SKIP LOCKED` agar aman bila nanti dipisah.

## Alternatif

`sqlc` menggantikan GORM (lebih aman secara tipe, tetapi satu pola baru); api, worker, scheduler terpisah.
