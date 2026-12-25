package gateway_test

import (
	"context"
	"testing"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/hambosto/chronos/api/chronos"
	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/execution"
	"github.com/hambosto/chronos/internal/gateway"
	"github.com/hambosto/chronos/internal/persistence"
)

// Fixture names shared across gateway handler tests.
const (
	TeamA        = "team-a"
	TeamX        = "team-x"
	WorkflowOne  = "wf-1"
	PlaintextKey = "plaintext"
	StateRunning = "running"
	KeyPrefix    = "prefix12"
	WriterRole   = "writer"
	ReaderRole   = "reader"
	AdminRole    = "admin"
)

// FakeEngine is the hand-written test fake for the gateway engine
// port (section 18a.10).
type FakeEngine struct {
	StartErr error
}

// StartWorkflow records the request and returns a fixed run ID.
func (f FakeEngine) StartWorkflow(_ context.Context, req *execution.StartRequest) (uuid.UUID, error) {
	if f.StartErr != nil {
		return uuid.UUID{}, f.StartErr
	}
	return req.RunID, nil
}

// SignalWorkflow succeeds.
func (f FakeEngine) SignalWorkflow(_ context.Context, _ *execution.SignalRequest) error { return nil }

// SignalOrStartWorkflow returns the minted start run ID.
func (f FakeEngine) SignalOrStartWorkflow(_ context.Context, in *execution.SignalOrStartRequest) (uuid.UUID, error) {
	return in.Start.RunID, nil
}

// QueryWorkflow returns a fixed answer.
func (f FakeEngine) QueryWorkflow(_ context.Context, _ *execution.QueryRequest) (execution.QueryOutcome, error) {
	return execution.QueryOutcome{AnswerData: []byte(`"ok"`)}, nil
}

// UpdateWorkflow returns a fixed completed outcome.
func (f FakeEngine) UpdateWorkflow(_ context.Context, req *execution.UpdateRequest) (execution.UpdateResponse, error) {
	return execution.UpdateResponse{
		UpdateID: req.UpdateID,
		Stage:    execution.UpdateStageCompleted,
	}, nil
}

// PollUpdate returns a fixed admitted stage.
func (f FakeEngine) PollUpdate(_ context.Context, req *execution.UpdateRequest) (execution.UpdateResponse, error) {
	return execution.UpdateResponse{
		UpdateID: req.UpdateID,
		Stage:    execution.UpdateStageAdmitted,
	}, nil
}

// DescribeWorkflow returns a fixed description.
func (f FakeEngine) DescribeWorkflow(_ context.Context, _ execution.DescribeRequest) (execution.Description, error) {
	return execution.Description{
		HistoryLength: 2,
		NextEventID:   3,
		State:         StateRunning,
		Status:        StateRunning,
	}, nil
}

// GetHistory returns one fixed event.
func (f FakeEngine) GetHistory(_ context.Context, _ execution.HistoryRequest) ([]persistence.Event, error) {
	return []persistence.Event{{
		EventID: 1,
		Type:    "ExecutionStarted",
		Data:    []byte("{}"),
	}}, nil
}

// FakeNamespaces is the hand-written test fake for the gateway
// namespace port (section 18a.10).
type FakeNamespaces struct{}

// DescribeNamespace returns a fixed namespace.
func (f FakeNamespaces) DescribeNamespace(_ context.Context, name string) (administration.Namespace, error) {
	return administration.Namespace{
		ID:               uuid.NewV7(),
		Name:             name,
		State:            administration.StateRegistered,
		RetentionSeconds: 259200,
	}, nil
}

// FakeAPIKeys is the hand-written test fake for the gateway admin
// port (section 18a.10).
type FakeAPIKeys struct{}

// Mint returns a fixed key and plaintext.
func (f FakeAPIKeys) Mint(_ context.Context, in authentication.MintRequest) (authentication.Key, string, error) {
	return authentication.Key{
		ID:     uuid.NewV7(),
		Name:   in.Name,
		Role:   in.Role,
		Prefix: KeyPrefix,
	}, PlaintextKey, nil
}

