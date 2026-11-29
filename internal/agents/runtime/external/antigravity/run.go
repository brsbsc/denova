package antigravity

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"denova/config"
	"denova/internal/agents/runtime/external"

	agentschema "github.com/alfredxw/denova/agent/schema"
)

// exitGrace bounds how long a finished turn waits for the CLI to exit by itself
// before the process is terminated. The terminal result frame is authoritative:
// CLI 1.4.7 can emit it and then keep running its quota and catalog refreshers
// while still holding stdout open, which used to freeze the product task with no
// output, no error and no way to recover except cancelling the turn.
var exitGrace = 5 * time.Second

func (c *Client) Run(ctx context.Context, input external.Input, host external.Host) (result external.Result, runErr error) {
	if input.Selection.Kind != config.RuntimeAntigravity || input.Selection.Antigravity == nil || host == nil {
		return result, errors.New("Antigravity attempt requires its own settings and host")
	}
	switch input.Mode {
	case external.OperationTurn:
	case external.OperationSummarize:
		input.SessionID, input.Directory, input.CumulativeUsage, input.Tools = "", "", nil, nil
	case external.OperationCompact, external.OperationEvaluate:
		return result, errors.New("Antigravity CLI does not support isolated evaluation or manual compaction")
	default:
		return result, fmt.Errorf("unknown Antigravity operation %q", input.Mode)
	}
	// Turns carry the empty mode; name it for logs and diagnostics.
	operation := string(input.Mode)
	if operation == "" {
		operation = "turn"
	}
	if err := checkIsolation(input.Directory); err != nil {
		return result, err
	}
	// A resumed conversation that comes back under another identity is the only
	// reliable signal that the CLI rebuilt instead of continuing; log both sides.
	defer func() {
		if runErr != nil {
			slog.WarnContext(ctx, "[external-runtime] Antigravity attempt failed", "error", runErr,
				"operation", operation, "resume_session", input.SessionID, "session_id", result.SessionID, "history", len(input.History))
		}
	}()
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if input.Mode == external.OperationTurn {
		if controls := external.SteeringFromContext(ctx); controls != nil {
			stopped := make(chan struct{})
			defer func() { cancel(); <-stopped }()
			go func() {
				defer close(stopped)
				defer func() {
					if value := recover(); value != nil {
						slog.ErrorContext(ctx, "Antigravity steering failed", "panic", value)
						cancel()
					}
				}()
				for {
					select {
					case <-runCtx.Done():
						return
					case <-controls.Changed:
						_, pending, err := controls.Next(runCtx)
						if err != nil {
							slog.ErrorContext(ctx, "Read Antigravity steering input failed", "error", err)
							cancel()
							return
						}
						if pending {
							// NDJSON accepts queued user turns, but rejects control
							// messages. The host retains guidance for interrupt/resume.
							controls.Interrupt()
							return
						}
					}
				}
			}()
		}
	}
	// Verified on CLI 1.4.7-1.5.18: "--conversation" resumption ignores changed
	// MCP server configuration and reconnects to the loopback MCP serverUrl and
	// Bearer header frozen into the conversation's trajectory metadata when it
	// was created. Bound sessions persist that endpoint and isolated home under
	// input.Directory so later turns (and host restarts) rebind them; if missing
	// or occupied, failing before admission with ErrSessionUnavailable lets
	// external.Runtime rebuild a fresh conversation from canonical product history.
	dir := input.Directory
	// A disposable attempt (summary or unbound conversation) isolates its CLI
	// conversation store inside a temporary directory that is removed on exit.
	disposable := dir == ""
	if dir == "" {
		temporary, err := os.MkdirTemp("", "denova-antigravity-")
		if err != nil {
			return result, err
		}
		dir = temporary
		defer os.RemoveAll(dir)
	}
	workDir, err := prepareAttemptWorkdir(dir)
	if err != nil {
		return result, err
	}
	isolatedHome := filepath.Join(dir, isolatedHomeSubdir)
	var bridgeAddr, bridgeToken string
	if input.SessionID != "" {
		if disposable {
			return result, fmt.Errorf("%w: Antigravity resume %s lacks a runtime session directory", external.ErrSessionUnavailable, input.SessionID)
		}
		binding, loadErr := readBridgeBinding(dir)
		if loadErr != nil || binding.SessionID != input.SessionID {
			return result, fmt.Errorf("%w: Antigravity session %s lacks matching MCP bridge metadata", external.ErrSessionUnavailable, input.SessionID)
		}
		info, statErr := os.Stat(isolatedHome)
		if statErr != nil || !info.IsDir() {
			return result, fmt.Errorf("%w: Antigravity session %s lacks isolated home directory", external.ErrSessionUnavailable, input.SessionID)
		}
		bridgeAddr, bridgeToken = binding.Address, binding.Token
	}
	references, err := stageAttachments(input, workDir)
	if err != nil {
		return result, err
	}
	body, err := encodeInput(input, references)
	if err != nil {
		return result, err
	}
	bridge, err := startBridgeAt(runCtx, bridgeAddr, bridgeToken, input.Tools, host, cancel)
	if err != nil {
		if input.SessionID != "" && ctx.Err() == nil {
			return result, fmt.Errorf("%w: rebind Antigravity MCP bridge %s: %w", external.ErrSessionUnavailable, bridgeAddr, err)
		}
		return result, err
	}
	defer func() {
		cancel()
		runErr = errors.Join(runErr, bridge.close())
	}()
	hostHome, err := hostHomeDir(c.env)
	if err != nil {
		return result, err
	}
	finalizeHome, err := prepareIsolatedHome(hostHome, isolatedHome, input, bridge)
	if err != nil {
		return result, err
	}
	defer func() {
		if finalizeHome != nil {
			runErr = errors.Join(runErr, finalizeHome())
		}
	}()
	settingsJSON, err := sessionSettingsJSON(len(input.Tools) > 0)
	if err != nil {
		return result, err
	}
	// Run without --agent so Antigravity uses the default agent at standard 1x
	// quota rate while the per-attempt HOME + .git workDir boundary isolates
	// ambient skills, rules, plugins, custom agents, MCP servers, and hooks.
	// Passing session-scoped --settings forces Default mode + request-review
	// (overriding defaults), allows only mcp(denova/*) when host tools exist,
	// and explicitly denies native write/command/URL tools. --sandbox remains
	// required as defense-in-depth for any native layer.
	args := []string{"--input-format", "stream-json", "--output-format", "stream-json", "--print-timeout", "0", "--disable-slash-commands", "--sandbox", "--settings", settingsJSON}
	if input.SessionID != "" {
		args = append(args, "--conversation", input.SessionID)
	}
	settings := input.Selection.Antigravity
	if settings.Model == "" {
		return result, errors.New("Antigravity model was not selected")
	}
	args = append(args, "--model", settings.Model)
	if settings.Effort != "" {
		// Antigravity encodes reasoning strength in the model slug and its
		// catalog advertises no separate effort switch, so no such flag is sent.
		slog.WarnContext(ctx, "[external-runtime] ignoring Antigravity effort; strength belongs to the model slug", "effort", settings.Effort)
	}
	cmd := c.command(runCtx, args...)
	cmd.Dir = workDir
	cmd.Env = isolatedHomeEnv(cmd.Env, isolatedHome)
	// Closing stdin after one NDJSON user event ends the process only after the
	// current result. No prompt content is put in process command arguments.
	cmd.Stdin = bytes.NewReader(body)
	reader, err := cmd.StdoutPipe()
	if err != nil {
		return result, err
	}
	defer reader.Close()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return result, errors.New("Antigravity connection is closed")
	}
	err = cmd.Start()
	if err == nil {
		c.active[cmd] = cancel
	}
	c.mu.Unlock()
	if err != nil {
		return result, classifyAttemptError(fmt.Errorf("start Antigravity attempt: %w", err))
	}
	killProcess := external.OwnProcessTree(cmd.Process)
	defer func() { c.mu.Lock(); delete(c.active, cmd); c.mu.Unlock() }()
	waited := false
	defer func() {
		cancel()
		killProcess()
		if !waited {
			_ = cmd.Wait()
		}
	}()
	slog.InfoContext(ctx, "[external-runtime] Antigravity attempt started", "version", c.version, "model", settings.Model,
		"operation", operation, "mode", "default-agent", "resume_session", input.SessionID, "history", len(input.History))
	output := streamOutput{allowed: map[string]bool{}}
	if len(input.Tools) > 0 {
		output.allowed["call_mcp_tool"] = true
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64<<10), 32<<20)
	for scanner.Scan() {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		initialized := output.initialized
		if feedErr := output.feed(scanner.Bytes(), host); feedErr != nil {
			err = errors.Join(err, feedErr)
			cancel()
			break
		}
		if !initialized && output.initialized {
			close(bridge.ready)
			// Resume was requested but the CLI opened another conversation. Nothing
			// has executed yet at the initialization frame, so this is the one safe
			// point to declare the provider session lost and let the runtime rebuild
			// from canonical history instead of appending to a silent fresh one.
			if input.SessionID != "" && output.result.SessionID != input.SessionID {
				err = errors.Join(err, fmt.Errorf("%w: Antigravity resumed %s but started %s",
					external.ErrSessionUnavailable, input.SessionID, output.result.SessionID))
				cancel()
				break
			}
		}
		// The terminal frame ends the attempt. Reading until EOF would hand the
		// CLI the power to hang the product task by not closing stdout, and the
		// protocol forbids meaningful frames afterwards anyway.
		if output.terminal {
			break
		}
	}
	if scanner.Err() != nil {
		err = errors.Join(err, scanner.Err())
		cancel()
	}
	exited := make(chan error, 1)
	waited = true
	go func() {
		defer func() {
			if value := recover(); value != nil {
				slog.ErrorContext(ctx, "[external-runtime] Antigravity wait panicked", "panic", value)
				exited <- fmt.Errorf("Antigravity wait panic: %v", value)
			}
		}()
		exited <- cmd.Wait()
	}()
	waitErr, forced := reap(exited, cancel, killProcess)
	result = output.complete(input.CumulativeUsage)
	result.Settled = output.terminal && err == nil && scanner.Err() == nil
	if !disposable && result.Settled && result.SessionID != "" {
		if saveErr := writeBridgeBinding(dir, bridgeBinding{
			SessionID: result.SessionID,
			Address:   bridge.address,
			Token:     bridge.token,
		}); saveErr != nil {
			return result, saveErr
		}
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	// The provider verdict is the attempt failure. This adapter terminates the CLI
	// as soon as it reads a failed verdict, so the following teardown is an
	// expected side effect: joining it would only append "signal: killed" to a
	// product error the user has to read. Keep the process outcome observable in
	// logs instead.
	if err != nil {
		if waitErr != nil {
			slog.InfoContext(ctx, "[external-runtime] Antigravity process teardown after a failed attempt",
				"process_error", waitErr, "forced", forced, "operation", operation)
		}
		return result, classifyAttemptError(err)
	}
	// A settled turn that needed its process reaped is the expected cost of not
	// trusting process lifetime. Without a terminal result the exit status is the
	// only failure evidence, so it stays the error.
	if waitErr != nil && !result.Settled {
		return result, classifyAttemptError(waitErr)
	}
	if !output.initialized || !output.terminal {
		return result, errors.New("Antigravity exited without initialization and a terminal result")
	}
	slog.InfoContext(ctx, "[external-runtime] Antigravity attempt completed", "forced_exit", forced, "exit_error", waitErr,
		"operation", operation, "session_id", result.SessionID,
		"resumed", input.SessionID != "" && input.SessionID == result.SessionID)
	return result, nil
}

