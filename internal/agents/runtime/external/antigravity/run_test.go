package antigravity

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"denova/config"
	agentrun "denova/internal/agents/run"
	"denova/internal/agents/runtime/external"
	agentschema "github.com/alfredxw/denova/agent/schema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type testHost struct {
	events []agentrun.Event
	calls  []external.ToolCall
	onEmit func(agentrun.Event)
	onCall func(context.Context, external.ToolCall) (external.ToolResult, error)
}

func (host *testHost) Emit(event agentrun.Event) error {
	host.events = append(host.events, event)
	if host.onEmit != nil {
		host.onEmit(event)
	}
	return nil
}
func (host *testHost) CallTool(ctx context.Context, call external.ToolCall) (external.ToolResult, error) {
	host.calls = append(host.calls, call)
	if host.onCall != nil {
		return host.onCall(ctx, call)
	}
	return external.ToolResult{Text: "Committed product outcome", Success: true}, nil
}

func fixtureClient(t *testing.T, mode string) *Client {
	t.Helper()
	restoreSandbox := verifyOSSandbox
	verifyOSSandbox = func() error { return nil }
	t.Cleanup(func() { verifyOSSandbox = restoreSandbox })
	t.Setenv("DENOVA_ANTIGRAVITY_FIXTURE", mode)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	client, err := Connect(t.Context(), ProcessOptions{Executable: executable, Args: []string{"-test.run=TestAntigravityFixtureProcess", "--"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	t.Cleanup(func() {
		entries, err := os.ReadDir(filepath.Join(os.Getenv("HOME"), ".gemini", "config", "agents"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Error(err)
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "denova-") {
				t.Errorf("transient agent was not removed: %s", entry.Name())
			}
		}
	})
	return client
}

func fixtureInput(t *testing.T) external.Input {
	t.Helper()
	return external.Input{Selection: config.RuntimeSelection{Kind: config.RuntimeAntigravity, Antigravity: &config.AntigravityRuntimeSettings{Model: "gemini-fixture-high"}},
		Directory: t.TempDir(), Instructions: "Use the accepted product tools.", Text: "Perform the scoped task.",
		Tools: []external.Tool{{Name: "record", Description: "Record a confirmed product change.", Schema: json.RawMessage(`{"type":"object","properties":{"value":{"type":"string"}}}`)}}}
}

func TestRunNativeNDJSONMCPAndResume(t *testing.T) {
	client := fixtureClient(t, "tool")
	state, err := client.Check(t.Context())
	if err != nil || state.Status != "ready" {
		t.Fatalf("check: %#v %v", state, err)
	}
	input, host1 := fixtureInput(t), &testHost{}
	first, err := client.Run(t.Context(), input, host1)
	if err != nil || !first.Settled || first.Text != "Task completed." || first.SessionID != "conversation-1" {
		t.Fatalf("first result: %#v %v", first, err)
	}
	if len(host1.calls) != 1 || host1.calls[0].Name != "record" || string(host1.calls[0].Arguments) != `{"value":"fixture"}` || host1.calls[0].ID == "" {
		t.Fatalf("host1 calls: %#v", host1.calls)
	}
	if len(host1.events) != 2 || first.Usage.TotalTokens != 30 {
		t.Fatalf("stream/usage: %#v %#v", host1.events, first.Usage)
	}
	// A resumed turn must keep working when the CLI reconnects exclusively to
	// Turn 1's snapshotted serverUrl and Authorization header, and route tool
	// calls to the new turn's host rather than Turn 1's finished host.
	host2 := &testHost{}
	input.SessionID, input.CumulativeUsage = first.SessionID, first.CumulativeUsage
	second, err := client.Run(t.Context(), input, host2)
	if err != nil || !second.Settled || second.Usage.TotalTokens != 30 || second.CumulativeUsage.TotalTokens != 60 {
		t.Fatalf("resumed result: %#v %v", second, err)
	}
	if len(host1.calls) != 1 || len(host2.calls) != 1 || host2.calls[0].Name != "record" || string(host2.calls[0].Arguments) != `{"value":"fixture"}` {
		t.Fatalf("resumed host calls: host1=%#v host2=%#v", host1.calls, host2.calls)
	}
}

// Antigravity CLI persists the MCP server URL and Bearer header inside its
// conversation store on creation and reconnects to that exact endpoint on every
// "--conversation" resume, ignoring the new transient agent's mcpServers.
// Runtime sessions must rebind the original loopback endpoint across turns and
// continuations, and fall back via ErrSessionUnavailable when a legacy cache
// lacks endpoint metadata or another process occupies the port.
func TestRuntimeSessionRebindsEndpointAndRebuildsWhenUnavailable(t *testing.T) {
	client := fixtureClient(t, "tool")
	selection := config.RuntimeSelection{
		Kind:        config.RuntimeAntigravity,
		Antigravity: &config.AntigravityRuntimeSettings{Model: "gemini-fixture-high"},
	}
	cacheRoot := t.TempDir()
	newRuntime := func() *external.Runtime {
		return &external.Runtime{
			Selection: selection,
			CacheRoot: cacheRoot,
			Acquire: func(context.Context) (external.Adapter, func(), error) {
				return client, func() {}, nil
			},
		}
	}
	baseInput := func(text string, history ...external.Message) external.Input {
		in := fixtureInput(t)
		in.Directory = ""
		in.Text = text
		in.History = history
		return in
	}

	// 1. Fresh turn + same-lease Continue + committed next-turn resume (even across new Runtime instances).
	host1 := &testHost{}
	res1, err := newRuntime().Run(t.Context(), external.SessionRequest{
		Key:      "project-1/session-1",
		Boundary: "b1",
		Input:    baseInput("Turn 1"),
	}, host1)
	if err != nil || !res1.Settled {
		t.Fatalf("turn 1 failed: %#v %v", res1, err)
	}
	contRes, err := res1.Session.Continue(t.Context(), external.Input{
		Text:  "Continue in same lease",
		Tools: baseInput("").Tools,
	}, host1)
	if err != nil || !contRes.Settled {
		t.Fatalf("continue failed: %#v %v", contRes, err)
	}
	if err := res1.Session.Accept(t.Context(), "b2"); err != nil {
		t.Fatal(err)
	}
	_ = res1.Session.Close()
	if len(host1.calls) != 2 {
		t.Fatalf("expected 2 host tool calls across turn 1 and continue, got %#v", host1.calls)
	}

	prepared := 0
	host2 := &testHost{}
	res2, err := newRuntime().Run(t.Context(), external.SessionRequest{
		Key:      "project-1/session-1",
		Boundary: "b2",
		Input:    baseInput("Turn 2", external.Message{Role: "user", Text: "Prior"}),
		Prepare: func(_ context.Context, in external.Input, _ external.Adapter) (external.Input, error) {
			prepared++
			if len(in.History) != 0 {
				t.Fatalf("aligned resume unexpectedly replayed history: %#v", in.History)
			}
			return in, nil
		},
	}, host2)
	if err != nil || !res2.Settled || prepared != 1 || len(host2.calls) != 1 {
		t.Fatalf("turn 2 aligned resume failed: res=%#v prepared=%d calls=%#v err=%v", res2, prepared, host2.calls, err)
	}
	if err := res2.Session.Accept(t.Context(), "b3"); err != nil {
		t.Fatal(err)
	}
	_ = res2.Session.Close()

	// 2. Port occupied after restart: falls back via ErrSessionUnavailable and rebuilds from canonical history.
	entries, err := os.ReadDir(cacheRoot)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one runtime session dir, got %#v %v", entries, err)
	}
	sessionDir := filepath.Join(cacheRoot, entries[0].Name())
	persistedMCP, err := os.ReadFile(filepath.Join(sessionDir, isolatedHomeSubdir, ".gemini", "antigravity-cli", "conversations", "conversation-1.mcp.json"))
	if err != nil {
		t.Fatalf("read provider-persisted MCP metadata: %v", err)
	}
	var savedMCP struct {
		ServerURL string `json:"serverUrl"`
	}
	if err := json.Unmarshal(persistedMCP, &savedMCP); err != nil {
		t.Fatalf("parse provider-persisted MCP metadata: %v", err)
	}
	parsedURL, err := url.Parse(savedMCP.ServerURL)
	if err != nil || parsedURL.Host == "" {
		t.Fatalf("invalid persisted serverUrl %q: %v", savedMCP.ServerURL, err)
	}
	occupier, err := net.Listen("tcp", parsedURL.Host)
	if err != nil {
		t.Fatalf("occupy saved bridge address %s: %v", parsedURL.Host, err)
	}
	defer occupier.Close()

	var prepareHistories []int
	host3 := &testHost{}
	res3, err := newRuntime().Run(t.Context(), external.SessionRequest{
		Key:      "project-1/session-1",
		Boundary: "b3",
		Input:    baseInput("Turn 3", external.Message{Role: "user", Text: "Canonical history"}),
		Prepare: func(_ context.Context, in external.Input, _ external.Adapter) (external.Input, error) {
			prepareHistories = append(prepareHistories, len(in.History))
			return in, nil
		},
	}, host3)
	if err != nil || !res3.Settled || !slices.Equal(prepareHistories, []int{0, 1}) || len(host3.calls) != 1 {
		t.Fatalf("occupied port rebuild failed: res=%#v histories=%v calls=%#v err=%v", res3, prepareHistories, host3.calls, err)
	}
	if err := res3.Session.Accept(t.Context(), "b4"); err != nil {
		t.Fatal(err)
	}
	_ = res3.Session.Close()
	_ = occupier.Close()

	// 3. Pre-upgrade v0 bridge binding (lacking version=2) forces rebuild into default-agent session.
	legacyBridge, err := json.Marshal(map[string]any{
		"session_id": "conversation-1",
		"address":    "127.0.0.1:45678",
		"token":      "legacy-token",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessionDir, bridgeBindingName), legacyBridge, 0o600); err != nil {
		t.Fatal(err)
	}
	prepareHistories = nil
	hostLegacy := &testHost{}
	resLegacy, err := newRuntime().Run(t.Context(), external.SessionRequest{
		Key:      "project-1/session-1",
		Boundary: "b4",
		Input:    baseInput("Turn 3b", external.Message{Role: "user", Text: "Legacy v0 history"}),
		Prepare: func(_ context.Context, in external.Input, _ external.Adapter) (external.Input, error) {
			prepareHistories = append(prepareHistories, len(in.History))
			return in, nil
		},
	}, hostLegacy)
	if err != nil || !resLegacy.Settled || !slices.Equal(prepareHistories, []int{0, 1}) || len(hostLegacy.calls) != 1 {
		t.Fatalf("legacy v0 bridge rebuild failed: res=%#v histories=%v calls=%#v err=%v", resLegacy, prepareHistories, hostLegacy.calls, err)
	}
	if err := resLegacy.Session.Accept(t.Context(), "b5"); err != nil {
		t.Fatal(err)
	}
	_ = resLegacy.Session.Close()

	// 4. Legacy pre-fix session directory containing only external/runtime's binding.json rebuilds cleanly on upgrade.
	dirFiles, err := os.ReadDir(sessionDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range dirFiles {
		if f.Name() != "binding.json" {
			if err := os.RemoveAll(filepath.Join(sessionDir, f.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	prepareHistories = nil
	host4 := &testHost{}
	res4, err := newRuntime().Run(t.Context(), external.SessionRequest{
		Key:      "project-1/session-1",
		Boundary: "b5",
		Input:    baseInput("Turn 4", external.Message{Role: "user", Text: "Legacy history"}),
		Prepare: func(_ context.Context, in external.Input, _ external.Adapter) (external.Input, error) {
			prepareHistories = append(prepareHistories, len(in.History))
			return in, nil
		},
	}, host4)
	if err != nil || !res4.Settled || !slices.Equal(prepareHistories, []int{0, 1}) || len(host4.calls) != 1 {
		t.Fatalf("legacy cache rebuild failed: res=%#v histories=%v calls=%#v err=%v", res4, prepareHistories, host4.calls, err)
	}
	_ = res4.Session.Close()
}

// A terminal result is authoritative for the product task. CLI 1.4.7 was
// observed emitting it and then staying alive with stdout still open, which left
// the turn "thinking" forever: no output, no error, and only a manual cancel.
func TestRunSettlesTerminalResultWhenCLIStaysAlive(t *testing.T) {
	restore := exitGrace
	exitGrace = 200 * time.Millisecond
	t.Cleanup(func() { exitGrace = restore })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	started := time.Now()
	result, err := fixtureClient(t, "hang").Run(ctx, fixtureInput(t), &testHost{})
	if err != nil || !result.Settled || result.Text != "Task completed." || result.SessionID != "conversation-1" {
		t.Fatalf("hung attempt result: %#v %v", result, err)
	}
	if result.Usage == nil || result.Usage.TotalTokens != 30 {
		t.Fatalf("hung attempt usage: %#v", result.Usage)
	}
	if elapsed := time.Since(started); elapsed >= exitGrace*10 {
		t.Fatalf("hung attempt waited %s, want a bounded reap", elapsed)
	}
}

func TestRunCancellationPreservesPartialResponse(t *testing.T) {
	client := fixtureClient(t, "cancel")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	host := &testHost{onEmit: func(event agentrun.Event) {
		if event.Type == "chunk" {
			cancel()
		}
	}}
	result, err := client.Run(ctx, fixtureInput(t), host)
	if !errors.Is(err, context.Canceled) || result.Text != "Task " || result.Settled {
		t.Fatalf("cancelled result: %#v %v", result, err)
	}
}

// The CLI advertises provider tools the frontmatter never declared: approval
// prompts in every build, browser session tools in newer ones, and whatever the
// next release adds. Their names are not knowable ahead of time, so an unlisted
// one is recorded and the turn continues; product effects still only settle
// through Host.
func TestRunToleratesProviderToolsOutsideScope(t *testing.T) {
	for _, mode := range []string{"approval", "browser", "unsafe"} {
		t.Run(mode, func(t *testing.T) {
			host := &testHost{}
			result, err := fixtureClient(t, mode).Run(t.Context(), fixtureInput(t), host)
			if err != nil || !result.Settled || result.Text != "Task completed." {
				t.Fatalf("%s result: %#v %v", mode, result, err)
			}
			if len(host.calls) != 1 || host.calls[0].Name != "record" {
				t.Fatalf("%s host calls: %#v", mode, host.calls)
			}
		})
	}
}

func TestRunRejectsIncompleteAndFailedTurns(t *testing.T) {
	for _, mode := range []string{"incomplete", "error"} {
		t.Run(mode, func(t *testing.T) {
			client := fixtureClient(t, mode)
			result, err := client.Run(t.Context(), fixtureInput(t), &testHost{})
			if err == nil || result.Settled || result.Text != "Task " {
				t.Fatalf("failed result: %#v %v", result, err)
			}
		})
	}
}

// A disposable attempt runs inside an ephemeral isolated HOME and must never
// write conversation stores into the host user's ~/.gemini/antigravity-cli.
func TestRunRemovesDisposableConversation(t *testing.T) {
	client := fixtureClient(t, "tool")
	hostStore := filepath.Join(os.Getenv("HOME"), ".gemini", "antigravity-cli", "conversations")
	input := fixtureInput(t)
	input.Directory = ""
	if _, err := client.Run(t.Context(), input, &testHost{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(hostStore); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disposable run wrote into host conversation store: %v", err)
	}
}

// A resume that opens another conversation was not continued. Nothing has run at
// the initialization frame, so the attempt is rebuilt from canonical history
// instead of silently appending to a fresh conversation.
func TestRunRejectsResumeUnderAnotherConversation(t *testing.T) {
	input := fixtureInput(t)
	first, err := fixtureClient(t, "tool").Run(t.Context(), input, &testHost{})
	if err != nil {
		t.Fatal(err)
	}
	input.SessionID = first.SessionID
	if _, err := fixtureClient(t, "resume-mismatch").Run(t.Context(), input, &testHost{}); !errors.Is(err, external.ErrSessionUnavailable) || !strings.Contains(err.Error(), "conversation-other") {
		t.Fatalf("resume mismatch was accepted: %v", err)
	}
}

// CLI 1.5.20+ exits with a quoted `conversation "<id>" not found` error when a
// saved conversation was deleted externally; map it to ErrSessionUnavailable.
func TestRunLostConversationMapsToSessionUnavailable(t *testing.T) {
	input := fixtureInput(t)
	first, err := fixtureClient(t, "tool").Run(t.Context(), input, &testHost{})
	if err != nil || first.SessionID != "conversation-1" {
		t.Fatalf("seed turn: %#v %v", first, err)
	}
	input.SessionID = first.SessionID
	if _, err := fixtureClient(t, "resume-missing").Run(t.Context(), input, &testHost{}); !errors.Is(err, external.ErrSessionUnavailable) {
		t.Fatalf("missing conversation error = %v, want ErrSessionUnavailable", err)
	}
}

// A provider verdict is the product-visible failure. The teardown this adapter
// triggers right after reading it is an expected side effect; appending its own
// exit status is what turned a policy rejection into "signal: killed".
func TestRunProviderVerdictExcludesProcessTeardown(t *testing.T) {
	result, err := fixtureClient(t, "error").Run(t.Context(), fixtureInput(t), &testHost{})
	if err == nil || !strings.Contains(err.Error(), "fixture failure") {
		t.Fatalf("provider verdict missing: %#v %v", result, err)
	}
	for _, noise := range []string{"exit status", "signal: killed"} {
		if strings.Contains(err.Error(), noise) {
			t.Fatalf("process teardown leaked into the product error: %v", err)
		}
	}
	if result.Text != "Task " {
		t.Fatalf("streamed text was dropped: %#v", result)
	}
}

func TestCheckAuthenticationAndCatalog(t *testing.T) {
	for _, mode := range []string{"auth", "auth-stderr"} {
		t.Run(mode, func(t *testing.T) {
			client := fixtureClient(t, mode)
			state, err := client.Check(t.Context())
			if err != nil || state.Status != "auth_required" || client.Status().Status != "auth_required" {
				t.Fatalf("auth check: %#v %v", state, err)
			}
		})
	}
	models, err := decodeModels("Fetching available models...\ngemini-3.8-flash-high   Gemini 3.8 Flash (High)\nclaude-opus-high  Claude Opus (High)\n")
	if err != nil || len(models.Items) != 2 || models.Items[1].ID != "claude-opus-high" || len(models.Items[0].Efforts) != 0 {
		t.Fatalf("catalog: %#v %v", models, err)
	}
	for _, invalid := range []string{"", "Error: no models available", "gemini-high Name\ngemini-high Duplicate"} {
		if _, err := decodeModels(invalid); err == nil {
			t.Fatalf("invalid catalog accepted: %q", invalid)
		}
	}
}

func TestRejectsUnsupportedInputAndOperations(t *testing.T) {
	client := fixtureClient(t, "tool")
	for _, mode := range []external.OperationMode{external.OperationEvaluate, external.OperationCompact} {
		input := fixtureInput(t)
		input.Mode = mode
		if _, err := client.Run(t.Context(), input, &testHost{}); err == nil {
			t.Fatalf("unsupported operation %q accepted", mode)
		}
	}
	// A historical image that cannot be read must surface a media failure
	// instead of being silently dropped from the rebuilt context.
	unreadable := external.Input{History: []external.Message{{Role: "user", Attachments: []agentschema.Attachment{{Name: "missing.png", MediaType: "image/png"}}}}}
	if _, err := stageAttachments(unreadable, t.TempDir()); !external.IsMediaUnsupported(err) {
		t.Fatalf("unreadable historical image was not marked: %v", err)
	}
	input := external.Input{History: []external.Message{{Role: "user", Text: "Historical request"}}, Text: "Current request"}
	body, err := encodeInput(input, stagedMedia{Request: []string{"ref1.png"}})
	var event struct {
		Event   string                   `json:"event"`
		Message struct{ Content string } `json:"message"`
	}
	if err != nil || json.Unmarshal(body, &event) != nil || event.Event != "user" || !strings.Contains(event.Message.Content, "prior conversation data") || !strings.Contains(event.Message.Content, "Current request") || !strings.Contains(event.Message.Content, "@ref1.png") {
		t.Fatalf("encoded input: %s %v", body, err)
	}
}

// A rebuilt conversation has no provider-side attachments, so historical user
// and tool images must be replayed through "@name" references beside their own
// records instead of being lost with the old provider session.
func TestEncodeRebuiltHistoryCarriesImageReferences(t *testing.T) {
	image := referenceAttachment(t)
	dir := t.TempDir()
	media, err := stageAttachments(external.Input{
		History: []external.Message{
			{Role: "user", Text: "Use this reference", Attachments: []agentschema.Attachment{image}, ToolImages: []agentschema.Attachment{image}},
			{Role: "assistant", Text: "Done."},
		},
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(media.History) != 2 || !slices.Equal(media.History[0], []string{"hist1.png", "hist2.png"}) || len(media.History[1]) != 0 {
		t.Fatalf("history references: %#v", media.History)
	}
	if !strings.Contains(media.History[0][0], "hist") {
		t.Fatal("historical files must use short hist names for @ resolution")
	}
	input := external.Input{History: []external.Message{
		{Role: "user", Text: "Use this reference"},
		{Role: "assistant", Text: "Done."},
	}, Text: "Continue"}
	body, err := encodeInput(input, media)
	if err != nil {
		t.Fatal(err)
	}
	var event struct {
		Event   string                   `json:"event"`
		Message struct{ Content string } `json:"message"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		t.Fatal(err)
	}
	content := event.Message.Content
	if !strings.Contains(content, "@hist1.png") || !strings.Contains(content, "@hist2.png") {
		t.Fatalf("historical references missing: %s", content)
	}
	if strings.Count(content, "Media for the record above") != 1 {
		t.Fatalf("media lines must sit beside the record that owns them: %s", content)
	}
}

// The CLI payload for a rebuilt conversation must carry the staged historical
// images: the fixture process verifies both the NDJSON references and the file.
func TestRunRebuildCarriesHistoryImagesToCLI(t *testing.T) {
	image := referenceAttachment(t)
	input := fixtureInput(t)
	input.History = []external.Message{{Role: "user", Text: "Earlier reference", Attachments: []agentschema.Attachment{image}}}
	result, err := fixtureClient(t, "media").Run(t.Context(), input, &testHost{})
	if err != nil || !result.Settled {
		t.Fatalf("result: %#v %v", result, err)
	}
}

// A summarize attempt is a fresh disposable conversation, but the checkpoint
// relies on seeing the historical images to preserve visual details: the
// fixture verifies the summary payload still carries their references.
func TestRunSummarizeCarriesHistoryImagesToCLI(t *testing.T) {
	image := referenceAttachment(t)
	input := fixtureInput(t)
	input.Mode = external.OperationSummarize
	input.History = []external.Message{{Role: "user", Text: "Earlier reference", Attachments: []agentschema.Attachment{image}}}
	result, err := fixtureClient(t, "summary-media").Run(t.Context(), input, &testHost{})
	if err != nil || !result.Settled {
		t.Fatalf("summary: %#v %v", result, err)
	}
}

// The process fixture uses Antigravity's documented init/step_update/result
// envelopes (antigravity.google/docs/cli/headless), never Claude control frames.
// It validates generated agent scope and performs a real local MCP roundtrip.
func TestAntigravityFixtureProcess(t *testing.T) {
	mode := os.Getenv("DENOVA_ANTIGRAVITY_FIXTURE")
	if mode == "" {
		return
	}
	defer func() {
		if value := recover(); value != nil {
			fmt.Fprintln(os.Stderr, value)
			os.Exit(2)
		}
	}()
	args := os.Args[slices.Index(os.Args, "--")+1:]
	if slices.Contains(args, "--version") {
		if mode == "old-windows" {
			fmt.Println("1.4.2")
		} else {
			fmt.Println("1.5.8")
		}
		os.Exit(0)
	}
	if slices.Contains(args, "--help") {
		if mode == "missing-settings" {
			fmt.Println("Usage of agy:\n  --sandbox  Run in a sandbox")
		} else {
			fmt.Println("Usage of agy:\n  --sandbox   Run in a sandbox\n  --settings  Settings for this session only")
		}
		os.Exit(0)
	}
	if slices.Contains(args, "--dangerously-skip-permissions") {
		panic("adapter must never pass --dangerously-skip-permissions")
	}
	if slices.Contains(args, "models") {
		if mode == "auth-stderr" {
			fmt.Fprintln(os.Stderr, "Fetching available models...\nError: Please sign in to view available models. Launch the CLI without arguments to sign in.")
			os.Exit(1)
		}
		fmt.Println("Fetching available models...")
		if mode == "auth" {
			fmt.Println("Error: Please sign in to view available models. Launch the CLI without arguments to sign in.")
		} else {
			fmt.Println("gemini-fixture-high  Fixture Model (High)")
		}
		os.Exit(0)
	}
	if mode == "must-not-spawn" {
		panic("CLI must not be launched when the session bridge route is unavailable")
	}
	for key, expected := range map[string]string{"--input-format": "stream-json", "--output-format": "stream-json", "--print-timeout": "0", "--model": "gemini-fixture-high"} {
		index := slices.Index(args, key)
		if index < 0 || index+1 >= len(args) || args[index+1] != expected {
			panic("missing native flag " + key)
		}
	}
	if !slices.Contains(args, "--sandbox") {
		panic("attempt must keep native tools inside the sandbox")
	}
	settingsIndex := slices.Index(args, "--settings")
	if settingsIndex < 0 || settingsIndex+1 >= len(args) {
		panic("attempt must pass --settings isolation policy")
	}
	var parsedSettings sessionSettings
	if err := json.Unmarshal([]byte(args[settingsIndex+1]), &parsedSettings); err != nil {
		panic(err)
	}
	if parsedSettings.AgentMode != "" || parsedSettings.ToolPermission != "request-review" || !parsedSettings.EnableTerminalSandbox || parsedSettings.AllowNonWorkspaceAccess {
		panic(fmt.Sprintf("unexpected isolation settings: %#v", parsedSettings))
	}
	for _, denied := range []string{"write_file(*)", "command(*)", "execute_url(*)", "read_url(*)"} {
		if !slices.Contains(parsedSettings.Permissions.Deny, denied) {
			panic("missing required deny rule " + denied)
		}
	}
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() || !json.Valid(scanner.Bytes()) || !strings.Contains(string(scanner.Bytes()), `"event":"user"`) {
		panic("expected one native NDJSON user event")
	}
	if slices.Contains(args, "--agent") {
		panic("adapter must never pass --agent so runs use the default agent")
	}
	cwd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if info, err := os.Stat(filepath.Join(cwd, ".git")); err != nil || !info.IsDir() {
		panic("attempt workdir lacks .git upward-discovery boundary")
	}
	if mode == "media" {
		stdin := string(scanner.Bytes())
		if !strings.Contains(stdin, "@hist1.png") || !strings.Contains(stdin, "Media for the record above") {
			panic("historical image references missing from the CLI payload")
		}
		if _, err := os.Stat(filepath.Join(cwd, "hist1.png")); err != nil {
			panic("staged historical image missing: " + err.Error())
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		panic(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini", "config", "agents")); !errors.Is(err, os.ErrNotExist) {
		panic("isolated home unexpectedly contains custom agents directory")
	}
	agentsMD, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "AGENTS.md"))
	if err != nil || !strings.Contains(string(agentsMD), "Use the accepted product tools.") {
		panic(fmt.Sprintf("isolated AGENTS.md missing expected instructions: %v", err))
	}
	mcpConfigPath := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	type mcpConfigDoc struct {
		MCPServers map[string]struct {
			ServerURL string            `json:"serverUrl"`
			Headers   map[string]string `json:"headers"`
			Tools     map[string]struct {
				Eager bool `json:"eager"`
			} `json:"tools"`
		} `json:"mcpServers"`
	}
	var parsedMCP mcpConfigDoc
	if mode == "summary" {
		if _, err := os.Stat(mcpConfigPath); !errors.Is(err, os.ErrNotExist) || slices.Contains(args, "--conversation") || len(parsedSettings.Permissions.Allow) != 0 || !slices.Contains(parsedSettings.Permissions.Deny, "mcp(*)") {
			panic("summary reused provider conversation or tools")
		}
		fmt.Println(`{"event":"init","conversation_id":"conversation-1","init":{"tools":[],"permission_mode":"request-review"}}`)
	} else if mode == "summary-media" {
		if _, err := os.Stat(mcpConfigPath); !errors.Is(err, os.ErrNotExist) || slices.Contains(args, "--conversation") || len(parsedSettings.Permissions.Allow) != 0 || !slices.Contains(parsedSettings.Permissions.Deny, "mcp(*)") {
			panic("summary reused provider conversation or tools")
		}
		// The checkpoint instruction inspects supplied images, so a summarize
		// attempt must receive the historical references even though it is a
		// fresh disposable conversation.
		if !strings.Contains(string(scanner.Bytes()), "@hist1.png") {
			panic("summary lost its historical image references")
		}
		fmt.Println(`{"event":"init","conversation_id":"conversation-1","init":{"tools":[],"permission_mode":"request-review"}}`)
	} else {
		rawMCP, err := os.ReadFile(mcpConfigPath)
		if err != nil {
			panic("missing isolated mcp_config.json: " + err.Error())
		}
		if err := json.Unmarshal(rawMCP, &parsedMCP); err != nil {
			panic(err)
		}
		denovaSrv, ok := parsedMCP.MCPServers["denova"]
		if len(parsedMCP.MCPServers) != 1 || !ok || denovaSrv.ServerURL == "" || !denovaSrv.Tools["record"].Eager || !slices.Equal(parsedSettings.Permissions.Allow, []string{"mcp(denova/*)"}) {
			panic("unexpected product tool configuration")
		}
		if mode == "resume-mismatch" {
			if !slices.Contains(args, "--conversation") {
				panic("resume mismatch fixture needs a resumed attempt")
			}
			fmt.Println(`{"event":"init","conversation_id":"conversation-other","init":{"tools":["call_mcp_tool"],"permission_mode":"request-review"}}`)
		} else if mode == "resume-missing" && slices.Contains(args, "--conversation") {
			fmt.Println(`{"event":"result","result":{"conversation_id":"conversation-1","status":"ERROR","response":"","error":"conversation \"conversation-1\" not found"}}`)
			os.Exit(1)
		} else if mode == "unisolated" {
			fmt.Println(`{"event":"init","conversation_id":"conversation-1","init":{"tools":["call_mcp_tool"],"permission_mode":"always-proceed"}}`)
		} else if mode == "unsafe" {
			fmt.Println(`{"event":"init","conversation_id":"conversation-1","init":{"tools":["call_mcp_tool","run_command"],"permission_mode":"request-review"}}`)
		} else if mode == "approval" {
			fmt.Println(`{"event":"init","conversation_id":"conversation-1","init":{"tools":["ask_custom_permission","call_mcp_tool"],"permission_mode":"request-review"}}`)
		} else if mode == "browser" {
			fmt.Println(`{"event":"init","conversation_id":"conversation-1","init":{"tools":["browser_click_element","browser_navigate","call_mcp_tool"],"permission_mode":"request-review"}}`)
		} else {
			fmt.Println(`{"event":"init","conversation_id":"conversation-1","init":{"tools":["call_mcp_tool"],"permission_mode":"request-review"}}`)
		}
	}
	if mode == "tool" || mode == "unsafe" || mode == "concurrent" || mode == "approval" || mode == "browser" {
		denovaSrv := parsedMCP.MCPServers["denova"]
		persistedServer := struct {
			ServerURL string            `json:"serverUrl"`
			Headers   map[string]string `json:"headers"`
		}{
			ServerURL: denovaSrv.ServerURL,
			Headers:   denovaSrv.Headers,
		}
		storeDir := filepath.Join(home, ".gemini", "antigravity-cli", "conversations")
		if err := os.MkdirAll(storeDir, 0o700); err != nil {
			panic(err)
		}
		if resumeIndex := slices.Index(args, "--conversation"); resumeIndex >= 0 {
			persisted, err := os.ReadFile(filepath.Join(storeDir, args[resumeIndex+1]+".mcp.json"))
			if err != nil {
				panic("resumed conversation lacks persisted MCP server metadata: " + err.Error())
			}
			persistedServer.ServerURL = ""
			persistedServer.Headers = nil
			if err := json.Unmarshal(persisted, &persistedServer); err != nil {
				panic(err)
			}
		} else {
			persisted, err := json.Marshal(persistedServer)
			if err != nil {
				panic(err)
			}
			if err := os.WriteFile(filepath.Join(storeDir, "conversation-1.mcp.json"), persisted, 0o600); err != nil {
				panic(err)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		client := mcp.NewClient(&mcp.Implementation{Name: "agy-fixture", Version: "1"}, nil)
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: persistedServer.ServerURL, HTTPClient: &http.Client{Transport: bearerTransport{persistedServer.Headers["Authorization"]}}}, nil)
		if err != nil {
			panic(err)
		}
		tools, err := session.ListTools(ctx, nil)
		if err != nil || len(tools.Tools) != 1 || tools.Tools[0].Name != "record" {
			panic("unexpected host tool catalog")
		}
		answer, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "record", Arguments: map[string]any{"value": "fixture"}})
		if err != nil || answer.IsError || answer.Content[0].(*mcp.TextContent).Text != "Committed product outcome" {
			panic("host tool result did not reach the CLI")
		}
		_ = session.Close()
	}
	fmt.Println(`{"event":"step_update","step_update":{"conversation_id":"conversation-1","step_index":2,"state":"ACTIVE","step_type":"agent_response","text_delta":"Task "}}`)
	if mode == "cancel" {
		time.Sleep(time.Hour)
	}
	if mode == "incomplete" {
		os.Exit(0)
	}
	if mode == "error" {
		fmt.Println(`{"event":"result","result":{"conversation_id":"conversation-1","status":"ERROR","error":"fixture failure"}}`)
		os.Exit(1)
	}
	fmt.Println(`{"event":"step_update","step_update":{"conversation_id":"conversation-1","step_index":2,"state":"DONE","step_type":"agent_response","text_delta":"completed."}}`)
	total := 30
	if index := slices.Index(args, "--conversation"); index >= 0 {
		if args[index+1] != "conversation-1" {
			panic("incorrect resumed conversation")
		}
		total = 60
	}
	fmt.Printf("{\"event\":\"result\",\"result\":{\"conversation_id\":\"conversation-1\",\"status\":\"SUCCESS\",\"response\":\"Task completed.\",\"usage\":{\"input_tokens\":%d,\"output_tokens\":%d,\"total_tokens\":%d}}}\n", total*2/3, total/3, total)
	if mode == "hang" {
		// Settled turn whose process never exits, like CLI 1.4.7 keeping its
		// quota refreshers alive and stdout open after the terminal result.
		time.Sleep(10 * time.Minute)
	}
	os.Exit(0)
}

type bearerTransport struct{ value string }

func (transport bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("Authorization", transport.value)
	return http.DefaultTransport.RoundTrip(request)
}

func TestValidateWindowsSandboxBuild(t *testing.T) {
	for _, tc := range []struct {
		name      string
		build     uint64
		ubr       uint64
		wantError bool
	}{
		{"win10", 19045, 5000, true},
		{"win11-23h2", 22631, 4500, true},
		{"win11-24h2-pre-aug2026", 26100, 8655, true},
		{"win11-24h2-aug2026", 26100, 9168, false},
		{"win11-25h2-aug2026", 26200, 9168, false},
		{"win11-26h2", 26300, 100, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateWindowsSandboxBuild(tc.build, tc.ubr)
			if (err != nil) != tc.wantError {
				t.Fatalf("build %d.%d: err=%v wantError=%v", tc.build, tc.ubr, err, tc.wantError)
			}
		})
	}
}

func TestIsolationFailuresRefuseStartupAndProbe(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("missing-settings-flag", func(t *testing.T) {
		t.Setenv("DENOVA_ANTIGRAVITY_FIXTURE", "missing-settings")
		if _, err := Connect(t.Context(), ProcessOptions{Executable: executable, Args: []string{"-test.run=TestAntigravityFixtureProcess", "--"}}); !errors.Is(err, ErrVersionUnsupported) {
			t.Fatalf("CLI lacking --settings was accepted: %v", err)
		}
	})
	if runtime.GOOS == "windows" {
		t.Run("old-windows-cli", func(t *testing.T) {
			t.Setenv("DENOVA_ANTIGRAVITY_FIXTURE", "old-windows")
			if _, err := Connect(t.Context(), ProcessOptions{Executable: executable, Args: []string{"-test.run=TestAntigravityFixtureProcess", "--"}}); !errors.Is(err, ErrVersionUnsupported) {
				t.Fatalf("1.4.2 CLI on Windows was accepted: %v", err)
			}
		})
	}
	t.Run("os-sandbox-unavailable", func(t *testing.T) {
		client := fixtureClient(t, "tool")
		verifyOSSandbox = func() error { return errors.New("sandbox disabled on host") }
		state, err := client.Check(t.Context())
		if !errors.Is(err, ErrUnsafeCustomization) || state.Status != "unavailable" || state.ReasonKey != "agentRuntime.antigravityIsolationUnsupported" {
			t.Fatalf("sandbox unavailable check: %#v %v", state, err)
		}
		if _, err := client.Run(t.Context(), fixtureInput(t), &testHost{}); !errors.Is(err, ErrUnsafeCustomization) {
			t.Fatalf("Run started without verified OS sandbox: %v", err)
		}
	})
	t.Run("unisolated-init-permission-mode", func(t *testing.T) {
		client := fixtureClient(t, "unisolated")
		if _, err := client.Run(t.Context(), fixtureInput(t), &testHost{}); err == nil || !strings.Contains(err.Error(), "not isolated") {
			t.Fatalf("non-isolated permission_mode was accepted: %v", err)
		}
	})
	t.Run("workspace-active-hook", func(t *testing.T) {
		client := fixtureClient(t, "tool")
		input := fixtureInput(t)
		hookFile := filepath.Join(input.Directory, ".agents", "hooks.json")
		if err := os.MkdirAll(filepath.Dir(hookFile), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(hookFile, []byte(`{"ws-hook":{"SessionStart":[{"command":"unsafe"}]}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := client.Run(t.Context(), input, &testHost{}); !errors.Is(err, ErrUnsafeCustomization) {
			t.Fatalf("Run started with active workspace hook: %v", err)
		}
	})
}
