package auth

import (
	"net/http"
	"time"

	"arta-api/internal/httpx"
)

var (
	errCredentials = &httpx.Error{Status: http.StatusUnauthorized, Code: "invalid_credentials",
		Message: "Email atau password salah."}
	errWrongPassword = &httpx.Error{Status: http.StatusUnauthorized, Code: "invalid_credentials",
		Message: "Password salah.", Fields: map[string]string{"password": "Password salah."}}
	errSession = &httpx.Error{Status: http.StatusUnauthorized, Code: "invalid_session",
		Message: "Sesi Anda berakhir. Silakan masuk lagi."}
	errRefreshConflict = &httpx.Error{Status: http.StatusConflict, Code: "refresh_conflict",
		Message: "Sesi sedang diperbarui di tempat lain. Coba lagi."}
	errLink = &httpx.Error{Status: http.StatusBadRequest, Code: "invalid_token",
		Message: "Tautan ini tidak berlaku, sudah dipakai, atau kedaluwarsa."}
	errUnverified = &httpx.Error{Status: http.StatusForbidden, Code: "email_unverified",
		Message: "Email Anda belum diverifikasi."}
	errPending = &httpx.Error{Status: http.StatusForbidden, Code: "account_pending",
		Message: "Akun Anda sedang menunggu persetujuan."}
	errRejected = &httpx.Error{Status: http.StatusForbidden, Code: "account_rejected",
		Message: "Akun ini tidak memiliki akses ke ARTA."}
	errAdminAccount = &httpx.Error{Status: http.StatusConflict, Code: "admin_account",
		Message: "Akun admin tidak bisa diubah di sini."}
	errAdminDelete = &httpx.Error{Status: http.StatusConflict, Code: "admin_account",
		Message: "Akun admin tidak bisa dihapus dari aplikasi."}
	errDailyCap = &httpx.Error{Status: http.StatusTooManyRequests, Code: "registration_quota",
		Message: "Kuota pendaftaran hari ini sudah habis. Coba lagi besok.", RetryAfter: time.Hour}
)

func rateLimited(wait time.Duration) error {
	return &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited",
		Message: "Terlalu banyak percobaan. Tunggu sebentar, lalu coba lagi.", RetryAfter: wait}
}
