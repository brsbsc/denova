package antigravity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"denova/internal/agents/runtime/external"
)

const (
	// Antigravity truncates single rule files at 24,000 bytes. Leave margin for
	// rule frontmatter and UTF-8 rune boundaries.
	maxRuleFileBytes   = 20000
	isolatedHomeSubdir = "home"
	attemptWorkSubdir  = "work"
)

var credentialSyncMu sync.Mutex

var protectedConfigFiles = map[string]bool{
	"settings.json":             true,
	"hooks.json":                true,
	"mcp_config.json":           true,
	"config.json":               true,
	"installation_id":           true,
	"gemini.md":                 true,
	"agents.md":                 true,
	"projects.json":             true,
	"state.json":                true,
	"state.json.bak":            true,
	"trustedfolders.json":       true,
	"history.jsonl":             true,
	"keybindings.json":          true,
	"cli.log":                   true,
	"conversation_summaries.db": true,
	"last_check.timestamp":      true,
	"jetbox_summaries_proto.pb": true,
	"jetski_state.pbtxt":        true,
}

var knownCredentialFiles = map[string]bool{
	"antigravity-oauth-token": true,
	"oauth_creds.json":        true,
	"oauth_token.json":        true,
	"oauth_tokens.json":       true,
	"google_accounts.json":    true,
	"credentials.json":        true,
	"credentials.enc":         true,
	"auth.json":               true,
	"auth_token.json":         true,
	"auth_tokens.json":        true,
	"auth_state.json":         true,
	"token.json":              true,
	"tokens.json":             true,
	"agy_auth.json":           true,
	"antigravity_auth.json":   true,
	"antigravity_oauth.json":  true,
}

var inertSettingsKeys = []string{
	"modelProvider",
	"customModelsConfig",
	"gcp",
	"useG1Credits",
	"sandboxProxy",
}

func envLookup(env []string, name string) (string, bool) {
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if runtime.GOOS == "windows" {
			if strings.EqualFold(key, name) {
				return value, true
			}
		} else if key == name {
			return value, true
		}
	}
	return "", false
}

func hostHomeDir(env []string) (string, error) {
	keys := []string{"HOME"}
	if runtime.GOOS == "windows" {
		keys = []string{"USERPROFILE", "HOME"}
	}
	for _, key := range keys {
		if value, ok := envLookup(env, key); ok && strings.TrimSpace(value) != "" {
			return value, nil
		}
	}
	return os.UserHomeDir()
}

func isolatedHomeEnv(env []string, isolatedHome string) []string {
	out := make([]string, 0, len(env)+2)
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if runtime.GOOS == "windows" {
			if strings.EqualFold(key, "HOME") || strings.EqualFold(key, "USERPROFILE") {
				continue
			}
		} else if key == "HOME" {
			continue
		}
		out = append(out, entry)
	}
	out = append(out, "HOME="+isolatedHome)
	if runtime.GOOS == "windows" {
		out = append(out, "USERPROFILE="+isolatedHome)
	}
	return out
}

// prepareAttemptWorkdir creates a bounded working directory with an empty .git
// marker so Antigravity stops upward workspace discovery there and never reads
// a parent repository's AGENTS.md, GEMINI.md, or .agents/ directory.
func prepareAttemptWorkdir(dir string) (string, error) {
	workDir := filepath.Join(dir, attemptWorkSubdir)
	if err := os.MkdirAll(filepath.Join(workDir, ".git"), 0o700); err != nil {
		return "", err
	}
	return workDir, nil
}

func prepareIsolatedHome(hostHome, isolatedHome string, input external.Input, bridge *toolBridge) (func() error, error) {
	for _, rel := range []string{
		filepath.Join(".gemini", "config"),
		filepath.Join(".gemini", "antigravity-cli"),
	} {
		if err := os.MkdirAll(filepath.Join(isolatedHome, rel), 0o700); err != nil {
			return nil, err
		}
	}
	snapshot, err := syncCredentialsIn(hostHome, isolatedHome)
	if err != nil {
		return nil, err
	}
	if err := writeInertSettings(hostHome, isolatedHome); err != nil {
		return nil, err
	}
	if err := writeMCPConfig(isolatedHome, input.Tools, bridge); err != nil {
		return nil, err
	}
	if err := writeInstructions(isolatedHome, input); err != nil {
		return nil, err
	}
	return func() error {
		return syncCredentialsBack(hostHome, isolatedHome, snapshot)
	}, nil
}

func isCredentialFile(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" || protectedConfigFiles[lower] || strings.HasSuffix(lower, ".tmp") || strings.HasSuffix(lower, ".lock") {
		return false
	}
	if knownCredentialFiles[lower] {
		return true
	}
	return strings.Contains(lower, "oauth") || strings.Contains(lower, "token") || strings.Contains(lower, "credential")
}

