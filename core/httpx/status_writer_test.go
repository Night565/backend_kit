package httpx

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type flushRecorder struct {
	http.ResponseWriter
	flushed bool
}

func (r *flushRecorder) Flush() {
	r.flushed = true
}

type hijackRecorder struct {
	http.ResponseWriter
	conn net.Conn
	rw   *bufio.ReadWriter
	err  error
}

func (r *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return r.conn, r.rw, r.err
}

func TestStatusWriterFlush(t *testing.T) {
	recorder := httptest.NewRecorder()
	base := &flushRecorder{ResponseWriter: recorder}
	writer := &statusWriter{ResponseWriter: base}

	writer.Flush()

	if !base.flushed {
		t.Fatal("Flush was not forwarded")
	}
	if writer.StatusCode() != http.StatusOK {
		t.Fatalf("status = %d", writer.StatusCode())
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("underlying status = %d", recorder.Code)
	}
}

func TestStatusWriterHijack(t *testing.T) {
	client, server := net.Pipe()
	defer func() { _ = client.Close() }()
	defer func() { _ = server.Close() }()

	rw := bufio.NewReadWriter(bufio.NewReader(server), bufio.NewWriter(server))
	base := &hijackRecorder{
		ResponseWriter: httptest.NewRecorder(),
		conn:           server,
		rw:             rw,
	}
	writer := &statusWriter{ResponseWriter: base}

	conn, hijacked, err := writer.Hijack()
	if err != nil {
		t.Fatalf("Hijack: %v", err)
	}
	if conn != server || hijacked != rw {
		t.Fatal("Hijack did not return the underlying connection")
	}
	if writer.StatusCode() != http.StatusSwitchingProtocols {
		t.Fatalf("status = %d", writer.StatusCode())
	}
}

func TestStatusWriterHijackUnsupported(t *testing.T) {
	writer := &statusWriter{ResponseWriter: httptest.NewRecorder()}
	if _, _, err := writer.Hijack(); !errors.Is(err, http.ErrNotSupported) {
		t.Fatalf("error = %v, want http.ErrNotSupported", err)
	}
}
