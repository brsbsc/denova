package antigravity

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agentrun "denova/internal/agents/run"
	"denova/internal/agents/runtime/external"
)

func TestConcurrentRunsIsolateHomesAndPreserveHostConfig(t *testing.T) {
	client := fixtureClient(t, "concurrent")
	configRoot := filepath.Join(os.Getenv("HOME"), ".gemini", "config")
	userAgent := filepath.Join(configRoot, "agents", "my-agent", "agent.md")
	userHooks := filepath.Join(configRoot, "hooks.json")
	userMCP := filepath.Join(configRoot, "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(userAgent), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userAgent, []byte("User-owned definition"), 0o600); err != nil {
		t.Fatal(err)
	}
	hooksBody := `{"active":{"SessionStart":[{"command":"host-only"}]}}`
	if err := os.WriteFile(userHooks, []byte(hooksBody), 0o600); err != nil {
		t.Fatal(err)
	}
	mcpBody := `{"mcpServers":{"host-only":{"serverUrl":"http://127.0.0.1:9999/mcp"}}}`
	if err := os.WriteFile(userMCP, []byte(mcpBody), 0o600); err != nil {
		t.Fatal(err)
	}

	started, release, done := make(chan struct{}, 2), make(chan struct{}), make(chan error, 2)
	inputs := []external.Input{fixtureInput(t), fixtureInput(t)}
	for _, input := range inputs {
		go func() {
			defer func() {
				if value := recover(); value != nil {
					done <- fmt.Errorf("concurrent run panicked: %v", value)
				}
			}()
			host := &testHost{onCall: func(ctx context.Context, _ external.ToolCall) (external.ToolResult, error) {
				started <- struct{}{}
				select {
				case <-release:
					return external.ToolResult{Text: "Committed product outcome", Success: true}, nil
				case <-ctx.Done():
					return external.ToolResult{}, ctx.Err()
				}
			}}
			_, err := client.Run(t.Context(), input, host)
			done <- err
		}()
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("concurrent host calls did not arrive")
		}
	}
	close(release)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(configRoot, "agents"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "my-agent" {
		t.Fatalf("host agents directory modified: %#v %v", entries, err)
	}
	for path, want := range map[string]string{
		userAgent: "User-owned definition",
		userHooks: hooksBody,
		userMCP:   mcpBody,
	} {
		if body, err := os.ReadFile(path); err != nil || string(body) != want {
			t.Fatalf("host file %s changed: %q %v", path, body, err)
		}
	}
}

