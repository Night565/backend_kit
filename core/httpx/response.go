// Package httpx contains the HTTP infrastructure shared by applications and
// modules: a server with graceful shutdown, common middleware, the JSON
// response contract and health endpoints.
//
// Modules expose plain net/http handlers; this package never requires a module
// to depend on chi.
package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
)

// envelope wraps successful responses in a consistent shape.
type envelope struct {
	Data any `json:"data"`
}

// errorEnvelope is the stable error contract from the technical specification.
type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code      apperrors.Code     `json:"code"`
	Message   string             `json:"message"`
	RequestID string             `json:"request_id,omitempty"`
	Details   []apperrors.Detail `json:"details,omitempty"`
}

// WriteJSON writes a successful response as {"data": ...}.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(envelope{Data: data}); err != nil {
		slog.Default().Error("httpx: encode response", "error", err)
	}
}

// NoContent writes a 204 response without a body.
func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// NotFound writes the standard 404 response for an unknown route.
func NotFound(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, apperrors.NotFound("Resource not found"))
}

// MethodNotAllowed writes the standard 405 response for a known route with an
// unsupported method.
func MethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, apperrors.New(apperrors.CodeMethodNotAllowed, ""))
}

// WriteError writes an error response using the application error contract.
// Internal errors are logged with their cause; clients only receive a safe
// message and the request ID.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	appErr, ok := apperrors.From(err)
	if !ok {
		appErr = apperrors.Internal(err)
	}

	status := apperrors.Status(appErr.Code)
	requestID := logger.RequestID(r.Context())

	if status >= http.StatusInternalServerError {
		logger.FromContext(r.Context()).Error("request failed",
			"code", string(appErr.Code),
			"error", err,
			"cause", appErr.Cause(),
		)
	}

	body := errorEnvelope{Error: errorPayload{
		Code:      appErr.Code,
		Message:   appErr.Message,
		RequestID: requestID,
		Details:   appErr.Details,
	}}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if encErr := json.NewEncoder(w).Encode(body); encErr != nil {
		logger.FromContext(r.Context()).Error("httpx: encode error response", "error", encErr)
	}
}
