// Package gateway is the transport layer only (section 17.1): it decodes
// and validates Connect RPCs and the Gin non-RPC HTTP surface, authenticates
// and authorizes through consumer-declared ports, translates to domain
// calls, and encodes responses. It owns no state transitions and no SQL.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/grpchealth/v2"
	"go.uber.org/zap"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/api/chronos/chronosconnect"
	"github.com/hambosto/chronos/internal/configuration"
)

// ErrServerSettingsInvalid reports non-positive listener settings.
var ErrServerSettingsInvalid = errors.New("gateway: server timeouts and message limits must be positive (section 8)")

// ErrLoggerRequired reports a missing injected logger.
var ErrLoggerRequired = errors.New("gateway: logger is required")

// ReadPermission is the reference-platform read permission alias (section 7.13).
const ReadPermission = "read"

// PermissionDenialReason is the shared permission-denied
// reason string (wire detail + message).
const PermissionDenialReason = "forbidden"

// Role name spellings for the rank maps (single source).
const (
	ReaderRoleName   = "reader"
	WriterRoleName   = "writer"
	WriteRoleName    = "write"
	WorkerRoleName   = "worker"
	OperatorRoleName = "operator"
	AdminRoleName    = "admin"
)

// Permission ranks (section 7.13): read < write < worker < operator < admin.
const (
	RankRead     = 0
	RankWrite    = 1
	RankWorker   = 2
	RankOperator = 3
	RankAdmin    = 4
)

// grpchealth serving status codes (wire int32).
const (
	ServingReady    = 1
	ServingNotReady = 2
)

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
		return nil, fmt.Errorf("check: %w", connect.NewError(connect.CodeNotFound, "unknown service"))
	}
	if h.Ready != nil && !h.Ready() {
		return &chronos.CheckResponse{Status: ServingNotReady}, nil
	}
	return &chronos.CheckResponse{Status: ServingReady}, nil
}

// Verifier is the consumer-declared credential port (section 18.2):
// the gateway asks, the authentication slice answers. A nil verifier
// falls back to header-presence only (dev skeleton).
type Verifier interface {
	Verify(ctx context.Context, plaintext string) (VerifiedKey, error)
}

// VerifiedKey is the verified identity the gateway authorizes against.
type VerifiedKey struct {
	Name       string
	Role       string
	Namespaces []string
}

// HasSystemRole reports whether the key scopes to every namespace.
func (k VerifiedKey) HasSystemRole() bool {
	return slices.Contains(k.Namespaces, "chronos-system")
}

// Allows reports whether the key may act in namespace for the named
// permission (read/write/worker/admin hierarchy, section 7.13).
// Chronos API-key roles (reader/writer/operator/admin/worker) and
// reference permissions (read/write/worker/admin) are both accepted;
// operator ranks between writer and admin.
func (k VerifiedKey) Allows(namespace, permission string) bool {
	rank := map[string]int{
		ReaderRoleName:   RankRead,
		ReadPermission:   RankRead,
		WriterRoleName:   RankWrite,
		WriteRoleName:    RankWrite,
		WorkerRoleName:   RankWorker,
		OperatorRoleName: RankOperator,
		AdminRoleName:    RankAdmin,
	}
	got, isRanked := rank[k.Role]
	want, wantRanked := rank[permission]
	roleOK := (isRanked && wantRanked && got >= want) || (!isRanked && k.Role == permission)
	if !roleOK {
		return false
	}
	if len(k.Namespaces) == 0 || k.HasSystemRole() {
		return true
	}
	return slices.Contains(k.Namespaces, namespace)
}

// RequireNamespace reports whether the key may act in namespace for
// permission, as a connect error at the gateway boundary.
func (k VerifiedKey) RequireNamespace(namespace, permission string) error {
	if !k.Allows(namespace, permission) {
		return WithDetail(connect.NewError(connect.CodePermissionDenied, PermissionDenialReason), &chronos.PermissionDeniedFailure{Reason: PermissionDenialReason})
	}
	return nil
}