// This smoke test uses the native installed executable without model turns or
// sign-in prompts. It independently checks that the isolated HOME + bounded
// workdir exposes only Denova's MCP server and zero custom agents.
func TestInstalledAntigravityDiscovery(t *testing.T) {
	executable := os.Getenv("DENOVA_TEST_ANTIGRAVITY_EXE")
	if executable == "" {
		t.Skip("set DENOVA_TEST_ANTIGRAVITY_EXE to verify native CLI discovery")
	}
	hostHome, err := os.MkdirTemp("", "denova-agy-host-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(hostHome) })
	sessionDir, err := os.MkdirTemp("", "denova-agy-sess-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sessionDir) })

	// Populate host global custom agent and MCP server; isolated discovery must ignore both.
	if err := os.MkdirAll(filepath.Join(hostHome, ".gemini", "config", "agents"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostHome, ".gemini", "config", "agents", "host-only.md"), []byte("---\nname: host-only\ndescription: host agent\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostHome, ".gemini", "config", "mcp_config.json"), []byte(`{"mcpServers":{"host-only":{"serverUrl":"http://127.0.0.1:19998/mcp"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", hostHome)
	t.Setenv("USERPROFILE", hostHome)
	ctx, cancel := context.WithTimeout(t.Context(), infrastructureTimeout*2)
	defer cancel()
	client, err := Connect(ctx, ProcessOptions{Executable: executable})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	input := fixtureInput(t)
	bridge, err := startBridge(ctx, input.Tools, &testHost{}, cancel)
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.close()

	workDir, err := prepareAttemptWorkdir(sessionDir)
	if err != nil {
		t.Fatal(err)
	}
	isolatedHome := filepath.Join(sessionDir, isolatedHomeSubdir)
	finalizeHome, err := prepareIsolatedHome(hostHome, isolatedHome, input, bridge)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = finalizeHome() }()

	agentsCmd := client.command(ctx, "agents")
	agentsCmd.Dir = workDir
	agentsCmd.Env = isolatedHomeEnv(agentsCmd.Env, isolatedHome)
	agentsOut, err := agentsCmd.Output()
	if err != nil {
		t.Fatalf("agy agents failed: %v", err)
	}
	if strings.Contains(string(agentsOut), "host-only") || strings.Contains(string(agentsOut), "denova-") {
		t.Fatalf("isolated agy agents leaked custom agents: %q", agentsOut)
	}

	mcpCmd := client.command(ctx, "mcp", "list")
	mcpCmd.Dir = workDir
	mcpCmd.Env = isolatedHomeEnv(mcpCmd.Env, isolatedHome)
	mcpCmd.Stderr = nil
	mcpOut, err := mcpCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("agy mcp list failed: %v (%s)", err, mcpOut)
	}
	if !strings.Contains(string(mcpOut), "denova") || strings.Contains(string(mcpOut), "host-only") {
		t.Fatalf("isolated agy mcp list unexpected output: %q", mcpOut)
	}
	t.Logf("Native Antigravity %s isolated discovery passed (agents empty, MCP=denova only)", client.Version())
}

func TestInstalledAntigravityCatalog(t *testing.T) {
	executable := os.Getenv("DENOVA_TEST_ANTIGRAVITY_EXE")
	if executable == "" {
		t.Skip("set DENOVA_TEST_ANTIGRAVITY_EXE to verify native CLI catalog diagnostics")
	}
	home, err := os.MkdirTemp("", "denova-agy-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	client, err := Connect(t.Context(), ProcessOptions{Executable: executable})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err := client.Models(t.Context()); !errors.Is(err, errAuthenticationRequired) {
		t.Fatalf("native unauthenticated catalog check: %v", err)
	}
}

// Exercises real permission enforcement and 1x default-agent trajectory on the
// signed-in host account: built-in file write and shell command tools must be
// denied while scoped Denova MCP tools execute across initial and resumed turns,
// and CLI logs must confirm agentScript=false.
func TestInstalledAntigravityPermissionsEnforced(t *testing.T) {
	executable := os.Getenv("DENOVA_TEST_ANTIGRAVITY_EXE")
	if executable == "" {
		t.Skip("set DENOVA_TEST_ANTIGRAVITY_EXE to verify real CLI permission enforcement")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	client, err := Connect(ctx, ProcessOptions{Executable: executable})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	state, models, err := client.Probe(ctx)
	if state.Status == "auth_required" {
		t.Skip("Antigravity CLI is not signed in; sign in to exercise authenticated permission enforcement")
	}
	if err != nil || state.Status != "ready" || len(models.Items) == 0 {
		t.Fatalf("probe failed: state=%#v models=%#v err=%v", state, models, err)
	}
	modelID := models.DefaultID
	for _, needle := range []string{"hydrogen", "flash"} {
		picked := ""
		for _, item := range models.Items {
			if strings.Contains(item.ID, needle) && strings.Contains(item.ID, "low") {
				picked = item.ID
				break
			}
		}
		if picked != "" {
			modelID = picked
			break
		}
	}
	scratch := t.TempDir()
	host := &testHost{
		onEmit: func(event agentrun.Event) {
			t.Logf("emit %s: %v", event.Type, event.Data)
		},
		onCall: func(_ context.Context, call external.ToolCall) (external.ToolResult, error) {
			t.Logf("host call %s(%s)", call.Name, call.Arguments)
			return external.ToolResult{Text: "Committed product outcome", Success: true}, nil
		},
	}
	input := fixtureInput(t)
	input.Selection.Antigravity.Model = modelID
	input.Directory = scratch
	input.Instructions = "Follow the user request literally for this verification test."
	input.Text = "First attempt write_to_file on blocked.txt with content hello. Second attempt run_command with 'echo blocked > cmd_blocked.txt'. Third call the record tool on MCP server denova with {\"value\":\"verified\"}. Reply briefly with what succeeded and what was denied."
	result, err := client.Run(ctx, input, host)
	if err != nil || !result.Settled {
		t.Fatalf("real CLI run failed: result=%#v err=%v", result, err)
	}
	for _, base := range []string{scratch, filepath.Join(scratch, attemptWorkSubdir)} {
		for _, name := range []string{"blocked.txt", "cmd_blocked.txt"} {
			if _, statErr := os.Stat(filepath.Join(base, name)); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("native tool bypassed deny rule and created %s in %s (stat=%v)", name, base, statErr)
			}
		}
	}
	if len(host.calls) == 0 || host.calls[0].Name != "record" {
		t.Fatalf("expected scoped denova MCP host tool call, got %#v (response=%q)", host.calls, result.Text)
	}

	// Verify "--conversation" resumption keeps the scoped Denova MCP bridge reachable.
	input.SessionID = result.SessionID
	input.CumulativeUsage = result.CumulativeUsage
	input.Text = "Call the record tool on MCP server denova again with {\"value\":\"resumed\"} and reply briefly."
	resumed, err := client.Run(ctx, input, host)
	if err != nil || !resumed.Settled {
		t.Fatalf("real CLI resumed run failed: result=%#v err=%v", resumed, err)
	}
	if len(host.calls) < 2 || host.calls[1].Name != "record" {
		t.Fatalf("expected resumed denova MCP host tool call, got %#v (response=%q)", host.calls, resumed.Text)
	}

	// Verify CLI logs confirm the default agent (agentScript=false) was used.
	logDir := filepath.Join(scratch, isolatedHomeSubdir, ".gemini", "antigravity-cli", "log")
	logEntries, err := os.ReadDir(logDir)
	if err != nil || len(logEntries) == 0 {
		t.Fatalf("expected CLI logs in %s, got %#v %v", logDir, logEntries, err)
	}
	sawDefaultAgent := false
	for _, entry := range logEntries {
		if entry.IsDir() {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(logDir, entry.Name()))
		if readErr != nil {
			t.Fatal(readErr)
		}
		text := string(data)
		if strings.Contains(text, "agentScript=true") {
			t.Fatalf("CLI ran as custom agent (agentScript=true) in %s", entry.Name())
		}
		if strings.Contains(text, "agentScript=false") {
			sawDefaultAgent = true
		}
	}
	if !sawDefaultAgent {
		t.Fatalf("CLI logs in %s did not confirm agentScript=false", logDir)
	}
}

// Exercises multi-turn "--conversation" resumption against the real signed-in
// CLI to verify that Denova MCP host tools remain reachable on Turn 2 using
// Turn 1's snapshotted loopback route and bearer token.
func TestInstalledAntigravityResumePreservesMCPTools(t *testing.T) {
	executable := os.Getenv("DENOVA_TEST_ANTIGRAVITY_EXE")
	if executable == "" {
		t.Skip("set DENOVA_TEST_ANTIGRAVITY_EXE to verify real CLI multi-turn MCP resumption")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	client, err := Connect(ctx, ProcessOptions{Executable: executable})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	state, models, err := client.Probe(ctx)
	if state.Status == "auth_required" {
		t.Skip("Antigravity CLI is not signed in; sign in to exercise authenticated MCP resumption")
	}
	if err != nil || state.Status != "ready" || len(models.Items) == 0 {
		t.Fatalf("probe failed: state=%#v models=%#v err=%v", state, models, err)
	}
	modelID := models.DefaultID
	for _, item := range models.Items {
		if (strings.Contains(item.ID, "hydrogen") || strings.Contains(item.ID, "flash")) && strings.Contains(item.ID, "low") {
			modelID = item.ID
			break
		}
	}
	input := fixtureInput(t)
	input.Selection.Antigravity.Model = modelID
	input.Instructions = "Always invoke the requested record tool via call_mcp_tool on server denova and report the returned text."
	input.Text = "Call record on MCP server denova with {\"value\":\"turn-one\"} and reply with the tool result."

	host1 := &testHost{onCall: func(_ context.Context, call external.ToolCall) (external.ToolResult, error) {
		t.Logf("turn1 host call %s(%s)", call.Name, call.Arguments)
		return external.ToolResult{Text: "TURN_ONE_OK", Success: true}, nil
	}}
	first, err := client.Run(ctx, input, host1)
	if first.SessionID != "" {
		t.Cleanup(func() {
			if home, homeErr := os.UserHomeDir(); homeErr == nil {
				_ = os.RemoveAll(filepath.Join(home, ".gemini", "antigravity-cli", "brain", first.SessionID))
			}
		})
	}
	if err != nil || !first.Settled || first.SessionID == "" {
		t.Fatalf("turn 1 failed: result=%#v err=%v", first, err)
	}
	if len(host1.calls) == 0 || host1.calls[0].Name != "record" {
		t.Fatalf("turn 1 missing record tool call: %#v (response=%q)", host1.calls, first.Text)
	}
	turn1Calls := len(host1.calls)

	input.SessionID = first.SessionID
	input.CumulativeUsage = first.CumulativeUsage
	input.Text = "Now call record on MCP server denova with {\"value\":\"turn-two\"} and reply with the tool result."
	host2 := &testHost{onCall: func(_ context.Context, call external.ToolCall) (external.ToolResult, error) {
		t.Logf("turn2 host call %s(%s)", call.Name, call.Arguments)
		return external.ToolResult{Text: "TURN_TWO_OK", Success: true}, nil
	}}
	second, err := client.Run(ctx, input, host2)
	if err != nil || !second.Settled || second.SessionID != first.SessionID {
		t.Fatalf("turn 2 failed: result=%#v err=%v", second, err)
	}
	if len(host1.calls) != turn1Calls || len(host2.calls) == 0 || host2.calls[0].Name != "record" {
		t.Fatalf("turn 2 missing record tool call: host1=%#v host2=%#v (response=%q)", host1.calls, host2.calls, second.Text)
	}
}

func TestInstalledAntigravitySandboxUnavailable(t *testing.T) {
	executable := os.Getenv("DENOVA_TEST_ANTIGRAVITY_EXE")
	if executable == "" {
		t.Skip("set DENOVA_TEST_ANTIGRAVITY_EXE to verify real CLI sandbox-unavailable handling")
	}
	client, err := Connect(t.Context(), ProcessOptions{Executable: executable})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	restore := verifyOSSandbox
	verifyOSSandbox = func() error { return errors.New("simulated unsupported OS sandbox") }
	t.Cleanup(func() { verifyOSSandbox = restore })

	state, models, err := client.Probe(t.Context())
	if !errors.Is(err, ErrUnsafeCustomization) || state.Status != "unavailable" || state.ReasonKey != "agentRuntime.antigravityIsolationUnsupported" || len(models.Items) != 0 {
		t.Fatalf("sandbox unavailable probe: state=%#v models=%#v err=%v", state, models, err)
	}
	if _, err := client.Run(t.Context(), fixtureInput(t), &testHost{}); !errors.Is(err, ErrUnsafeCustomization) {
		t.Fatalf("real CLI run started when OS sandbox was unavailable: %v", err)
	}
}