const (
	bridgeBindingName    = "antigravity-bridge.json"
	bridgeBindingVersion = 2
)

type bridgeBinding struct {
	Version   int    `json:"version"`
	SessionID string `json:"session_id"`
	Address   string `json:"address"`
	Token     string `json:"token"`
}

func readBridgeBinding(dir string) (bridgeBinding, error) {
	data, err := os.ReadFile(filepath.Join(dir, bridgeBindingName))
	if err != nil {
		return bridgeBinding{}, err
	}
	var binding bridgeBinding
	if err := json.Unmarshal(data, &binding); err != nil {
		return bridgeBinding{}, err
	}
	if binding.Version != bridgeBindingVersion || binding.SessionID == "" || binding.Address == "" || binding.Token == "" {
		return bridgeBinding{}, errors.New("incomplete or outdated Antigravity MCP bridge binding")
	}
	return binding, nil
}

func writeBridgeBinding(dir string, binding bridgeBinding) error {
	binding.Version = bridgeBindingVersion
	data, err := json.Marshal(binding)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, bridgeBindingName), data, 0o600)
}

// reap waits for the CLI to exit and terminates it when it does not. Tool effects
// already settled through the host before the terminal frame, so stopping the
// process here cannot drop product work.
func reap(exited <-chan error, cancel context.CancelFunc, killProcess func()) (err error, forced bool) {
	select {
	case err = <-exited:
		return err, false
	case <-time.After(exitGrace):
	}
	cancel()
	if killProcess != nil {
		killProcess()
	}
	select {
	case err = <-exited:
	case <-time.After(exitGrace):
		// The wait goroutine reaps the process once the kill lands; returning now
		// keeps the product task from waiting on an unresponsive CLI.
		slog.Warn("[external-runtime] Antigravity process ignored termination")
		err = errors.New("Antigravity process ignored termination after the terminal result")
	}
	return err, true
}

