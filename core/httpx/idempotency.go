package httpx

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
)

const (
	defaultIdempotencyHeader = "Idempotency-Key"
	IdempotencyReplayHeader  = "Idempotent-Replayed"

	defaultIdempotencyCleanupTimeout = 5 * time.Second
)

type IdempotencyRecord struct {
	Fingerprint string
	Attempt     string
	InProgress  bool
	Status      int
	Header      http.Header
	Body        []byte
	ExpiresAt   time.Time
}

type IdempotencyStore interface {
	Begin(ctx context.Context, key, fingerprint string, ttl time.Duration) (IdempotencyRecord, bool, error)
	Complete(ctx context.Context, key string, record IdempotencyRecord, ttl time.Duration) error
	Abort(ctx context.Context, key, attempt string) error
}

type IdempotencyConfig struct {
	Store           IdempotencyStore
	HeaderName      string
	TTL             time.Duration
	CleanupTimeout  time.Duration
	Methods         map[string]bool
	RequireKey      bool
	MaxRequestBody  int64
	MaxResponseBody int64
	Skip            func(*http.Request) bool
	KeyFunc         func(*http.Request, string) string
	Observe         func(IdempotencyEvent)
}

type IdempotencyEvent struct {
	Outcome string
	Err     error
}

const (
	IdempotencyOutcomeSkipped      = "skipped"
	IdempotencyOutcomeMissingKey   = "missing_key"
	IdempotencyOutcomeInvalidKey   = "invalid_key"
	IdempotencyOutcomeRequestError = "request_error"
	IdempotencyOutcomeStoreError   = "store_error"
	IdempotencyOutcomeConflict     = "conflict"
	IdempotencyOutcomeInProgress   = "in_progress"
	IdempotencyOutcomeReplayed     = "replayed"
	IdempotencyOutcomeServerError  = "server_error"
	IdempotencyOutcomeOversized    = "oversized"
	IdempotencyOutcomeStored       = "stored"
)

func Idempotency(cfg IdempotencyConfig) (func(http.Handler) http.Handler, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("httpx: idempotency store is required")
	}
	if cfg.HeaderName == "" {
		cfg.HeaderName = defaultIdempotencyHeader
	}
	if cfg.TTL <= 0 {
		cfg.TTL = 24 * time.Hour
	}
	if cfg.CleanupTimeout <= 0 {
		cfg.CleanupTimeout = defaultIdempotencyCleanupTimeout
	}
	if cfg.Methods == nil {
		cfg.Methods = map[string]bool{
			http.MethodPost:   true,
			http.MethodPatch:  true,
			http.MethodDelete: true,
		}
	}
	if cfg.MaxRequestBody <= 0 {
		cfg.MaxRequestBody = DefaultMaxBodyBytes
	}
	if cfg.MaxResponseBody <= 0 {
		cfg.MaxResponseBody = 1 << 20
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			observe := func(outcome string, err error) {
				if cfg.Observe != nil {
					cfg.Observe(IdempotencyEvent{Outcome: outcome, Err: err})
				}
			}

			if !cfg.Methods[r.Method] {
				next.ServeHTTP(w, r)
				return
			}
			if cfg.Skip != nil && cfg.Skip(r) {
				observe(IdempotencyOutcomeSkipped, nil)
				next.ServeHTTP(w, r)
				return
			}

			key := strings.TrimSpace(r.Header.Get(cfg.HeaderName))
			if key != "" && cfg.KeyFunc != nil {
				key = strings.TrimSpace(cfg.KeyFunc(r, key))
			}
			if key == "" {
				if cfg.RequireKey {
					observe(IdempotencyOutcomeMissingKey, nil)
					WriteError(w, r, apperrors.InvalidRequest(cfg.HeaderName+" header is required"))
					return
				}
				observe(IdempotencyOutcomeSkipped, nil)
				next.ServeHTTP(w, r)
				return
			}
			if !validIdempotencyKey(key) {
				observe(IdempotencyOutcomeInvalidKey, nil)
				WriteError(w, r, apperrors.InvalidRequest(cfg.HeaderName+" header is invalid"))
				return
			}

			body, err := readRequestBody(w, r, cfg.MaxRequestBody)
			if err != nil {
				observe(IdempotencyOutcomeRequestError, err)
				WriteError(w, r, err)
				return
			}

			fingerprint := requestFingerprint(r, body)
			record, created, err := cfg.Store.Begin(r.Context(), key, fingerprint, cfg.TTL)
			if err != nil {
				observe(IdempotencyOutcomeStoreError, err)
				WriteError(w, r, apperrors.Internal(err))
				return
			}

			if !created {
				if record.Fingerprint != fingerprint {
					observe(IdempotencyOutcomeConflict, nil)
					WriteError(w, r, apperrors.Conflict("Idempotency key was reused with a different request"))
					return
				}
				if record.InProgress {
					observe(IdempotencyOutcomeInProgress, nil)
					WriteError(w, r, apperrors.Conflict("Request with this idempotency key is already in progress"))
					return
				}
				observe(IdempotencyOutcomeReplayed, nil)
				replay(w, record)
				return
			}

			completed := false
			defer func() {
				if completed {
					return
				}
				cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), cfg.CleanupTimeout)
				defer cancel()
				if err := cfg.Store.Abort(cleanupCtx, key, record.Attempt); err != nil {
					observe(IdempotencyOutcomeStoreError, err)
					logger.FromContext(r.Context()).Error("idempotency store abort failed", "error", err)
				}
			}()

			capture := newCaptureWriter(w, cfg.MaxResponseBody)
			next.ServeHTTP(capture, r)

			status := capture.Status()
			if transientIdempotencyStatus(status) {
				observe(IdempotencyOutcomeServerError, nil)
				capture.Commit()
				return
			}

			if capture.Overflowed() {
				observe(IdempotencyOutcomeOversized, nil)
				logger.FromContext(r.Context()).Warn("idempotent response exceeded buffer and was not stored",
					"status", status,
					"method", r.Method,
					"path", r.URL.Path,
				)
				return
			}

			record = IdempotencyRecord{
				Fingerprint: fingerprint,
				Attempt:     record.Attempt,
				Status:      status,
				Header:      capture.SnapshotHeader(),
				Body:        capture.SnapshotBody(),
			}
			completeCtx, completeCancel := context.WithTimeout(context.WithoutCancel(r.Context()), cfg.CleanupTimeout)
			err = cfg.Store.Complete(completeCtx, key, record, cfg.TTL)
			completeCancel()
			if err != nil {
				observe(IdempotencyOutcomeStoreError, err)
				logger.FromContext(r.Context()).Error("idempotency store completion failed", "error", err)
			} else {
				observe(IdempotencyOutcomeStored, nil)
			}
			completed = true
			capture.Commit()
		})
	}, nil
}