// PermissionDeniedError builds the typed permission-denied wire error.
func PermissionDeniedError() error {
	return WithDetail(connect.NewError(connect.CodePermissionDenied, PermissionDenialReason), &chronos.PermissionDeniedFailure{Reason: PermissionDenialReason})
}

// RequireSystem reports whether the key carries the system role
// at the requested permission rank (cluster-scoped APIs,
// section 7.13; upstream system-role bitmask numeric compare,
// default_authorizer.go:47-64): a system-scoped reader does NOT
// pass an admin-gated call.
func (k VerifiedKey) RequireSystem(permission string) error {
	if permission == "read" {
		if !k.HasSystemRole() && len(k.Namespaces) != 0 {
			return PermissionDeniedError()
		}
		return nil
	}
	if !k.HasSystemRole() {
		return PermissionDeniedError()
	}
	// Rank check against the same hierarchy Allows uses.
	rank := map[string]int{
		ReaderRoleName: RankRead, ReadPermission: RankRead,
		WriterRoleName: RankWrite, WriteRoleName: RankWrite,
		WorkerRoleName: RankWorker, OperatorRoleName: RankOperator,
		AdminRoleName: RankAdmin,
	}
	got, gotRanked := rank[k.Role]
	want, wantRanked := rank[permission]
	if gotRanked && wantRanked && got < want {
		return PermissionDeniedError()
	}
	if !gotRanked && k.Role != permission {
		return PermissionDeniedError()
	}
	return nil
}

// Options configures NewServer. Interceptors are passed to the Connect
// server in argument order (recovery -> logging/metrics -> authn ->
// authz -> ratelimit; the first wraps outermost, section 18.8). Ready
// gates /ready and the health handler. Metrics (when non-nil) is
// mounted at /metrics with panic recovery; Rest (the stdlib mux)
// serves any remaining non-RPC surface.
type Options struct {
	WorkflowHandler WorkflowHandler
	WorkerHandler   WorkerHandler
	Verifier        Verifier
	// AuthHeaderName is the configured credential header
	// (authentication.header_name, default Authorization).
	AuthHeaderName   string
	NamespaceHandler NamespaceHandler
	AdminHandler     AdminHandler
	Rest             http.Handler
	Metrics          http.Handler
	Logger           *zap.Logger
	Ready            func() bool
	Interceptors     []connect.ServerInterceptor
	Server           configuration.ServerConfig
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
func NewServer(opts *Options) (*Server, error) {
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
		interceptors = append(interceptors, AuthenticationInterceptorWithVerifierAndHeader(opts.Verifier, opts.AuthHeaderName))
	}
	connectServer := connect.NewServer(interceptors...)
	chronosconnect.RegisterHealthServiceHandler(connectServer, HealthHandler{Ready: opts.Ready})
	if opts.WorkflowHandler.Engine != nil {
		chronosconnect.RegisterWorkflowServiceHandler(connectServer, opts.WorkflowHandler)
	}
	if opts.NamespaceHandler.Admin != nil {
		chronosconnect.RegisterNamespaceServiceHandler(connectServer, opts.NamespaceHandler)
	}
	if opts.AdminHandler.Authentication != nil {
		chronosconnect.RegisterAdminServiceHandler(connectServer, opts.AdminHandler)
	}
	if opts.WorkerHandler.WorkflowTasks != nil {
		chronosconnect.RegisterWorkerServiceHandler(connectServer, opts.WorkerHandler)
	}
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
	if opts.Metrics != nil {
		mux.HandleFunc("/metrics", func(writer http.ResponseWriter, request *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					opts.Logger.Error("http panic recovered", zap.Any("panic", recovered), zap.String("path", request.URL.Path))
					http.Error(writer, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				}
			}()
			opts.Metrics.ServeHTTP(writer, request)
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
func (s *Server) Shutdown(ctx context.Context, grace time.Duration) error { //nolint:contextcheck // nil-ctx guard uses Background; shutdown derives WithoutCancel below regardless
	if ctx == nil {
		ctx = context.Background()
	}
	s.checker.SetStatus("", grpchealth.StatusNotServing)
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), grace)
	defer cancel()
	if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("gateway: shutdown: %w", errors.Join(err, s.httpServer.Close()))
	}
	return nil
}