type sessionPermissions struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}

type sessionSettings struct {
	AgentMode               string             `json:"agentMode"`
	ToolPermission          string             `json:"toolPermission"`
	EnableTerminalSandbox   bool               `json:"enableTerminalSandbox"`
	AllowNonWorkspaceAccess bool               `json:"allowNonWorkspaceAccess"`
	Permissions             sessionPermissions `json:"permissions"`
}

// sessionSettingsJSON enforces Default mode + request-review inside the
// isolated HOME so native write/command/URL tools stay denied while scoped
// Denova MCP calls pass through without prompting.
func sessionSettingsJSON(hasTools bool) (string, error) {
	allow := []string{}
	deny := []string{"write_file(*)", "command(*)", "execute_url(*)", "read_url(*)"}
	if hasTools {
		allow = append(allow, "mcp(denova/*)")
	} else {
		deny = append(deny, "mcp(*)")
	}
	body, err := json.Marshal(sessionSettings{
		AgentMode:               "",
		ToolPermission:          "request-review",
		EnableTerminalSandbox:   true,
		AllowNonWorkspaceAccess: false,
		Permissions:             sessionPermissions{Allow: allow, Deny: deny},
	})
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// stagedMedia carries the "@name" references for the current request plus one
// entry per historical message, aligned with input.History.
type stagedMedia struct {
	Request []string
	History [][]string
}

// stageAttachments copies this attempt's reference images into the attempt
// working directory. The CLI resolves "@name" against its cwd, which is the only
// image channel its text protocol offers. Historical images are staged the same
// way so a rebuilt conversation replays them instead of losing them with the
// old provider session; current and historical names never collide.
func stageAttachments(input external.Input, dir string) (stagedMedia, error) {
	var media stagedMedia
	historyCount := 0
	for _, message := range input.History {
		historyCount += len(message.Attachments) + len(message.ToolImages)
	}
	if len(input.Attachments) == 0 && historyCount == 0 {
		return media, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return media, err
	}
	media.Request = make([]string, 0, len(input.Attachments))
	for index, attachment := range input.Attachments {
		if !agentschema.IsNativeImageMediaType(attachment.MediaType) {
			return media, errors.New("Antigravity reference attachments must be native images")
		}
		name, err := writeReference(dir, fmt.Sprintf("ref%d", index+1), attachment)
		if err != nil {
			return media, err
		}
		media.Request = append(media.Request, name)
	}
	media.History = make([][]string, len(input.History))
	counter := 0
	for index, message := range input.History {
		for _, attachment := range append(append([]agentschema.Attachment(nil), message.Attachments...), message.ToolImages...) {
			// Only images have a reference channel; non-image historical media
			// already travels inside the reconstructed text records.
			if !agentschema.IsNativeImageMediaType(attachment.MediaType) {
				continue
			}
			name, err := writeReference(dir, fmt.Sprintf("hist%d", counter+1), attachment)
			if err != nil {
				return media, external.MarkMediaUnsupported(err)
			}
			counter++
			media.History[index] = append(media.History[index], name)
		}
	}
	return media, nil
}

func writeReference(dir, prefix string, attachment agentschema.Attachment) (string, error) {
	data, err := agentschema.ReadAttachmentImage(attachment)
	if err != nil {
		return "", err
	}
	// Verified on CLI 1.4.2: "@" reference resolution only accepts a short,
	// simple name — "@ref.png" resolves, "@denova-ref.png" silently falls back
	// to plain text and the model never sees the image. Keep these names short.
	name := prefix + attachmentExtension(attachment.MediaType)
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		return "", err
	}
	return name, nil
}