func transientIdempotencyStatus(status int) bool {
	switch status {
	case http.StatusPreconditionFailed, http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests:
		return true
	}
	return status >= http.StatusInternalServerError
}

func readRequestBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}

	reader := io.LimitReader(r.Body, limit+1)
	body, err := io.ReadAll(reader)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if stderrors.As(err, &maxBytesErr) {
			return nil, apperrors.PayloadTooLarge("")
		}
		return nil, apperrors.InvalidRequest("Unable to read request body").WithCause(err)
	}
	if int64(len(body)) > limit {
		return nil, apperrors.PayloadTooLarge("")
	}

	r.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}

func requestFingerprint(r *http.Request, body []byte) string {
	hash := sha256.New()
	hash.Write([]byte(r.Method))
	hash.Write([]byte{'\n'})
	hash.Write([]byte(r.URL.EscapedPath()))
	hash.Write([]byte{'\n'})
	hash.Write([]byte(r.URL.RawQuery))
	hash.Write([]byte{'\n'})
	hash.Write(body)
	return hex.EncodeToString(hash.Sum(nil))
}

func validIdempotencyKey(key string) bool {
	if len(key) == 0 || len(key) > 255 {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}
	return true
}

func replay(w http.ResponseWriter, record IdempotencyRecord) {
	for name, values := range record.Header {
		if isReplayableHeader(name) {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
	}
	w.Header().Set(IdempotencyReplayHeader, "true")
	status := record.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(record.Body)
}

func isReplayableHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Content-Length", "Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Date",
		"Set-Cookie", "Set-Cookie2", "Clear-Site-Data", "Strict-Transport-Security":
		return false
	default:
		return true
	}
}

func newAttemptID() (string, error) {
	var buffer [16]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return "", fmt.Errorf("httpx: generate idempotency attempt: %w", err)
	}
	return hex.EncodeToString(buffer[:]), nil
}

type captureWriter struct {
	real     http.ResponseWriter
	header   http.Header
	status   int
	buffer   bytes.Buffer
	limit    int64
	overflow bool
	spilled  bool
}

func newCaptureWriter(w http.ResponseWriter, limit int64) *captureWriter {
	return &captureWriter{
		real:   w,
		header: make(http.Header),
		limit:  limit,
	}
}

func (c *captureWriter) Header() http.Header {
	if c.spilled {
		return c.real.Header()
	}
	return c.header
}

func (c *captureWriter) WriteHeader(status int) {
	if c.status == 0 {
		c.status = status
	}
}

func (c *captureWriter) Write(data []byte) (int, error) {
	if c.spilled {
		return c.real.Write(data)
	}
	if c.status == 0 {
		c.status = http.StatusOK
	}
	if int64(c.buffer.Len()+len(data)) > c.limit {
		c.overflow = true
		c.spill()
		return c.real.Write(data)
	}
	return c.buffer.Write(data)
}

func (c *captureWriter) Status() int { return c.status }

func (c *captureWriter) Overflowed() bool { return c.overflow }

func (c *captureWriter) SnapshotHeader() http.Header {
	snapshot := make(http.Header, len(c.header))
	for name, values := range c.header {
		snapshot[name] = append([]string(nil), values...)
	}
	return snapshot
}

func (c *captureWriter) SnapshotBody() []byte {
	return append([]byte(nil), c.buffer.Bytes()...)
}

func (c *captureWriter) Commit() {
	if c.spilled {
		return
	}
	for name, values := range c.header {
		for _, value := range values {
			c.real.Header().Add(name, value)
		}
	}
	status := c.status
	if status == 0 {
		status = http.StatusOK
	}
	c.real.WriteHeader(status)
	_, _ = c.real.Write(c.buffer.Bytes())
}

func (c *captureWriter) spill() {
	if c.spilled {
		return
	}
	for name, values := range c.header {
		for _, value := range values {
			c.real.Header().Add(name, value)
		}
	}
	status := c.status
	if status == 0 {
		status = http.StatusOK
	}
	c.real.WriteHeader(status)
	_, _ = c.real.Write(c.buffer.Bytes())
	c.spilled = true
}
