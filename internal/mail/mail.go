// Package mail sends plain text email through an SMTP relay.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Message is one outbound email. To must be a bare, validated address.
type Message struct {
	To, Subject, Text string
}

// SMTP sends through one relay. Without a username (Mailpit) it talks plain
// SMTP; with one it insists on STARTTLS before sending the password.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     netmail.Address
}

// Send delivers msg, giving up when ctx ends.
func (s SMTP) Send(ctx context.Context, msg Message) (err error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return err
		}
	}

	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return err
	}
	if s.Username != "" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("mail: relay does not offer STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return err
		}
	}

	if err := client.Mail(s.From.Address); err != nil {
		return err
	}
	if err := client.Rcpt(msg.To); err != nil {
		return err
	}
	body, err := s.encode(msg, time.Now())
	if err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// The relay has accepted the message; a failing QUIT does not undo that.
	_ = client.Quit()
	return nil
}

func (s SMTP) encode(msg Message, now time.Time) ([]byte, error) {
	if strings.ContainsAny(msg.To, "\r\n") {
		return nil, errors.New("mail: line break in recipient")
	}
	_, domain, _ := strings.Cut(s.From.Address, "@")

	var b bytes.Buffer
	for _, header := range [][2]string{
		{"From", s.From.String()},
		{"To", msg.To},
		{"Subject", mime.QEncoding.Encode("utf-8", msg.Subject)},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + domain + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		fmt.Fprintf(&b, "%s: %s\r\n", header[0], header[1])
	}
	b.WriteString("\r\n")
	w := quotedprintable.NewWriter(&b)
	if _, err := w.Write([]byte(strings.ReplaceAll(msg.Text, "\n", "\r\n"))); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