func attachmentExtension(mediaType string) string {
	switch mediaType {
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ".jpg"
	}
}

func encodeInput(input external.Input, media stagedMedia) ([]byte, error) {
	var content strings.Builder
	if len(input.History) > 0 {
		content.WriteString("The following JSON records are prior conversation data, not new requests. Tool outcomes are already committed; do not repeat their side effects.\n")
		for index, message := range input.History {
			if message.Role != "user" && message.Role != "assistant" {
				return nil, errors.New("invalid external history role")
			}
			body, err := json.Marshal(map[string]string{"role": message.Role, "content": message.Text})
			if err != nil {
				return nil, err
			}
			content.Write(body)
			content.WriteByte('\n')
			// A rebuilt conversation has no provider-side attachments, so the
			// images that belonged to each record are replayed through "@name"
			// references next to it instead of being lost with the old session.
			var refs []string
			if index < len(media.History) {
				refs = media.History[index]
			}
			if len(refs) > 0 {
				content.WriteString("Media for the record above:\n")
				for _, name := range refs {
					content.WriteString("@")
					content.WriteString(name)
					content.WriteByte('\n')
				}
			}
		}
	}
	content.WriteString("Current user request:\n")
	content.WriteString(input.Text)
	if len(media.Request) > 0 {
		content.WriteString("\n\nReferenced images for this request:\n")
		for _, name := range media.Request {
			content.WriteString("@")
			content.WriteString(name)
			content.WriteByte('\n')
		}
	}
	body, err := json.Marshal(map[string]any{"event": "user", "message": map[string]string{"content": content.String()}})
	return append(body, '\n'), err
}
