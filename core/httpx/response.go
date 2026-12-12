package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
)

type envelope struct {
	Data any `json:"data"`
}

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code      apperrors.Code     `json:"code"`
	Message   string             `json:"message"`
	RequestID string             `json:"request_id,omitempty"`
	Details   []apperrors.Detail `json:"details,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, data any) {
	payload, err := json.Marshal(envelope{Data: data})
	if err != nil {
		slog.Default().Error("httpx: encode response", "error", err)
		writeEncodingFailure(w)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
	_, _ = w.Write([]byte("\n"))
}

func writeEncodingFailure(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte(`{"error":{"code":"internal_error","message":"Internal error"}}`))
	_, _ = w.Write([]byte("\n"))
}

func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

func NotFound(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, apperrors.NotFound("Resource not found"))
}

func MethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, apperrors.New(apperrors.CodeMethodNotAllowed, ""))
}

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

	if w.Header().Get("Retry-After") == "" {
		switch status {
		case http.StatusServiceUnavailable:
			w.Header().Set("Retry-After", "5")
		case http.StatusGatewayTimeout:
			w.Header().Set("Retry-After", "1")
		}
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
