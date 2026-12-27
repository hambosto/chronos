package gateway_test

import (
	"context"
	"uuid"

	"github.com/hambosto/chronos/internal/administration"
	"github.com/hambosto/chronos/internal/authentication"
	"github.com/hambosto/chronos/internal/execution"
)

// FakeEngine is the hand-written test fake for the gateway engine
// port (section 18a.10).
type FakeEngine struct {
	StartErr error
}

// StartWorkflow records the request and returns a fixed run ID.
func (f FakeEngine) StartWorkflow(_ context.Context, req *execution.StartRequest) (execution.StartOutcome, error) {
	if f.StartErr != nil {
		return execution.StartOutcome{}, f.StartErr
	}
	return execution.StartOutcome{RunID: req.RunID, FirstRunID: req.RunID, Started: true}, nil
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
func (f FakeEngine) SignalOrStartWorkflow(_ context.Context, in *execution.SignalOrStartRequest) (execution.StartOutcome, error) {
	return execution.StartOutcome{RunID: in.Start.RunID, FirstRunID: in.Start.RunID, Started: true}, nil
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

// PollUpdateLongPoll returns a fixed admitted stage.
func (f FakeEngine) PollUpdateLongPoll(_ context.Context, req *execution.UpdateRequest) (execution.UpdateResponse, error) {
	return f.PollUpdate(context.Background(), req)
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

// DescribeNamespaceByID returns a fixed namespace.
func (f FakeNamespaces) DescribeNamespaceByID(_ context.Context, _ uuid.UUID) (administration.Namespace, error) {
	return administration.Namespace{
		ID:               uuid.NewV7(),
		Name:             TeamA,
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
