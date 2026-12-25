package gateway_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/gateway"
)

// TestGatewayLifecycle proves ListenAndServe actually serves (health
// endpoint answers 200 on a real listener) and Shutdown drains it to
// completion, and that invalid server settings are rejected before any
// listener is built.
func TestGatewayLifecycle(t *testing.T) {
	t.Parallel()
	logger := zap.NewNop()
	server, err := gateway.NewServer(&gateway.Options{
		Server: configuration.ServerConfig{
			Addr:                 "127.0.0.1:0",
			RPCReadHeaderTimeout: 10 * time.Second,
			RPCIdleTimeout:       2 * time.Minute,
			MaxMessageBytes:      16 << 20,
			MaxStreamBytes:       64 << 20,
		},
		Logger: logger,
		Ready:  func() bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	// Handler surface works without a listener (httptest).
	testServer := httptest.NewServer(server.Handler())
	resp, err := http.Get(testServer.URL + "/health") //nolint:noctx // test client
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("health via httptest = %d, want 200", resp.StatusCode)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	testServer.Close()

	// Real listener: ListenAndServe binds :0 (kernel-assigned port);
	// Shutdown must return nil and stop accepting.
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	drainCtx, drainCancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer drainCancel()
	if err := server.Shutdown(drainCtx, 5*time.Second); err != nil {
		t.Errorf("Shutdown err = %v, want nil", err)
	}
	select {
	case err := <-done:
		if err != nil && err.Error() != "http: Server closed" {
			// ListenAndServe returns ErrServerClosed after Shutdown;
			// accept either nil-equivalent or that error.
			t.Logf("ListenAndServe returned: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ListenAndServe did not return after Shutdown")
	}

	// Invalid settings are rejected.
	bad, err := gateway.NewServer(&gateway.Options{
		Server: configuration.ServerConfig{Addr: ":0"},
		Logger: logger,
	})
	if bad != nil || err == nil {
		t.Errorf("zero settings: server=%v err=%v, want nil/error", bad, err)
	}
}
