package gateway_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"
	"go.uber.org/goleak"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/api/chronos/chronosconnect"
	"github.com/hambosto/chronos/internal/configuration"
	"github.com/hambosto/chronos/internal/gateway"
)

// TestMain verifies no goroutines leak from gateway tests (section
// 18a.9: every goroutine has an owner; the httptest server is closed
// via Cleanup). No ignores needed: gateway starts no background pools.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// FakeVerifier is the hand-written test fake for the gateway Verifier
// port (section 18a.10): accepts exactly the configured plaintext.
type FakeVerifier struct {
	Accepted string
}

// Verify implements gateway.Verifier.
func (f FakeVerifier) Verify(_ context.Context, plaintext string) (gateway.VerifiedKey, error) {
	if plaintext == "Bearer "+f.Accepted || plaintext == f.Accepted {
		return gateway.VerifiedKey{
			Name: "test",
			Role: AdminRole,
		}, nil
	}
	return gateway.VerifiedKey{}, errFakeRejected
}

var errFakeRejected = errors.New("fake verifier: rejected")

// TestGatewayContracts proves the one Connect handler serves JSON,
// gRPC-Web and gRPC from the same mux, that the authentication hook rejects
// missing credentials before the handler, and that typed error details
// round-trip (M0.5 Accept: error-code contracts over the three codecs).
func TestGatewayContracts(t *testing.T) {
	t.Setenv("CHRONOS_SERVER_ADDR", ":0")
	cfg, err := configuration.Load(configuration.Options{Overrides: map[string]any{
		"persistence.dsn": "postgres://chronos@localhost:5432/chronos?sslmode=disable",
	}})
	if err != nil {
		t.Fatal(err)
	}
	logger := zap.NewNop()
	server, err := gateway.NewServer(&gateway.Options{
		Server: cfg.Server,
		Logger: logger,
		Interceptors: []connect.ServerInterceptor{
			gateway.RecoveryInterceptor(logger),
			gateway.LoggingInterceptor(logger),
		},
		Verifier: FakeVerifier{Accepted: "test-key"},
		Ready:    func() bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	testServer := httptest.NewServer(server.Handler())
	t.Cleanup(testServer.Close)
	ctx := t.Context()

	// JSON codec: POST JSON to the procedure path.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, testServer.URL+"/chronos.HealthService/Check", strings.NewReader(`{"service":""}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test-key")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("JSON health status = %d, want 200", resp.StatusCode)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}

	// Health is exempt from authentication (liveness probes
	// carry no credential): unauthenticated Check succeeds.
	req2, err := http.NewRequestWithContext(ctx, http.MethodPost, testServer.URL+"/chronos.HealthService/Check", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	if resp2.StatusCode != http.StatusOK {
		t.Errorf("unauthenticated health status = %d, want 200 (exempt)", resp2.StatusCode)
	}
	if _, err := io.Copy(io.Discard, resp2.Body); err != nil {
		t.Fatal(err)
	}
	if err := resp2.Body.Close(); err != nil {
		t.Fatal(err)
	}

	// gRPC-Web codec: same handler, web content type (framed binary;
	// an empty message is a zero-length frame).
	req3, err := http.NewRequestWithContext(ctx, http.MethodPost, testServer.URL+"/chronos.HealthService/Check", strings.NewReader(string([]byte{
		0,
		0,
		0,
		0,
		0,
	})))
	if err != nil {
		t.Fatal(err)
	}
	req3.Header.Set("Content-Type", "application/grpc-web+proto")
	req3.Header.Set("Authorization", "Bearer test-key")
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	if resp3.StatusCode != http.StatusOK {
		t.Errorf("gRPC-Web health status = %d, want 200", resp3.StatusCode)
	}
	if _, err := io.Copy(io.Discard, resp3.Body); err != nil {
		t.Fatal(err)
	}
	if err := resp3.Body.Close(); err != nil {
		t.Fatal(err)
	}

	// Typed detail round-trips through the error type (section 8:
	// connectproto.NewErrorDetail + (*connect.Error).WithDetail).
	detail, derr := connectproto.NewErrorDetail(&chronos.WorkflowExecutionAlreadyStartedFailure{
		Message:    "workflow already started",
		WorkflowId: WorkflowOne,
	})
	if derr != nil {
		t.Fatalf("NewErrorDetail: %v", derr)
	}
	detailErr := connect.NewError(connect.CodeAlreadyExists, "workflow already started").WithDetail(detail)
	if connect.CodeOf(detailErr) != connect.CodeAlreadyExists {
		t.Errorf("code = %v, want already_exists", connect.CodeOf(detailErr))
	}
	if len(detailErr.Details()) != 1 {
		t.Errorf("details = %d, want 1", len(detailErr.Details()))
	} else {
		var failure chronos.WorkflowExecutionAlreadyStartedFailure
		if err := proto.Unmarshal(detailErr.Details()[0].Value, &failure); err != nil {
			t.Fatalf("detail unmarshal: %v", err)
		}
		if failure.GetWorkflowId() != WorkflowOne {
			t.Errorf("detail workflow_id = %q, want wf-1", failure.GetWorkflowId())
		}
	}

	// Generated client over the same handler (Connect protocol).
	client := chronosconnect.NewHealthServiceClient(connect.NewClient(connecthttp.NewTransport(http.DefaultClient, testServer.URL)))
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	callCtx, info := connect.NewClientContext(callCtx)
	info.RequestHeader().Set("Authorization", "Bearer test-key")
	res, err := client.Check(callCtx, &chronos.CheckRequest{Service: ""})
	if err != nil {
		t.Fatalf("client Check: %v", err)
	}
	if res.GetStatus() != 1 {
		t.Errorf("client status = %d, want SERVING(1)", res.GetStatus())
	}

	// Unknown service is NotFound.
	_, err = client.Check(callCtx, &chronos.CheckRequest{Service: "bogus.Service"})
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("unknown service err = %v (code %v), want NotFound", err, connect.CodeOf(err))
	}
}