// List returns no keys.
func (f FakeAPIKeys) List(_ context.Context) ([]authentication.Key, error) {
	return []authentication.Key{}, nil
}

// Revoke records nothing and succeeds.
func (f FakeAPIKeys) Revoke(_ context.Context, _ string) error { return nil }

func TestWorkflowHandlerContracts(t *testing.T) {
	t.Parallel()
	handler := gateway.WorkflowHandler{
		Engine: FakeEngine{},
		Admin:  FakeNamespaces{},
	}
	writerCtx := context.WithValue(t.Context(), gateway.VerifiedKeyContextKey{},
		gateway.VerifiedKey{
			Name:       WriterRole,
			Role:       WriterRole,
			Namespaces: []string{TeamA},
		})
	resp, err := handler.StartWorkflow(writerCtx, &chronos.StartWorkflowRequest{
		Namespace:    TeamA,
		WorkflowId:   WorkflowOne,
		WorkflowType: "T",
		TaskQueue:    "q",
		Input:        &chronos.Payload{Data: []byte("{}")},
	})
	if err != nil {
		t.Fatalf("StartWorkflow as writer: %v", err)
	}
	if resp.GetRunId() == "" {
		t.Error("StartWorkflow must return a run id")
	}
	// Reader cannot start (write required).
	readerCtx := context.WithValue(t.Context(), gateway.VerifiedKeyContextKey{},
		gateway.VerifiedKey{
			Name:       ReaderRole,
			Role:       ReaderRole,
			Namespaces: []string{TeamA},
		})
	if _, err := handler.StartWorkflow(readerCtx, &chronos.StartWorkflowRequest{
		Namespace:    TeamA,
		WorkflowId:   "wf-2",
		WorkflowType: "T",
		TaskQueue:    "q",
	}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("reader start code = %v, want PermissionDenied (err %v)", connect.CodeOf(err), err)
	}
	// Wrong namespace scope is denied.
	otherCtx := context.WithValue(t.Context(), gateway.VerifiedKeyContextKey{},
		gateway.VerifiedKey{
			Name:       "writer-b",
			Role:       WriterRole,
			Namespaces: []string{"team-b"},
		})
	if _, err := handler.StartWorkflow(otherCtx, &chronos.StartWorkflowRequest{
		Namespace:    TeamA,
		WorkflowId:   "wf-3",
		WorkflowType: "T",
		TaskQueue:    "q",
	}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("wrong-namespace start code = %v, want PermissionDenied", connect.CodeOf(err))
	}
	// No identity is unauthenticated.
	if _, err := handler.StartWorkflow(t.Context(), &chronos.StartWorkflowRequest{
		Namespace:    TeamA,
		WorkflowId:   "wf-4",
		WorkflowType: "T",
		TaskQueue:    "q",
	}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("anonymous start code = %v, want Unauthenticated", connect.CodeOf(err))
	}
	// Already-started maps to CodeAlreadyExists.
	conflictHandler := gateway.WorkflowHandler{
		Engine: FakeEngine{StartErr: execution.ErrWorkflowAlreadyStarted},
		Admin:  FakeNamespaces{},
	}
	if _, err := conflictHandler.StartWorkflow(writerCtx, &chronos.StartWorkflowRequest{
		Namespace:    TeamA,
		WorkflowId:   WorkflowOne,
		WorkflowType: "T",
		TaskQueue:    "q",
	}); connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Errorf("conflict start code = %v, want AlreadyExists", connect.CodeOf(err))
	}
	// Limit exceeded maps to CodeResourceExhausted with typed detail.
	limitHandler := gateway.WorkflowHandler{
		Engine: FakeEngine{StartErr: execution.ErrLimitExceeded},
		Admin:  FakeNamespaces{},
	}
	if _, err := limitHandler.StartWorkflow(writerCtx, &chronos.StartWorkflowRequest{
		Namespace:    TeamA,
		WorkflowId:   WorkflowOne,
		WorkflowType: "T",
		TaskQueue:    "q",
	}); connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Errorf("limit start code = %v, want ResourceExhausted", connect.CodeOf(err))
	}
	// Implemented signal RPCs serve through the engine port.
	if _, err := handler.SignalWorkflow(writerCtx, &chronos.SignalWorkflowRequest{
		Namespace:  TeamA,
		WorkflowId: WorkflowOne,
		SignalName: "go",
	}); err != nil {
		t.Errorf("signal as writer: %v", err)
	}
}