func credentialRelativeDirs() []string {
	return []string{".gemini", filepath.Join(".gemini", "antigravity-cli")}
}

// syncCredentialsIn copies top-level regular credential files from hostHome
// into isolatedHome (never following symlinks) and removes any stale copies
// that no longer exist on the host after logout.
func syncCredentialsIn(hostHome, isolatedHome string) (map[string][]byte, error) {
	credentialSyncMu.Lock()
	defer credentialSyncMu.Unlock()

	snapshot := map[string][]byte{}
	sameRoot := filepath.Clean(hostHome) == filepath.Clean(isolatedHome)
	for _, relDir := range credentialRelativeDirs() {
		srcDir := filepath.Join(hostHome, relDir)
		entries, err := os.ReadDir(srcDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read Antigravity credential directory %s: %w", srcDir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !isCredentialFile(entry.Name()) {
				continue
			}
			srcPath := filepath.Join(srcDir, entry.Name())
			info, statErr := os.Lstat(srcPath)
			if errors.Is(statErr, os.ErrNotExist) {
				continue
			}
			if statErr != nil {
				return nil, fmt.Errorf("inspect Antigravity credential file %s: %w", srcPath, statErr)
			}
			if !info.Mode().IsRegular() {
				continue
			}
			data, readErr := os.ReadFile(srcPath)
			if errors.Is(readErr, os.ErrNotExist) {
				continue
			}
			if readErr != nil {
				return nil, fmt.Errorf("read Antigravity credential file %s: %w", srcPath, readErr)
			}
			relPath := filepath.Join(relDir, entry.Name())
			snapshot[relPath] = data
			if !sameRoot {
				if err := writeFileAtomic(filepath.Join(isolatedHome, relPath), data, 0o600); err != nil {
					return nil, fmt.Errorf("stage Antigravity credential file %s: %w", relPath, err)
				}
			}
		}
	}
	if !sameRoot {
		for _, relDir := range credentialRelativeDirs() {
			dstDir := filepath.Join(isolatedHome, relDir)
			entries, err := os.ReadDir(dstDir)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("inspect isolated Antigravity credential directory %s: %w", dstDir, err)
			}
			for _, entry := range entries {
				if entry.IsDir() || !isCredentialFile(entry.Name()) {
					continue
				}
				relPath := filepath.Join(relDir, entry.Name())
				if _, ok := snapshot[relPath]; !ok {
					if err := removeIfExists(filepath.Join(dstDir, entry.Name())); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	return snapshot, nil
}

// syncCredentialsBack persists refreshed OAuth tokens written inside the
// isolated home back to the host credential file, without resurrecting files
// that the user removed via logout while the attempt was running.
func syncCredentialsBack(hostHome, isolatedHome string, snapshot map[string][]byte) error {
	if len(snapshot) == 0 || filepath.Clean(hostHome) == filepath.Clean(isolatedHome) {
		return nil
	}
	credentialSyncMu.Lock()
	defer credentialSyncMu.Unlock()

	var errs []error
	for relPath, origBytes := range snapshot {
		hostPath := filepath.Join(hostHome, relPath)
		hostInfo, err := os.Lstat(hostPath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("inspect host Antigravity credential %s: %w", hostPath, err))
			continue
		}
		if !hostInfo.Mode().IsRegular() {
			continue
		}
		isoPath := filepath.Join(isolatedHome, relPath)
		isoInfo, err := os.Lstat(isoPath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("inspect isolated Antigravity credential %s: %w", isoPath, err))
			continue
		}
		if !isoInfo.Mode().IsRegular() {
			continue
		}
		updated, err := os.ReadFile(isoPath)
		if err != nil {
			errs = append(errs, fmt.Errorf("read isolated Antigravity credential %s: %w", isoPath, err))
			continue
		}
		if len(updated) == 0 || bytes.Equal(updated, origBytes) {
			continue
		}
		if err := writeFileAtomic(hostPath, updated, 0o600); err != nil {
			errs = append(errs, fmt.Errorf("persist refreshed Antigravity credential %s: %w", hostPath, err))
		}
	}
	return errors.Join(errs...)
}

