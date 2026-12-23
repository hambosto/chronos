package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/grpchealth/v2"
	chronos "github.com/hambosto/chronos/api/chronos"
	chronosconnect "github.com/hambosto/chronos/api/chronos/chronosconnect"
	"github.com/hambosto/chronos/internal/configuration"
	"go.uber.org/zap"
)

// ErrServerSettingsInvalid reports non-positive listener settings.
var ErrServerSettingsInvalid = errors.New("gateway: server timeouts and message limits must be positive (section 8)")

// ErrLoggerRequired reports a missing injected logger.
var ErrLoggerRequired = errors.New("gateway: logger is required")

// HealthHandler implements the generated HealthServiceHandler interface
// (section 8): SERVING for the process and known services, NOT_SERVING
// until Ready reports true.
type HealthHandler struct {
	Ready func() bool
}

// Check reports the serving status for the requested service. An empty
// service name asks for the whole process; unknown services are
// CodeNotFound (mirrors the grpchealth contract).
func (h HealthHandler) Check(_ context.Context, req *chronos.CheckRequest) (*chronos.CheckResponse, error) {
	if req.GetService() != "" && req.GetService() != chronosconnect.HealthServiceName {
		return nil, connect.NewError(connect.CodeNotFound, "unknown service")
	}
	if h.Ready != nil && !h.Ready() {
		return &chronos.CheckResponse{Status: 2}, nil // NOT_SERVING
	}
	return &chronos.CheckResponse{Status: 1}, nil // SERVING
}

// Verifier is the consumer-declared credential port (section 18.2):
// the gateway asks, the authentication slice answers. A nil verifier
// falls back to header-presence only (dev skeleton).
type Verifier interface {
	Verify(ctx context.Context, now time.Time, plaintext string) (VerifiedKey, error)
}

// VerifiedKey is the verified identity the gateway authorizes against.
type VerifiedKey struct {
	Name       string
	Role       string
	Namespaces []string
}

// Options configures NewServer. Interceptors are passed to the Connect
// server in argument order (recovery -> logging/metrics -> authn ->
// authz -> ratelimit; the first wraps outermost, section 18.8). Ready
// gates /ready and the health handler. Rest (the Gin engine) serves
// the non-RPC surface on the same mux.
type Options struct {
	Server       configuration.ServerConfig
	Logger       *zap.Logger
	Interceptors []connect.ServerInterceptor
	Verifier     Verifier
	Ready        func() bool
	Rest         http.Handler
}

// Server is the single HTTP server: Connect RPCs, UI, SSE, admin and
// health share one mux on one listener (pattern section 18a.11).
type Server struct {
	httpServer *http.Server
	checker    *grpchealth.StaticChecker
}

// NewServer builds the single HTTP server: registers the health handler
// and grpchealth, mounts Connect with the per-message read cap, enables
// HTTP/1 plus unencrypted HTTP/2 (h2c) for cleartext gRPC clients, and
// caps streamed bytes with MaxBytesHandler (section 18.8). TLS is
// configured by the caller.
func NewServer(opts Options) (*Server, error) {
	if opts.Server.RPCReadHeaderTimeout <= 0 || opts.Server.RPCIdleTimeout <= 0 {
		return nil, ErrServerSettingsInvalid
	}
	if opts.Server.MaxMessageBytes <= 0 || opts.Server.MaxStreamBytes <= 0 {
		return nil, ErrServerSettingsInvalid
	}
	if opts.Logger == nil {
		return nil, ErrLoggerRequired
	}
	mux := http.NewServeMux()
	interceptors := append([]connect.ServerInterceptor(nil), opts.Interceptors...)
	if opts.Verifier != nil {
		interceptors = append(interceptors, AuthInterceptorWithVerifier(opts.Verifier))
	}
	connectServer := connect.NewServer(interceptors...)
	chronosconnect.RegisterHealthServiceHandler(connectServer, HealthHandler{Ready: opts.Ready})
	checker := grpchealth.NewStaticChecker(chronosconnect.HealthServiceName)
	grpchealth.Register(connectServer, checker)
	connecthttp.Mount(mux, connectServer, connecthttp.WithReadMaxBytes(opts.Server.MaxMessageBytes))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if opts.Ready != nil {
		mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
			if !opts.Ready() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
		})
	}
	if opts.Rest != nil {
		mux.Handle("/", opts.Rest)
	}
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	return &Server{
		httpServer: &http.Server{
			Addr:              opts.Server.Addr,
			Handler:           http.MaxBytesHandler(mux, opts.Server.MaxStreamBytes),
			Protocols:         protocols,
			ReadHeaderTimeout: opts.Server.RPCReadHeaderTimeout,
			IdleTimeout:       opts.Server.RPCIdleTimeout,
		},
		checker: checker,
	}, nil
}

// Handler returns the mux handler for httptest mounting in tests.
func (s *Server) Handler() http.Handler {
	return s.httpServer.Handler
}

// ListenAndServe serves the mux until Shutdown or Close.
func (s *Server) ListenAndServe() error {
	return s.httpServer.ListenAndServe()
}

// Shutdown marks health unserving, then drains under a bounded context
// derived from the service context (never the cancelled ctx itself).
func (s *Server) Shutdown(ctx context.Context, grace time.Duration) error {
	s.checker.SetStatus("", grpchealth.StatusNotServing)
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("gateway: shutdown: %w", errors.Join(err, s.httpServer.Close()))
	}
	return nil
}
