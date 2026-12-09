package sse

import (
	"strings"
	"testing"
	"time"

	novaApp "denova/internal/app"
	apptask "denova/internal/app/task"
)

func TestCoalesceTaskEventsPreservesExactTextAndLastCursor(t *testing.T) {
	events := []apptask.Event{
		{Cursor: 1, Event: novaApp.AgentEvent{Type: "thinking", Data: map[string]any{"content": "逐", "run_id": "run-1"}}},
		{Cursor: 2, Event: novaApp.AgentEvent{Type: "thinking", Data: map[string]any{"content": "字", "run_id": "run-1"}}},
		{Cursor: 3, Event: novaApp.AgentEvent{Type: "chunk", Data: map[string]any{"content": "正", "run_id": "run-1"}}},
		{Cursor: 4, Event: novaApp.AgentEvent{Type: "chunk", Data: map[string]any{"content": "文", "run_id": "run-1"}}},
	}

	coalesced := coalesceTaskEvents(events)
	if len(coalesced) != 2 {
		t.Fatalf("coalesced events = %#v, want two semantic segments", coalesced)
	}
	if coalesced[0].Cursor != 2 || coalesced[0].Event.DataString("content") != "逐字" {
		t.Fatalf("thinking event = %#v", coalesced[0])
	}
	if coalesced[1].Cursor != 4 || coalesced[1].Event.DataString("content") != "正文" {
		t.Fatalf("narrative event = %#v", coalesced[1])
	}
}

func TestCoalesceTaskEventsKeepsDifferentSourcesSeparate(t *testing.T) {
	events := []apptask.Event{
		{Cursor: 1, Event: novaApp.AgentEvent{Type: "thinking", Data: map[string]any{"content": "root", "run_id": "run-1", "agent_name": "root"}}},
		{Cursor: 2, Event: novaApp.AgentEvent{Type: "thinking", Data: map[string]any{"content": "sub", "run_id": "run-1", "agent_name": "sub"}}},
	}

	if coalesced := coalesceTaskEvents(events); len(coalesced) != 2 {
		t.Fatalf("different display sources were merged: %#v", coalesced)
	}
}

func TestWriteCoalescedTaskEventStreamBatchesProviderDeltasToRenderCadence(t *testing.T) {
	events := make(chan apptask.Event)
	go func() {
		defer close(events)
		for index, text := range []string{"一", "二", "三", "四", "五", "六"} {
			events <- apptask.Event{Cursor: uint64(index + 1), Event: novaApp.AgentEvent{Type: "thinking", Data: map[string]any{"content": text, "run_id": "run-1"}}}
			time.Sleep(20 * time.Millisecond)
		}
	}()

	var written []apptask.Event
	if _, err := writeCoalescedTaskEventStream(events, func(event apptask.Event) error {
		written = append(written, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	content := ""
	for _, event := range written {
		content += event.Event.DataString("content")
	}
	// Six provider deltas span roughly 120 ms. The browser repaints streamed text
	// every 80 ms, so more than a few frames only adds per-frame client work.
	if content != "一二三四五六" || len(written) > 3 || written[len(written)-1].Cursor != 6 {
		t.Fatalf("written stream = %#v, want exact text in at most three frames", written)
	}
}

func TestWriteCoalescedTaskEventStreamFlushesBeforeSemanticBoundary(t *testing.T) {
	events := make(chan apptask.Event, 4)
	events <- apptask.Event{Cursor: 1, Event: novaApp.AgentEvent{Type: "thinking", Data: map[string]any{"content": "保", "run_id": "run-1"}}}
	events <- apptask.Event{Cursor: 2, Event: novaApp.AgentEvent{Type: "thinking", Data: map[string]any{"content": "留", "run_id": "run-1"}}}
	events <- apptask.Event{Cursor: 3, Event: novaApp.AgentEvent{Type: "done", Data: map[string]any{"status": "completed"}}}
	close(events)

	written := make([]apptask.Event, 0, 2)
	last, err := writeCoalescedTaskEventStream(events, func(event apptask.Event) error {
		written = append(written, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if last.Cursor != 0 {
		t.Fatalf("terminal stream result = %#v, want zero event", last)
	}
	if len(written) != 2 || written[0].Cursor != 2 || written[0].Event.DataString("content") != "保留" || written[1].Event.Type != "done" {
		t.Fatalf("written stream = %#v, want exact delta before done", written)
	}
}

func TestWriteCoalescedTaskEventStreamCapsSingleCoalescedFrameBytes(t *testing.T) {
	// Mirror a fast 1.6 MB burst arriving inside a single coalesce window:
	// coalescing must flush bounded frames instead of building one megabyte-scale frame.
	chunk := strings.Repeat("Budget reasoning with no tool boundary. ", 200) // 8000 bytes
	events := make(chan apptask.Event, 200)
	for index := 1; index <= 200; index++ {
		events <- apptask.Event{
			Cursor: uint64(index),
			Event: novaApp.AgentEvent{
				Type: "thinking",
				Data: map[string]any{
					"run_id":             "run-1",
					"display_segment_id": "segment-1",
					"content":            chunk,
				},
			},
		}
	}
	close(events)

	var frames []apptask.Event
	if _, err := writeCoalescedTaskEventStream(events, func(event apptask.Event) error {
		frames = append(frames, event)
		return nil
	}); err != nil {
		t.Fatalf("writeCoalescedTaskEventStream() err = %v", err)
	}
	if len(frames) < 25 {
		t.Fatalf("flushed frames = %d, want at least 25 bounded frames", len(frames))
	}
	totalBytes := 0
	for i, frame := range frames {
		n := len(frame.Event.DataString("content"))
		if n > taskEventCoalesceMaxBytes {
			t.Fatalf("frame %d content length = %d, exceeds cap %d", i, n, taskEventCoalesceMaxBytes)
		}
		totalBytes += n
	}
	if want := 200 * len(chunk); totalBytes != want {
		t.Fatalf("total concatenated content bytes = %d, want %d", totalBytes, want)
	}
}