// writeInertSettings forwards only non-executable provider routing, credit, and
// sandbox proxy settings into the isolated home; hooks, permissions, modes, and
// shell scripts from the user's CLI settings never enter Denova turns.
func writeInertSettings(hostHome, isolatedHome string) error {
	src := filepath.Join(hostHome, ".gemini", "antigravity-cli", "settings.json")
	dst := filepath.Join(isolatedHome, ".gemini", "antigravity-cli", "settings.json")
	body, err := os.ReadFile(src)
	if errors.Is(err, os.ErrNotExist) {
		return removeIfExists(dst)
	}
	if err != nil {
		return fmt.Errorf("read Antigravity CLI settings %s: %w", src, err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		slog.Warn("[external-runtime] ignoring invalid Antigravity CLI settings JSON", "path", src, "error", err)
		return removeIfExists(dst)
	}
	inert := map[string]any{}
	for _, key := range inertSettingsKeys {
		if value, ok := parsed[key]; ok {
			inert[key] = value
		}
	}
	if len(inert) == 0 {
		return removeIfExists(dst)
	}
	encoded, err := json.MarshalIndent(inert, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(dst, append(encoded, '\n'), 0o600)
}

func writeMCPConfig(isolatedHome string, tools []external.Tool, bridge *toolBridge) error {
	dst := filepath.Join(isolatedHome, ".gemini", "config", "mcp_config.json")
	if len(tools) == 0 || bridge == nil {
		return removeIfExists(dst)
	}
	eagerTools := make(map[string]map[string]bool, len(tools))
	for _, tool := range tools {
		eagerTools[tool.Name] = map[string]bool{"eager": true}
	}
	cfg := bridge.config()
	payload := map[string]any{
		"mcpServers": map[string]any{
			"denova": map[string]any{
				"serverUrl": cfg["serverUrl"],
				"headers":   cfg["headers"],
				"tools":     eagerTools,
			},
		},
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(dst, append(encoded, '\n'), 0o600)
}

func writeInstructions(isolatedHome string, input external.Input) error {
	configDir := filepath.Join(isolatedHome, ".gemini", "config")
	agentsFile := filepath.Join(configDir, "AGENTS.md")
	rulesDir := filepath.Join(configDir, "rules")
	if err := removeIfExists(agentsFile); err != nil {
		return err
	}
	if err := os.RemoveAll(rulesDir); err != nil {
		return err
	}

	var full strings.Builder
	if base := strings.TrimSpace(input.Instructions); base != "" {
		full.WriteString(base)
		full.WriteString("\n\n")
	}
	if len(input.Tools) > 0 {
		names := make([]string, 0, len(input.Tools))
		for _, tool := range input.Tools {
			names = append(names, tool.Name)
		}
		full.WriteString("The process working directory is temporary scratch space, not the project. Use the provided host tools on MCP server \"denova\" for all project reads and changes, and do not use built-in file, shell, browser, or subagent tools to bypass them. Tool outcomes are committed by the host; never reproduce their side effects independently.\n")
		full.WriteString("Available denova MCP tools: ")
		full.WriteString(strings.Join(names, ", "))
	} else {
		full.WriteString("The process working directory is temporary scratch space, not the project. Do not invoke any built-in file, shell, browser, or subagent tools; answer directly from the provided context.")
	}

	chunks := splitRuleChunks(strings.TrimSpace(full.String()), maxRuleFileBytes)
	if len(chunks) == 0 {
		return nil
	}
	if err := writeFileAtomic(agentsFile, []byte(chunks[0]+"\n"), 0o600); err != nil {
		return err
	}
	if len(chunks) == 1 {
		return nil
	}
	if err := os.MkdirAll(rulesDir, 0o700); err != nil {
		return err
	}
	for i, chunk := range chunks[1:] {
		body := "---\ntrigger: always_on\n---\n\n" + chunk + "\n"
		partPath := filepath.Join(rulesDir, fmt.Sprintf("denova-part-%02d.md", i+1))
		if err := writeFileAtomic(partPath, []byte(body), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func splitRuleChunks(text string, maxBytes int) []string {
	remaining := strings.TrimSpace(text)
	if remaining == "" {
		return nil
	}
	if maxBytes <= 0 {
		maxBytes = maxRuleFileBytes
	}
	var chunks []string
	for len(remaining) > 0 {
		if len(remaining) <= maxBytes {
			chunks = append(chunks, remaining)
			break
		}
		window := remaining[:maxBytes]
		split := -1
		advance := 0
		if idx := strings.LastIndex(window, "\n\n"); idx > 0 {
			split = idx
			advance = 2
		} else if idx := strings.LastIndexByte(window, '\n'); idx > 0 {
			split = idx
			advance = 1
		} else {
			split = maxBytes
			for split > 0 && !utf8.RuneStart(remaining[split]) {
				split--
			}
			if split == 0 {
				_, split = utf8.DecodeRuneInString(remaining)
			}
		}
		chunk := strings.TrimRight(remaining[:split], "\n")
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		remaining = strings.TrimLeft(remaining[split+advance:], "\n")
	}
	return chunks
}

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
