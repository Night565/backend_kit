package httpx

import (
	"context"
	stderrors "errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/Night565/backend_kit/core/logger"
)

// ServerConfig controls the HTTP server and its timeouts.
type ServerConfig struct {
	// Addr is the listen address, for example ":8080".
	Addr string `yaml:"addr" env:"ADDR"`
	// ReadHeaderTimeout bounds reading request headers. Defaults to 5s.
	ReadHeaderTimeout time.Duration `yaml:"read_header_timeout" env:"READ_HEADER_TIMEOUT"`
	// ReadTimeout bounds reading the whole request. Defaults to 15s.
	ReadTimeout time.Duration `yaml:"read_timeout" env:"READ_TIMEOUT"`
	// WriteTimeout bounds writing the response. Defaults to 30s.
	WriteTimeout time.Duration `yaml:"write_timeout" env:"WRITE_TIMEOUT"`
	// IdleTimeout bounds keep-alive connections. Defaults to 60s.
	IdleTimeout time.Duration `yaml:"idle_timeout" env:"IDLE_TIMEOUT"`
	// ShutdownTimeout bounds graceful shutdown. Defaults to 10s.
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout" env:"SHUTDOWN_TIMEOUT"`
}

func (c *ServerConfig) Validate() error {
	if c.Addr == "" {
		return fmt.Errorf("httpx: server addr is required")
	}
	for name, value := range map[string]time.Duration{
		"read_header_timeout": c.ReadHeaderTimeout,
		"read_timeout":        c.ReadTimeout,
		"write_timeout":       c.WriteTimeout,
		"idle_timeout":        c.IdleTimeout,
		"shutdown_timeout":    c.ShutdownTimeout,
	} {
		if value < 0 {
			return fmt.Errorf("httpx: %s must not be negative", name)
		}
	}
	return nil
}

func (c ServerConfig) withDefaults() ServerConfig {
	if c.ReadHeaderTimeout == 0 {
		c.ReadHeaderTimeout = 5 * time.Second
	}
	if c.ReadTimeout == 0 {
		c.ReadTimeout = 15 * time.Second
	}
	if c.WriteTimeout == 0 {
		c.WriteTimeout = 30 * time.Second
	}
	if c.IdleTimeout == 0 {
		c.IdleTimeout = 60 * time.Second
	}
	if c.ShutdownTimeout == 0 {
		c.ShutdownTimeout = 10 * time.Second
	}
	return c
}

// Server wraps net/http with sane timeouts and graceful shutdown.
type Server struct {
	cfg  ServerConfig
	http *http.Server
	log  *slog.Logger
}

// NewServer builds a server. The handler is usually a chi router composed by
// the application; modules expose plain http.Handler values.
func NewServer(cfg ServerConfig, handler http.Handler, log *slog.Logger) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if handler == nil {
		return nil, fmt.Errorf("httpx: server handler is required")
	}
	if log == nil {
		log = logger.Nop()
	}
	cfg = cfg.withDefaults()

	return &Server{
		cfg: cfg,
		log: log,
		http: &http.Server{
			Addr:              cfg.Addr,
			Handler:           handler,
			ReadHeaderTimeout: cfg.ReadHeaderTimeout,
			ReadTimeout:       cfg.ReadTimeout,
			WriteTimeout:      cfg.WriteTimeout,
			IdleTimeout:       cfg.IdleTimeout,
		},
	}, nil
}

// Addr returns the configured listen address.
func (s *Server) Addr() string { return s.cfg.Addr }

// Run listens on the configured address and serves until ctx is canceled.
// Cancellation triggers a graceful shutdown bounded by ShutdownTimeout.
func (s *Server) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("httpx: listen on %s: %w", s.cfg.Addr, err)
	}
	return s.Serve(ctx, listener)
}

// Serve serves on an existing listener. It is useful for tests and for
// deployments that create the listener themselves.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- s.http.Serve(listener)
	}()

	s.log.Info("http server started", "addr", listener.Addr().String())

	select {
	case err := <-serveErr:
		if stderrors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("httpx: serve: %w", err)

	case <-ctx.Done():
		s.log.Info("http server shutting down", "addr", listener.Addr().String())

		shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout)
		defer cancel()

		if err := s.http.Shutdown(shutdownCtx); err != nil {
			// Force-close remaining connections so the process can exit.
			_ = s.http.Close()
			return fmt.Errorf("httpx: graceful shutdown: %w", err)
		}

		if err := <-serveErr; err != nil && !stderrors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("httpx: serve: %w", err)
		}
		s.log.Info("http server stopped")
		return nil
	}
}
