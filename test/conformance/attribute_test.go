//go:build integration

package conformance_test

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hambosto/chronos/internal/dispatch"
	"github.com/hambosto/chronos/internal/execution"
	sdkclient "github.com/hambosto/chronos/sdk/client"
	"github.com/hambosto/chronos/sdk/worker"
	"github.com/hambosto/chronos/sdk/workflow"
)

// TestConformance_W14_attributes proves annotations and
// typed indexed attributes (W14, section 7.6/7.11):
// ModifyAnnotations merges and empty-deletes,
// UpsertIndexedAttributes validates registration/types/
// limits, events + catalog update atomically, invalid
// upserts fail the task without mutating the catalog, and
// replay folds the state back (I2 verify).
func TestConformance_W14_attributes(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	h := NewHarness(t, addr)
	ctx := h.Context()
	engine := h.Server().Engine()
	dispatcher := h.Server().Dispatcher()
	nsID := h.NamespaceID()
	nsName := h.Namespace()
	runCtx, runCancel := context.WithCancel(ctx)
	runErr := make(chan error, 1)
	go func() { runErr <- h.Server().Run(runCtx) }()
	t.Cleanup(func() { h.StopTimerServer(runCancel, runErr) })
	for i := 0; i < 50; i++ {
		conn, dialErr := net.DialTimeout("tcp", addr, time.Second)
		if dialErr == nil {
			if err := conn.Close(); err != nil {
				t.Errorf("close listener probe: %v", err)
			}
			break
		}
		if i == 49 {
			t.Fatalf("server never listened on %s: %v", addr, dialErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	cl := h.TimerClient(addr, "attribute-test")

	// Seed registered definitions directly (CRUD is M7.2).
	pool, err := pgxpool.New(ctx, h.DSN())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	defs := []struct{ name, typ string }{
		{
			"CustomerId",
			"Keyword",
		},
		{
			"PriorityScore",
			"Int",
		},
		{
			"Ratio",
			"Double",
		},
		{
			"Flagged",
			"Bool",
		},
		{
			"DueAt",
			"Datetime",
		},
		{
			"Tags",
			"KeywordList",
		},
		{
			"Notes",
			"Text",
		},
	}
	for _, def := range defs {
		if _, err := pool.Exec(ctx,
			`INSERT INTO indexed_attribute_defs (namespace_id, name, type) VALUES ($1,$2,$3)`,
			nsID, def.name, def.typ); err != nil {
			t.Fatalf("seed def %s: %v", def.name, err)
		}
	}

	h.RunTimerWorker(cl, "attr-queue", "attr-worker", func(w *worker.Worker) error {
		return w.RegisterWorkflow("AttrWF", func(wctx workflow.Context, _ any) (any, error) {
			if err := workflow.UpsertAnnotations(wctx, map[string]string{
				"trace":   "abc",
				"drop-me": "",
			}); err != nil {
				return nil, err
			}
			if err := workflow.UpsertIndexedAttributes(wctx, map[string]any{
				"CustomerId":    "c-42",
				"PriorityScore": float64(7),
				"Flagged":       true,
			}); err != nil {
				return nil, err
			}
			return "upserted", nil
		})
	})

	handle, err := cl.ExecuteWorkflow(ctx, &sdkclient.WorkflowOptions{
		ID:           "attr-1",
		TaskQueue:    "attr-queue",
		WorkflowType: "AttrWF",
		Args:         []any{"in"},
		RequestID:    "req-attr-1",
		Annotations: map[string]string{
			"drop-me": "x",
			"keep":    "y",
		},
	})
	if err != nil {
		t.Fatalf("execute AttrWF: %v", err)
	}
	var result string
	getCtx, getCancel := context.WithTimeout(ctx, 30*time.Second)
	defer getCancel()
	if err := handle.Get(getCtx, &result); err != nil {
		t.Fatalf("AttrWF get: %v", err)
	}
	if result != "upserted" {
		t.Fatalf("AttrWF result = %q, want upserted", result)
	}
	events, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "attr-1",
		RunID:       MustRunID(t, handle.RunID()),
		FromEventID: 1,
		Limit:       200,
	})
	if err != nil {
		t.Fatalf("history attr-1: %v", err)
	}
	annotationsSeen := false
	indexedSeen := false
	for _, event := range events {
		switch event.Type {
		case "AnnotationsModified":
			annotationsSeen = true
			var attrs struct {
				Upserted map[string]string `json:"upserted_annotations"`
			}
			if err := json.Unmarshal(event.Data, &attrs); err != nil {
				t.Errorf("annotations decode: %v", err)
			}
			if attrs.Upserted["trace"] != "abc" || attrs.Upserted["drop-me"] != "" {
				t.Errorf("annotations upsert = %v, want trace=abc drop-me empty", attrs.Upserted)
			}
		case "IndexedAttributesUpserted":
			indexedSeen = true
		}
	}
	if !annotationsSeen || !indexedSeen {
		t.Errorf("attr-1 events missing upserts: annotations=%v indexed=%v (%v)", annotationsSeen, indexedSeen, events)
	}
	// Catalog carries merged annotations + indexed attrs in
	// the same transaction (X07-style read-back).
	var catalogAnnotations []byte
	var catalogIndexed []byte
	if err := pool.QueryRow(ctx, `SELECT annotations, indexed_attributes FROM catalog
		WHERE namespace_id = $1 AND workflow_id = $2`, nsID, "attr-1").Scan(
		&catalogAnnotations, &catalogIndexed); err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	var mergedAnnotations map[string]string
	if err := json.Unmarshal(catalogAnnotations, &mergedAnnotations); err != nil {
		t.Fatalf("catalog annotations decode: %v", err)
	}
	if mergedAnnotations["trace"] != "abc" || mergedAnnotations["keep"] != "y" {
		t.Errorf("catalog annotations = %v, want trace=abc keep=y", mergedAnnotations)
	}
	if _, present := mergedAnnotations["drop-me"]; present {
		t.Errorf("catalog annotations still contain drop-me: %v", mergedAnnotations)
	}
	var mergedIndexed map[string]any
	if err := json.Unmarshal(catalogIndexed, &mergedIndexed); err != nil {
		t.Fatalf("catalog indexed decode: %v", err)
	}
	if mergedIndexed["CustomerId"] != "c-42" || mergedIndexed["PriorityScore"] != float64(7) {
		t.Errorf("catalog indexed = %v, want CustomerId=c-42 PriorityScore=7", mergedIndexed)
	}
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID,
		WorkflowID:  "attr-1",
		RunID:       MustRunID(t, handle.RunID()),
	}); err != nil {
		t.Errorf("attr-1 verify (I2): %v", err)
	}

	// --- Raw invalid upserts fail the whole completion and
	// leave the catalog untouched.
	runRawOutcome, err := engine.StartWorkflow(ctx, &execution.StartRequest{
		NamespaceID:  nsID,
		Namespace:    nsName,
		WorkflowID:   "wf-attr-raw",
		WorkflowType: "Order",
		TaskQueue:    "attr-raw",
		RunID:        uuid.NewV7(),
		Input:        []byte(`{}`),
		RequestID:    "req-wf-attr-raw",
		Annotations:  map[string]string{"keep": "me"},
	})
	if err != nil {
		t.Fatalf("start wf-attr-raw: %v", err)
	}
	claim1, err := dispatcher.Poll(ctx, dispatch.PollRequest{
		NamespaceID: nsID,
		Queue:       "attr-raw",
		Identity:    "raw-1",
		Timeout:     10 * time.Second,
	})
	if err != nil {
		t.Fatalf("poll attr-raw: %v", err)
	}
	// Unregistered name.
	unregistered := execution.Command{
		Kind:   "UpsertIndexedAttributes",
		Result: jsontext.Value(`{"indexed_attributes":{"Nope":"x"}}`),
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token:    claim1.Token,
		Commands: []execution.Command{unregistered},
	}); err == nil || !strings.Contains(err.Error(), "BadIndexedAttributes") {
		t.Errorf("unregistered upsert err = %v, want BadIndexedAttributes", err)
	}
	// Wrong type (Int gets a string).
	wrongType := execution.Command{
		Kind:   "UpsertIndexedAttributes",
		Result: jsontext.Value(`{"indexed_attributes":{"PriorityScore":"seven"}}`),
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token:    claim1.Token,
		Commands: []execution.Command{wrongType},
	}); err == nil || !strings.Contains(err.Error(), "BadIndexedAttributes") {
		t.Errorf("wrong-type upsert err = %v, want BadIndexedAttributes", err)
	}
	// Built-in name rejected.
	builtin := execution.Command{
		Kind:   "UpsertIndexedAttributes",
		Result: jsontext.Value(`{"indexed_attributes":{"WorkflowId":"x"}}`),
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token:    claim1.Token,
		Commands: []execution.Command{builtin},
	}); err == nil || !strings.Contains(err.Error(), "BadIndexedAttributes") {
		t.Errorf("built-in upsert err = %v, want BadIndexedAttributes", err)
	}
	// Oversized keyword (>255 chars).
	longValue := strings.Repeat("x", 300)
	longCmd := execution.Command{
		Kind:   "UpsertIndexedAttributes",
		Result: jsontext.Value(`{"indexed_attributes":{"CustomerId":"` + longValue + `"}}`),
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token:    claim1.Token,
		Commands: []execution.Command{longCmd},
	}); err == nil || !strings.Contains(err.Error(), "BadIndexedAttributes") {
		t.Errorf("oversized upsert err = %v, want BadIndexedAttributes", err)
	}
	// Valid upsert succeeds; history still dense from the
	// failed attempts (nothing appended by failures).
	valid := execution.Command{
		Kind:   "UpsertIndexedAttributes",
		Result: jsontext.Value(`{"indexed_attributes":{"CustomerId":"c-99","DueAt":"2026-12-24T00:00:00Z","Tags":["a","b"],"Ratio":1.5}}`),
	}
	if err := engine.CompleteWorkflowTask(ctx, execution.CompleteRequest{
		Token:    claim1.Token,
		Commands: []execution.Command{valid},
	}); err != nil {
		t.Fatalf("valid upsert: %v", err)
	}
	rawEvents, err := engine.GetHistory(ctx, execution.HistoryRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-attr-raw",
		RunID:       runRawOutcome.RunID,
		FromEventID: 1,
		Limit:       200,
	})
	if err != nil {
		t.Fatalf("history wf-attr-raw: %v", err)
	}
	indexedCount := 0
	for _, event := range rawEvents {
		if event.Type == "IndexedAttributesUpserted" {
			indexedCount++
		}
	}
	if indexedCount != 1 {
		t.Errorf("wf-attr-raw IndexedAttributesUpserted = %d, want 1 (failures append nothing)", indexedCount)
	}
	var rawAnnotations []byte
	var rawIndexed []byte
	if err := pool.QueryRow(ctx, `SELECT annotations, indexed_attributes FROM catalog
		WHERE namespace_id = $1 AND workflow_id = $2`, nsID, "wf-attr-raw").Scan(
		&rawAnnotations, &rawIndexed); err != nil {
		t.Fatalf("read raw catalog: %v", err)
	}
	var rawMerged map[string]string
	if err := json.Unmarshal(rawAnnotations, &rawMerged); err != nil {
		t.Fatalf("raw catalog annotations decode: %v", err)
	}
	if rawMerged["keep"] != "me" {
		t.Errorf("raw catalog annotations = %v, want keep=me untouched by failed upserts", rawMerged)
	}
	var rawAttrs map[string]any
	if err := json.Unmarshal(rawIndexed, &rawAttrs); err != nil {
		t.Fatalf("raw catalog indexed decode: %v", err)
	}
	if rawAttrs["CustomerId"] != "c-99" {
		t.Errorf("raw catalog indexed = %v, want CustomerId=c-99", rawAttrs)
	}
	if err := engine.VerifyMutableState(ctx, execution.VerifyRequest{
		NamespaceID: nsID,
		WorkflowID:  "wf-attr-raw",
		RunID:       runRawOutcome.RunID,
	}); err != nil {
		t.Errorf("wf-attr-raw verify (I2): %v", err)
	}
}

// MustRunID parses a run ID string for engine calls
// (attribute-test helper; the architecture scan requires
// exported named helpers per section 18.2).
func MustRunID(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	parsed, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("parse run id %q: %v", raw, err)
	}
	return parsed
}
