// Package httpx holds the HTTP router, middleware and the shared error format.
package httpx

import "github.com/gin-gonic/gin"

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
