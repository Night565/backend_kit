package httpx_test

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
)

func TestNewServerValidation(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

	if _, err := httpx.NewServer(httpx.ServerConfig{}, handler, logger.Nop()); err == nil {
		t.Fatal("expected an error for an empty address")
	}
	if _, err := httpx.NewServer(httpx.ServerConfig{Addr: ":0"}, nil, logger.Nop()); err == nil {
		t.Fatal("expected an error for a nil handler")
	}
	if _, err := httpx.NewServer(httpx.ServerConfig{Addr: ":0", ReadTimeout: -time.Second}, handler, logger.Nop()); err == nil {
		t.Fatal("expected an error for a negative timeout")
	}
	if _, err := httpx.NewServer(httpx.ServerConfig{Addr: ":0", MaxHeaderBytes: -1}, handler, logger.Nop()); err == nil {
		t.Fatal("expected an error for a negative header limit")
	}
}

func TestServerServesAndShutsDownGracefully(t *testing.T) {
	server, err := httpx.NewServer(httpx.ServerConfig{
		Addr:            "127.0.0.1:0",
		ShutdownTimeout: 2 * time.Second,
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "alive"})
	}), logger.Nop())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(ctx, listener) }()

	client := &http.Client{Timeout: time.Second}
	url := "http://" + listener.Addr().String() + "/"
	var resp *http.Response
	for attempt := 0; attempt < 100; attempt++ {
		resp, err = client.Get(url)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		cancel()
		t.Fatalf("request: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Serve returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}
}
