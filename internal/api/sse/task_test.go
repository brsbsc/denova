package sse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	agentrun "denova/internal/agents/run"
	novaApp "denova/internal/app"
	apptask "denova/internal/app/task"
	"denova/internal/observability"
)

func TestGameTurnReplayMarkerDoesNotMutateLiveEvent(t *testing.T) {
	for _, data := range []any{novaApp.InteractiveTurnPersistedEvent{StoryID: "story"}, map[string]any{"story_id": "story"}} {
		event := novaApp.AgentEvent{Type: "interactive_turn_persisted", Data: data}
		replayed, err := json.Marshal(markReplayedGameTurn(event).Data)
		if err != nil {
			t.Fatal(err)
		}
		live, err := json.Marshal(event.Data)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(replayed, []byte(`"replayed":true`)) || bytes.Contains(live, []byte(`"replayed"`)) {
			t.Fatalf("replay marker leaked into live event: replay=%s live=%s", replayed, live)
		}
	}
}

func TestSSEWriteHandlerPreservesRawToolInputDeltas(t *testing.T) {
	var buf bytes.Buffer
	writeSSE := newSSEWriteHandler(context.Background(), &buf)
	writeRawToolInputSSEEvents(t, writeSSE)

	got := buf.String()
	if !strings.Contains(got, "第一行") || !strings.Contains(got, "第二行") {
		t.Fatalf("SSE output should preserve every raw tool input delta, got %q", got)
	}
	if !strings.Contains(got, "id: 1\n") || !strings.Contains(got, "id: 4\n") {
		t.Fatalf("SSE output should include monotonic display cursors, got %q", got)
	}
	if strings.Contains(got, `"sse_hidden_fields"`) {
		t.Fatalf("raw tool input must not acquire presentation metadata, got %q", got)
	}
}

func TestUIWriteHandlerUsesFullReplayProtocolWithoutMisleadingEventCursor(t *testing.T) {
	var buf bytes.Buffer
	handler := newUIWriteHandler(context.Background(), &buf)
	if err := handler.Handle(apptask.Event{Cursor: 9, Event: agentrun.Event{
		Type: "chunk", Data: map[string]any{"content": "继续"},
	}}); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); strings.Contains(got, "id: 9") || !strings.Contains(got, `"type":"text-delta"`) {
		t.Fatalf("UI stream must rely on full replay rather than event-level suffix IDs, got %q", got)
	}
}

func TestTaskCheckpointCommitsCursorOnlyAfterCompleteLegacyReplay(t *testing.T) {
	checkpoint := apptask.DisplayCheckpoint{
		Version: 1, Cursor: 19, Complete: true,
		Events: []agentrun.Event{
			{Type: "thinking", Data: map[string]any{"content": "完整思考"}},
			{Type: "chunk", Data: map[string]any{"content": "完整正文"}},
		},
	}
	var buf bytes.Buffer
	committed, err := writeTaskCheckpoint(&buf, checkpoint, newSSEWriteHandler(context.Background(), &buf))
	if err != nil {
		t.Fatal(err)
	}
	if !committed {
		t.Fatal("complete checkpoint was not committed")
	}
	got := buf.String()
	start := strings.Index(got, "event: task_checkpoint")
	thinking := strings.Index(got, "event: thinking")
	content := strings.Index(got, "event: chunk")
	commit := strings.Index(got, "id: 19\nevent: task_checkpoint_committed")
	if start < 0 || thinking <= start || content <= thinking || commit <= content {
		t.Fatalf("checkpoint frame order = %q", got)
	}
	if strings.Contains(got[:commit], "id: 0") {
		t.Fatalf("checkpoint envelope must not overwrite Last-Event-ID before commit: %q", got)
	}
}

func TestIncompleteTaskCheckpointRequiresRehydrateWithoutCursorCommitOrReplay(t *testing.T) {
	checkpoint := apptask.DisplayCheckpoint{
		Version: 1, Cursor: 41, Complete: false, PersistenceRequired: true,
		Events: []agentrun.Event{
			{Type: "agent_cycle_started", Data: map[string]any{"operation_id": "operation-1"}},
			{Type: "thinking", Data: map[string]any{"content": "must-not-look-complete"}},
		},
	}
	var buf bytes.Buffer
	committed, err := writeTaskCheckpoint(&buf, checkpoint, newSSEWriteHandler(context.Background(), &buf))
	if err != nil {
		t.Fatal(err)
	}
	if committed {
		t.Fatal("incomplete checkpoint advanced the reconnect cursor")
	}
	got := buf.String()
	if !strings.Contains(got, "event: task_rehydrate_required") || !strings.Contains(got, "agent_stream.rehydrate_required") {
		t.Fatalf("incomplete checkpoint did not request canonical rehydrate: %q", got)
	}
	if !strings.Contains(got, `"persistence_required":true`) {
		t.Fatalf("incomplete Agent-cycle checkpoint lost its persistence barrier: %q", got)
	}
	if strings.Contains(got, "task_checkpoint_committed") || strings.Contains(got, "id: 0") || strings.Contains(got, "id: 41") || strings.Contains(got, "must-not-look-complete") {
		t.Fatalf("incomplete checkpoint replayed or committed omitted output: %q", got)
	}
}

