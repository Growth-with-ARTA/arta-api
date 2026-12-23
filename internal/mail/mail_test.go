package mail

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"strings"
	"testing"
	"time"
)

var from = netmail.Address{Name: "ARTA", Address: "noreply@arta.invalid"}

func TestEncode(t *testing.T) {
	link := "http://localhost:8081/#/verifikasi?token=" + strings.Repeat("a", 90)
	raw, err := SMTP{From: from}.encode(Message{
		To: "budi@example.com", Subject: "Verifikasi – ARTA\r\nBcc: x@example.com", Text: "Halo,\n\n" + link + "\n",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	msg, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Bcc") != "" {
		t.Fatal("subject injected a header")
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || !strings.HasPrefix(subject, "Verifikasi – ARTA") {
		t.Fatalf("subject = %q, %v", subject, err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if err != nil || !strings.Contains(string(body), link) {
		t.Fatalf("link did not survive: %q, %v", body, err)
	}

	if _, err := (SMTP{From: from}).encode(Message{To: "a@example.com\r\nBcc: b@example.com"}, time.Now()); err == nil {
		t.Fatal("line break in recipient accepted")
	}
}

// A relay that offers no STARTTLS must never see the password.
func TestSendRefusesPasswordWithoutTLS(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	seen := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = io.WriteString(conn, "220 relay ready\r\n")
		var all strings.Builder
		scanner := bufio.NewScanner(conn)
		for scanner.Scan() {
			all.WriteString(scanner.Text() + "\n")
			_, _ = io.WriteString(conn, "250 relay\r\n")
		}
		seen <- all.String()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	port := listener.Addr().(*net.TCPAddr).Port
	err = SMTP{Host: "127.0.0.1", Port: port, Username: "user", Password: "hunter2", From: from}.
		Send(ctx, Message{To: "budi@example.com", Subject: "x", Text: "x"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("err = %v", err)
	}
	if got := <-seen; strings.Contains(got, "AUTH") {
		t.Fatalf("relay saw %q", got)
	}
}