func TestNamespaceAndAdminHandlerContracts(t *testing.T) {
	t.Parallel()
	nsHandler := gateway.NamespaceHandler{Admin: FakeNamespaceAdmin{}}
	sysCtx := context.WithValue(t.Context(), gateway.VerifiedKeyContextKey{},
		gateway.VerifiedKey{
			Name:       "sys",
			Role:       AdminRole,
			Namespaces: []string{authentication.SystemNamespace},
		})
	resp, err := nsHandler.RegisterNamespace(sysCtx, &chronos.RegisterNamespaceRequest{
		Name:             TeamX,
		RetentionSeconds: 3600,
	})
	if err != nil {
		t.Fatalf("RegisterNamespace: %v", err)
	}
	if resp.GetName() != TeamX || resp.GetId() == "" {
		t.Errorf("register resp = %+v", resp)
	}
	// Non-system key cannot register namespaces (cluster-scoped).
	plainCtx := context.WithValue(t.Context(), gateway.VerifiedKeyContextKey{},
		gateway.VerifiedKey{
			Name:       "w",
			Role:       WriterRole,
			Namespaces: []string{TeamX},
		})
	if _, err := nsHandler.RegisterNamespace(plainCtx, &chronos.RegisterNamespaceRequest{Name: "team-y"}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("non-system register code = %v, want PermissionDenied", connect.CodeOf(err))
	}
	admin := gateway.AdminHandler{Auth: FakeAPIKeys{}}
	created, err := admin.CreateApiKey(sysCtx, &chronos.CreateApiKeyRequest{
		Name:       "k1",
		Role:       authentication.RoleReader,
		Namespaces: []string{TeamX},
	})
	if err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if created.GetKey() != PlaintextKey || created.GetPrefix() != KeyPrefix {
		t.Errorf("created = %+v", created)
	}
	if _, err := admin.CreateApiKey(plainCtx, &chronos.CreateApiKeyRequest{Name: "k2"}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("non-system create code = %v, want PermissionDenied", connect.CodeOf(err))
	}
}

// FakeNamespaceAdmin is the hand-written test fake for the namespace
// port (section 18a.10).
type FakeNamespaceAdmin struct{}

// RegisterNamespace returns a fixed ID.
func (f FakeNamespaceAdmin) RegisterNamespace(_ context.Context, _ administration.RegisterRequest) (uuid.UUID, error) {
	return uuid.NewV7(), nil
}

// DescribeNamespace returns a fixed namespace.
func (f FakeNamespaceAdmin) DescribeNamespace(_ context.Context, name string) (administration.Namespace, error) {
	return administration.Namespace{
		ID:    uuid.NewV7(),
		Name:  name,
		State: administration.StateRegistered,
	}, nil
}

// ListNamespaces returns an empty list.
func (f FakeNamespaceAdmin) ListNamespaces(_ context.Context, _ string, _ int32) ([]administration.Namespace, error) {
	return []administration.Namespace{}, nil
}

// UpdateNamespace succeeds.
func (f FakeNamespaceAdmin) UpdateNamespace(_ context.Context, _, _ string) error { return nil }

// DeprecateNamespace succeeds.
func (f FakeNamespaceAdmin) DeprecateNamespace(_ context.Context, _ string) error { return nil }

// DeleteNamespace succeeds.
func (f FakeNamespaceAdmin) DeleteNamespace(_ context.Context, _ string, _ bool) error { return nil }
