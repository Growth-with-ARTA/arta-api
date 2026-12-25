// Command notify mails the admin that a service on the server failed. systemd
// runs it (deploy/arta-gagal@.service), so it works while the API is down.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"arta-api/internal/config"
	"arta-api/internal/mail"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "notify:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: arta-notify UNIT")
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	if cfg.AdminEmail == "" {
		return errors.New("ADMIN_EMAIL is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return mail.SMTP{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort,
		Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.SMTPFrom,
	}.Send(ctx, message(cfg.AdminEmail, args[0]))
}

func message(to, unit string) mail.Message {
	what, text := "Gagal di server ARTA: "+unit, ""
	if unit == "arta-backup.service" {
		what = "Backup ARTA gagal"
		text = `Backup harian atau pengirimannya ke Google Drive gagal. Data yang dipakai aplikasi tidak terpengaruh, tetapi salinan hari ini mungkin tidak ada.

`
	}
	return mail.Message{To: to, Subject: what, Text: `Halo,

` + text + `Lihat sebabnya di server:

journalctl -u ` + unit + ` -n 50 --no-pager

Setelah diperbaiki, jalankan lagi:

systemctl start ` + unit + `

ARTA
`}
}