func TestWritingUICheckpointUsesCompleteProjectionOrExplicitRehydrateError(t *testing.T) {
	t.Run("complete", func(t *testing.T) {
		var buf bytes.Buffer
		committed, err := writeUITaskCheckpoint(newUIWriteHandler(context.Background(), &buf), apptask.DisplayCheckpoint{
			Version: 1, Cursor: 7, Complete: true,
			Events: []agentrun.Event{
				{Type: "thinking", Data: map[string]any{"content": "完整思考"}},
				{Type: "chunk", Data: map[string]any{"content": "完整正文"}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		got := buf.String()
		if !committed || !strings.Contains(got, "完整思考") || !strings.Contains(got, "完整正文") {
			t.Fatalf("Writing checkpoint replay = committed:%t output:%q", committed, got)
		}
	})

	t.Run("incomplete", func(t *testing.T) {
		var buf bytes.Buffer
		committed, err := writeUITaskCheckpoint(newUIWriteHandler(context.Background(), &buf), apptask.DisplayCheckpoint{
			Version: 1, TaskID: "writing-task-8", Cursor: 8, Complete: false,
			Events: []agentrun.Event{{Type: "thinking", Data: map[string]any{"content": "partial-thinking"}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		got := buf.String()
		if committed || !strings.Contains(got, "Display history exceeded the recovery budget") ||
			!strings.Contains(got, `"event":"task_rehydrate_required"`) ||
			!strings.Contains(got, `"code":"agent_stream.rehydrate_required"`) ||
			!strings.Contains(got, `"task_id":"writing-task-8"`) {
			t.Fatalf("Writing incomplete checkpoint = committed:%t output:%q", committed, got)
		}
		if strings.Contains(got, "partial-thinking") {
			t.Fatalf("Writing UI treated incomplete output as a replay: %q", got)
		}
	})
}

func TestSSEErrorIncludesRequestID(t *testing.T) {
	ctx := observability.WithRequestID(context.Background(), "0198-sse-request")
	var buf bytes.Buffer
	writeSSE := newSSEWriteHandler(ctx, &buf)
	if err := writeSSE(apptask.Event{Cursor: 12, Event: agentrun.Event{
		Type: "error",
		Data: map[string]any{"message": "生成失败"},
	}}); err != nil {
		t.Fatal(err)
	}

	got := buf.String()
	if !strings.Contains(got, `"request_id":"0198-sse-request"`) {
		t.Fatalf("SSE error omitted request_id: %q", got)
	}
	if !strings.Contains(got, `"message":"生成失败"`) || !strings.Contains(got, `"backend_version"`) {
		t.Fatalf("SSE error omitted user-visible Log ID: %q", got)
	}
}

func TestCheckpointRehydratePayloadUsesIndependentPersistenceBarrier(t *testing.T) {
	data := taskRehydrateRequiredData(apptask.DisplayCheckpoint{
		Settled:                 true,
		Status:                  apptask.Failed,
		TerminalReason:          "provider failed after acceptance",
		TerminalReasonTruncated: true,
		PersistenceRequired:     true,
	})
	if data["persistence_required"] != true {
		t.Fatalf("rehydrate payload persistence barrier = %#v", data["persistence_required"])
	}
	if data["status"] != apptask.Failed || data["terminal_reason"] != "provider failed after acceptance" || data["terminal_reason_truncated"] != true {
		t.Fatalf("rehydrate payload terminal outcome = %#v", data)
	}
}

func writeRawToolInputSSEEvents(t *testing.T, writeSSE func(apptask.Event) error) {
	t.Helper()
	write := func(cursor uint64, event agentrun.Event) error {
		return writeSSE(apptask.Event{Cursor: cursor, Event: event})
	}
	if err := write(1, agentrun.Event{Type: "tool_call", Data: map[string]interface{}{
		"agent_kind": agentrun.AgentKindIDE,
		"id":         "call-1",
		"name":       "write",
		"args":       "",
	}}); err != nil {
		t.Fatalf("write tool_call failed: %v", err)
	}
	if err := write(2, agentrun.Event{Type: "tool_args_delta", Data: map[string]interface{}{
		"agent_kind": agentrun.AgentKindIDE,
		"id":         "call-1",
		"name":       "write",
		"delta":      `{"path":"chapters/ch02.md","content":"第一行`,
	}}); err != nil {
		t.Fatalf("write first delta failed: %v", err)
	}
	if err := write(3, agentrun.Event{Type: "tool_args_delta", Data: map[string]interface{}{
		"agent_kind": agentrun.AgentKindIDE,
		"id":         "call-1",
		"name":       "write",
		"delta":      `\n第二行"}`,
	}}); err != nil {
		t.Fatalf("write suppressed delta failed: %v", err)
	}
	if err := write(4, agentrun.Event{Type: "tool_result", Data: map[string]interface{}{
		"id":      "call-1",
		"name":    "write",
		"content": "Updated file chapters/ch02.md",
	}}); err != nil {
		t.Fatalf("write tool_result failed: %v", err)
	}
}

func TestUIWriteHandlerDefersReanchorWhileHistoryCannotTakeOver(t *testing.T) {
	var buf bytes.Buffer
	handler := newUIWriteHandler(context.Background(), &buf)
	handler.budget = 256
	events := []apptask.Event{
		{Cursor: 1, Event: agentrun.Event{Type: "thinking", Data: map[string]any{"run_id": "run", "content": strings.Repeat("思", 400)}}},
		{Cursor: 2, Event: agentrun.Event{Type: "tool_call", Data: map[string]any{"run_id": "run", "id": "call-1", "name": "read", "args": "{}"}}},
		{Cursor: 3, Event: agentrun.Event{Type: "tool_result", Data: map[string]any{"run_id": "run", "id": "call-1", "content": "chapter"}}},
	}
	for _, item := range events[:2] {
		// Over budget, but a reasoning segment or tool call is still open:
		// history cannot replace the live message without loss.
		if err := handler.HandleLive(item); err != nil {
			t.Fatalf("event %d: %v", item.Cursor, err)
		}
	}
	if err := handler.HandleLive(events[2]); !errors.Is(err, errUIStreamReanchor) {
		t.Fatalf("completed tool batch over budget = %v, want re-anchor", err)
	}
	if err := writeUIReanchor(handler, "writing-task-3", events[2].Cursor); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, `"event":"task_rehydrate_required"`) || !strings.Contains(got, `"task_id":"writing-task-3"`) ||
		!strings.Contains(got, `"cursor":3`) || !strings.Contains(got, `"lossless":true`) || !strings.Contains(got, `"settled":false`) {
		t.Fatalf("re-anchor frame lost the Task suffix identity: %q", got)
	}
	if !strings.Contains(got, `"type":"finish"`) || strings.Contains(got, `"type":"error"`) || strings.Contains(got, `"type":"tool-output-error"`) {
		t.Fatalf("re-anchor must end the connection cleanly: %q", got)
	}
}

func TestUIWriteHandlerKeepsStreamingWithinBudget(t *testing.T) {
	var buf bytes.Buffer
	handler := newUIWriteHandler(context.Background(), &buf)
	for cursor, eventType := range []string{"tool_call", "tool_result"} {
		if err := handler.HandleLive(apptask.Event{Cursor: uint64(cursor + 1), Event: agentrun.Event{
			Type: eventType, Data: map[string]any{"run_id": "run", "id": "call-1", "name": "read", "args": "{}", "content": "chapter"},
		}}); err != nil {
			t.Fatalf("%s within budget: %v", eventType, err)
		}
	}
}

func TestUIReplayOverBudgetReanchorsInsteadOfResendingIt(t *testing.T) {
	thinking := func(content string) agentrun.Event {
		return agentrun.Event{Type: "thinking", Data: map[string]any{"run_id": "run", "display_segment_id": "segment-1", "content": content}}
	}
	toolCall := agentrun.Event{Type: "tool_call", Data: map[string]any{"run_id": "run", "id": "call-1", "name": "read", "args": "{}"}}
	toolResult := agentrun.Event{Type: "tool_result", Data: map[string]any{"run_id": "run", "id": "call-1", "content": "chapter"}}
	large := strings.Repeat("思", uiLiveMessageBudgetBytes/3+1)
	for _, test := range []struct {
		name   string
		events []agentrun.Event
		want   bool
	}{
		{name: "large completed tool batch", events: []agentrun.Event{thinking(large), toolCall, toolResult}, want: true},
		{name: "small completed tool batch", events: []agentrun.Event{thinking("short"), toolCall, toolResult}, want: false},
		{name: "large with an open segment", events: []agentrun.Event{thinking(large)}, want: false},
		{name: "large with an open tool call", events: []agentrun.Event{thinking(large), toolCall}, want: false},
		{name: "large but already finished", events: []agentrun.Event{thinking(large), toolCall, toolResult, {Type: "done", Data: map[string]any{}}}, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := uiReplayExceedsLiveBudget(context.Background(), test.events); got != test.want {
				t.Fatalf("uiReplayExceedsLiveBudget() = %t, want %t", got, test.want)
			}
		})
	}
}
