package worker_test

import (
	"testing"

	"github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/converter"
	"github.com/hambosto/chronos/sdk/worker"
)

// TestRecordedChildrenFold pins the history fold (section 7.3)
// against engine-shaped child event attributes: initiation,
// started, and completed fold into one recorded child keyed by
// the initiating event.
func TestRecordedChildrenFold(t *testing.T) {
	t.Parallel()
	events := []client.HistoryEvent{
		{
			EventID: 5,
			Type:    "ChildWorkflowStartInitiated",
			Data: converter.Payload{
				Data: []byte(`{"workflow_id":"child-1","workflow_type":"Echo","task_queue":"q"}`),
			},
		},
		{
			EventID: 6,
			Type:    "ChildWorkflowStarted",
			Data: converter.Payload{
				Data: []byte(`{"initiated_event_id":5,"workflow_id":"child-1","run_id":"run-1","workflow_type":"Echo"}`),
			},
		},
		{
			EventID: 10,
			Type:    "ChildWorkflowCompleted",
			Data: converter.Payload{
				Data: []byte(`{"result":"echo-ok","initiated_event_id":5,"started_event_id":6,"workflow_id":"child-1","run_id":"run-1","workflow_type":"Echo"}`),
			},
		},
	}
	children := worker.NewWorkflowReplayer().RecordedChildrenFromHistory(events)
	if len(children) != 1 {
		t.Fatalf("children = %d, want 1: %+v", len(children), children)
	}
	child := children[0]
	if !child.Completed || !child.HasResult || string(child.Result) != `"echo-ok"` {
		t.Fatalf("child fold wrong: %+v", child)
	}
	if child.RunID != "run-1" || child.InitiatedEventID != 5 {
		t.Fatalf("child identity wrong: %+v", child)
	}
}
