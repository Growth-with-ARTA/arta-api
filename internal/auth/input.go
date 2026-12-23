package auth

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	minPassword = 10
	maxPassword = 128
	maxName     = 60
)

// NormalizeEmail lower-cases a plain address, or reports false. Only ASCII is
// accepted, so no look-alike letter can ever equal ADMIN_EMAIL.
func NormalizeEmail(input string) (string, bool) {
	email := strings.TrimSpace(input)
	if len(email) > 254 || strings.ContainsFunc(email, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", false
	}
	email = strings.ToLower(email)
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", false
	}
	_, domain, _ := strings.Cut(email, "@")
	return email, strings.Contains(domain, ".")
}

func checkEmail(input string, fields map[string]string) string {
	email, ok := NormalizeEmail(input)
	if !ok {
		fields["email"] = "Tulis alamat email yang lengkap, misalnya budi@example.com."
	}
	return email
}

func checkNewPassword(password string, fields map[string]string) {
	switch n := utf8.RuneCountInString(password); {
	case n < minPassword:
		fields["password"] = "Password minimal 10 karakter."
	case n > maxPassword:
		fields["password"] = "Password maksimal 128 karakter."
	}
}

// checkPassword only stops empty and absurdly long input; whether the password
// is right is for the hash to say.
func checkPassword(password string, fields map[string]string) {
	switch {
	case password == "":
		fields["password"] = "Isi password Anda."
	case utf8.RuneCountInString(password) > maxPassword:
		fields["password"] = "Password maksimal 128 karakter."
	}
}

func checkName(input string, fields map[string]string) string {
	name := strings.TrimSpace(input)
	switch {
	case name == "":
		fields["display_name"] = "Isi nama Anda."
	case utf8.RuneCountInString(name) > maxName:
		fields["display_name"] = "Nama maksimal 60 karakter."
	case strings.ContainsFunc(name, unicode.IsControl):
		fields["display_name"] = "Nama berisi karakter yang tidak didukung."
	}
	return name
}
