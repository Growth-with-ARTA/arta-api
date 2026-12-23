package auth

import (
	"errors"
	"fmt"
	"net/http"
	"net/textproto"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// apiError is a failure the client is meant to see.
type apiError struct {
	status     int
	code       string
	message    string
	fields     map[string]string
	retryAfter time.Duration
}

func (e *apiError) Error() string { return e.code }

var (
	errCredentials = &apiError{status: http.StatusUnauthorized, code: "invalid_credentials",
		message: "Email atau password salah."}
	errWrongPassword = &apiError{status: http.StatusUnauthorized, code: "invalid_credentials",
		message: "Password salah.", fields: map[string]string{"password": "Password salah."}}
	errSession = &apiError{status: http.StatusUnauthorized, code: "invalid_session",
		message: "Sesi Anda berakhir. Silakan masuk lagi."}
	errRefreshConflict = &apiError{status: http.StatusConflict, code: "refresh_conflict",
		message: "Sesi sedang diperbarui di tempat lain. Coba lagi."}
	errLink = &apiError{status: http.StatusBadRequest, code: "invalid_token",
		message: "Tautan ini tidak berlaku, sudah dipakai, atau kedaluwarsa."}
	errUnverified = &apiError{status: http.StatusForbidden, code: "email_unverified",
		message: "Email Anda belum diverifikasi."}
	errPending = &apiError{status: http.StatusForbidden, code: "account_pending",
		message: "Akun Anda sedang menunggu persetujuan."}
	errRejected = &apiError{status: http.StatusForbidden, code: "account_rejected",
		message: "Akun ini tidak memiliki akses ke ARTA."}
	// The same answer as an unknown path.
	errNotFound = &apiError{status: http.StatusNotFound, code: "not_found",
		message: "Alamat tidak ditemukan."}
	errAdminAccount = &apiError{status: http.StatusConflict, code: "admin_account",
		message: "Akun admin tidak bisa diubah di sini."}
	errDailyCap = &apiError{status: http.StatusTooManyRequests, code: "registration_quota",
		message: "Kuota pendaftaran hari ini sudah habis. Coba lagi besok.", retryAfter: time.Hour}
)

func invalid(fields map[string]string) error {
	return &apiError{status: http.StatusUnprocessableEntity, code: "validation_failed",
		message: "Periksa lagi isian Anda.", fields: fields}
}

func rateLimited(wait time.Duration) error {
	return &apiError{status: http.StatusTooManyRequests, code: "rate_limited",
		message: "Terlalu banyak percobaan. Tunggu sebentar, lalu coba lagi.", retryAfter: wait}
}

// safeError describes err for the log by type and code. The full text of
// database and SMTP errors can quote addresses and other user data.
func safeError(err error) string {
	var pg *pgconn.PgError
	var smtp *textproto.Error
	switch {
	case errors.As(err, &pg):
		return "postgres " + pg.Code
	case errors.As(err, &smtp):
		return fmt.Sprintf("smtp %d", smtp.Code)
	}
	return fmt.Sprintf("%T", err)
}
