// Package httpx holds the HTTP router, middleware and the shared error format.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/textproto"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
)

// Error is a failure the client is meant to see.
type Error struct {
	Status     int
	Code       string
	Message    string
	Fields     map[string]string
	RetryAfter time.Duration
	// Current is the row as it is now, for a change made to an older version.
	Current any
}

func (e *Error) Error() string { return e.Code }

// ErrNotFound is the answer for an unknown path, and for anything that belongs
// to someone else.
var ErrNotFound = &Error{Status: http.StatusNotFound, Code: "not_found", Message: "Alamat tidak ditemukan."}

// Invalid reports the fields that have to change, each with its message.
func Invalid(fields map[string]string) error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "validation_failed",
		Message: "Periksa lagi isian Anda.", Fields: fields}
}

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// Fail stops the request with the error format of the API contract:
// {"error": {"code": "...", "message": "...", "fields": {...}}}.
func Fail(c *gin.Context, status int, code, message string, fields map[string]string) {
	c.AbortWithStatusJSON(status, gin.H{"error": errorBody{Code: code, Message: message, Fields: fields}})
}

// Answer writes out, or err in the API format.
func Answer(c *gin.Context, log *slog.Logger, status int, out any, err error) {
	var failure *Error
	switch {
	case err == nil && out == nil:
		c.Status(status)
	case err == nil:
		c.JSON(status, out)
	case errors.As(err, &failure):
		if failure.RetryAfter > 0 {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(failure.RetryAfter.Seconds()))))
		}
		if failure.Current != nil {
			c.AbortWithStatusJSON(failure.Status, gin.H{
				"error":   errorBody{Code: failure.Code, Message: failure.Message},
				"current": failure.Current,
			})
			return
		}
		Fail(c, failure.Status, failure.Code, failure.Message, failure.Fields)
	default:
		log.Error("request failed", "route", c.FullPath(), "error", SafeError(err))
		Fail(c, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan di server.", nil)
	}
}

const maxBody = 16 << 10

// Handle reads the JSON body, does the work and writes the answer.
func Handle[In any](log *slog.Logger, work func(*gin.Context, In) (int, any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in In
		body := http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
		if err := json.NewDecoder(body).Decode(&in); err != nil {
			Fail(c, http.StatusBadRequest, "invalid_json", "Permintaan tidak bisa dibaca.", nil)
			return
		}
		status, out, err := work(c, in)
		Answer(c, log, status, out, err)
	}
}

// SafeError describes err for the log by type and code. The full text of
// database and SMTP errors can quote addresses and other user data.
func SafeError(err error) string {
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
