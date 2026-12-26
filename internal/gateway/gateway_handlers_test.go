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

// CancelWorkflow succeeds.
func (f FakeEngine) CancelWorkflow(_ context.Context, _ *execution.CancelRequest) error { return nil }

// TerminateWorkflow succeeds.
func (f FakeEngine) TerminateWorkflow(_ context.Context, _ *execution.ClientTerminateRequest) error {
	return nil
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
func (f FakeEngine) GetHistory(_ context.Context, _ execution.HistoryRequest) ([]execution.Event, error) {
	return []execution.Event{{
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

// List returns one fixed key.
func (f FakeAPIKeys) List(_ context.Context) ([]authentication.Key, error) {
	return []authentication.Key{
		{
			ID:     uuid.NewV7(),
			Name:   "k1",
			Role:   authentication.RoleReader,
			Prefix: KeyPrefix,
		},
	}, nil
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
	admin := gateway.AdminHandler{Authentication: FakeAPIKeys{}}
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
	// Remaining namespace and admin RPCs: describe/list/update/
	// deprecate/delete and key list/revoke, behind the same gates.
	described, err := nsHandler.DescribeNamespace(sysCtx, &chronos.DescribeNamespaceRequest{Name: TeamX})
	if err != nil {
		t.Fatalf("DescribeNamespace: %v", err)
	}
	if described.GetNamespaceInfo().GetName() != TeamX {
		t.Errorf("described = %+v", described.GetNamespaceInfo())
	}
	if _, err := nsHandler.DescribeNamespace(t.Context(), &chronos.DescribeNamespaceRequest{Name: TeamX}); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("anonymous describe code = %v, want Unauthenticated", connect.CodeOf(err))
	}
	nsList, err := nsHandler.ListNamespaces(sysCtx, &chronos.ListNamespacesRequest{})
	if err != nil {
		t.Fatalf("ListNamespaces: %v", err)
	}
	if len(nsList.GetNamespaces()) != 1 || nsList.GetNamespaces()[0].GetName() != TeamX {
		t.Errorf("namespace list = %+v", nsList.GetNamespaces())
	}
	if _, err := nsHandler.UpdateNamespace(sysCtx, &chronos.UpdateNamespaceRequest{
		Name:        TeamX,
		Description: "renamed",
	}); err != nil {
		t.Errorf("UpdateNamespace: %v", err)
	}
	if _, err := nsHandler.DeprecateNamespace(sysCtx, &chronos.DeprecateNamespaceRequest{Name: TeamX}); err != nil {
		t.Errorf("DeprecateNamespace: %v", err)
	}
	if _, err := nsHandler.DeleteNamespace(sysCtx, &chronos.DeleteNamespaceRequest{
		Name:    TeamX,
		Confirm: true,
	}); err != nil {
		t.Errorf("DeleteNamespace: %v", err)
	}
	keyList, err := admin.ListApiKeys(sysCtx, &chronos.ListApiKeysRequest{})
	if err != nil {
		t.Fatalf("ListApiKeys: %v", err)
	}
	if len(keyList.GetKeys()) != 1 || keyList.GetKeys()[0].GetName() != "k1" {
		t.Errorf("key list = %+v", keyList.GetKeys())
	}
	if _, err := admin.RevokeApiKey(sysCtx, &chronos.RevokeApiKeyRequest{Name: "k1"}); err != nil {
		t.Errorf("RevokeApiKey: %v", err)
	}
}

// TestUnimplementedHandlerContracts proves every not-yet-implemented
// RPC honestly returns CodeUnimplemented (never a fake success), and
// the AuthenticationError/AdminError sentinel mappings land on the wire codes.
func TestUnimplementedHandlerContracts(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	workflowHandler := gateway.WorkflowHandler{Engine: FakeEngine{}}
	if _, err := workflowHandler.ExecuteMultiOperation(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ExecuteMultiOperation code = %v, want Unimplemented", connect.CodeOf(err))
	}
	// Cancel/Terminate are implemented (M6.3): with a nil
	// request they fail auth/validation first, never
	// CodeUnimplemented (fake-success ban cuts both ways).
	if _, err := workflowHandler.CancelWorkflow(ctx, &chronos.CancelWorkflowRequest{}); connect.CodeOf(err) == connect.CodeUnimplemented {
		t.Errorf("CancelWorkflow code = Unimplemented, want a real failure")
	}
	if _, err := workflowHandler.TerminateWorkflow(ctx, &chronos.TerminateWorkflowRequest{}); connect.CodeOf(err) == connect.CodeUnimplemented {
		t.Errorf("TerminateWorkflow code = Unimplemented, want a real failure")
	}
	if _, err := workflowHandler.ResetWorkflow(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ResetWorkflow code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.DeleteWorkflow(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("DeleteWorkflow code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.PauseWorkflow(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("PauseWorkflow code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.UnpauseWorkflow(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("UnpauseWorkflow code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.UpdateWorkflowOptions(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("UpdateWorkflowOptions code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.GetHistoryReverse(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetHistoryReverse code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.ListWorkflows(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListWorkflows code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.ScanWorkflows(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ScanWorkflows code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.ListOpenWorkflows(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListOpenWorkflows code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.ListClosedWorkflows(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListClosedWorkflows code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.CountWorkflows(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("CountWorkflows code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.ListArchivedExecutions(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListArchivedExecutions code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.GetArchivedHistory(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetArchivedHistory code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.PollWorkflowVirtualTime(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("PollWorkflowVirtualTime code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.CreateActivityRule(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("CreateActivityRule code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.DescribeActivityRule(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("DescribeActivityRule code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.DeleteActivityRule(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("DeleteActivityRule code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.ListActivityRules(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListActivityRules code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workflowHandler.TriggerActivityRule(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("TriggerActivityRule code = %v, want Unimplemented", connect.CodeOf(err))
	}
	workerHandler := gateway.WorkerHandler{}
	if _, err := workerHandler.ResetAffinityQueue(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ResetAffinityQueue code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.ShutdownWorker(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ShutdownWorker code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.RecordWorkerHeartbeat(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("RecordWorkerHeartbeat code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.ListWorkers(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListWorkers code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.DescribeWorker(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("DescribeWorker code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.CountWorkers(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("CountWorkers code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.GetWorkerSettings(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetWorkerSettings code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.UpdateWorkerSettings(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("UpdateWorkerSettings code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.ListTaskQueuePartitions(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListTaskQueuePartitions code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.UpdateTaskQueueConfig(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("UpdateTaskQueueConfig code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := workerHandler.GetSystemInfo(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetSystemInfo code = %v, want Unimplemented", connect.CodeOf(err))
	}
	adminHandler := gateway.AdminHandler{Authentication: FakeAPIKeys{}}
	if _, err := adminHandler.AddIndexedAttributes(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("AddIndexedAttributes code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.RemoveIndexedAttributes(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("RemoveIndexedAttributes code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.ListIndexedAttributes(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListIndexedAttributes code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.GetClusterInfo(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetClusterInfo code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.ListClusters(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListClusters code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.AddOrUpdateRemoteCluster(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("AddOrUpdateRemoteCluster code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.RemoveRemoteCluster(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("RemoveRemoteCluster code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.GetReplicationMessages(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetReplicationMessages code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.ListOverrides(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("ListOverrides code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.GetOverride(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetOverride code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.SetOverride(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("SetOverride code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.DeleteOverride(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("DeleteOverride code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.GetQuota(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("GetQuota code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := adminHandler.SetQuota(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("SetQuota code = %v, want Unimplemented", connect.CodeOf(err))
	}
	nsHandler := gateway.NamespaceHandler{Admin: FakeNamespaceAdmin{}}
	if _, err := nsHandler.FailoverNamespace(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("FailoverNamespace code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := nsHandler.SoftDeleteNamespace(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("SoftDeleteNamespace code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := nsHandler.RestoreNamespace(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("RestoreNamespace code = %v, want Unimplemented", connect.CodeOf(err))
	}
	if _, err := nsHandler.DescribeNamespaceRestore(ctx, nil); connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("DescribeNamespaceRestore code = %v, want Unimplemented", connect.CodeOf(err))
	}
	// AuthenticationError/AdminError sentinel mappings (section 7.13).
	if code := connect.CodeOf(gateway.AuthenticationError(authentication.ErrInvalidRole)); code != connect.CodeInvalidArgument {
		t.Errorf("AuthenticationError(ErrInvalidRole) code = %v, want InvalidArgument", code)
	}
	if code := connect.CodeOf(gateway.AuthenticationError(authentication.ErrForbidden)); code != connect.CodePermissionDenied {
		t.Errorf("AuthenticationError(ErrForbidden) code = %v, want PermissionDenied", code)
	}
	if code := connect.CodeOf(gateway.AuthenticationError(persistence.ErrNoRows)); code != connect.CodeInternal {
		t.Errorf("AuthenticationError(other) code = %v, want Internal", code)
	}
	if code := connect.CodeOf(gateway.AdminError(administration.ErrNamespaceNotFound)); code != connect.CodeNotFound {
		t.Errorf("AdminError(ErrNamespaceNotFound) code = %v, want NotFound", code)
	}
	if code := connect.CodeOf(gateway.AdminError(administration.ErrNamespaceExists)); code != connect.CodeAlreadyExists {
		t.Errorf("AdminError(ErrNamespaceExists) code = %v, want AlreadyExists", code)
	}
	if code := connect.CodeOf(gateway.AdminError(administration.ErrInvalidRetention)); code != connect.CodeInvalidArgument {
		t.Errorf("AdminError(ErrInvalidRetention) code = %v, want InvalidArgument", code)
	}
	if code := connect.CodeOf(gateway.AdminError(persistence.ErrNoRows)); code != connect.CodeInternal {
		t.Errorf("AdminError(other) code = %v, want Internal", code)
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

// ListNamespaces returns one fixed namespace.
func (f FakeNamespaceAdmin) ListNamespaces(_ context.Context, _ string, _ int32) ([]administration.Namespace, error) {
	return []administration.Namespace{
		{
			ID:    uuid.NewV7(),
			Name:  TeamX,
			State: administration.StateRegistered,
		},
	}, nil
}

// UpdateNamespace succeeds.
func (f FakeNamespaceAdmin) UpdateNamespace(_ context.Context, _, _ string) error { return nil }

// DeprecateNamespace succeeds.
func (f FakeNamespaceAdmin) DeprecateNamespace(_ context.Context, _ string) error { return nil }

// DeleteNamespace succeeds.
func (f FakeNamespaceAdmin) DeleteNamespace(_ context.Context, _ string, _ bool) error { return nil }
