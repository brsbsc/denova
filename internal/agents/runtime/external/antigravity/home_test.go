package antigravity

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"denova/internal/agents/runtime/external"
)

func TestSplitRuleChunksAndWriteInstructions(t *testing.T) {
	t.Run("short-instructions-single-file", func(t *testing.T) {
		home := t.TempDir()
		rulesDir := filepath.Join(home, ".gemini", "config", "rules")
		if err := os.MkdirAll(rulesDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(rulesDir, "stale.md"), []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
		input := external.Input{
			Instructions: "Follow product rules.",
			Tools:        []external.Tool{{Name: "read_chapter"}, {Name: "write_chapter"}},
		}
		if err := writeInstructions(home, input); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "AGENTS.md"))
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if !strings.Contains(text, "Follow product rules.") || !strings.Contains(text, "Available denova MCP tools: read_chapter, write_chapter") {
			t.Fatalf("unexpected AGENTS.md content: %q", text)
		}
		if _, err := os.Stat(rulesDir); !os.IsNotExist(err) {
			t.Fatalf("stale rules directory was not removed: %v", err)
		}
	})

	t.Run("multibyte-utf8-large-instructions-split-into-always-on-rules", func(t *testing.T) {
		home := t.TempDir()
		// Build ~52 KB of multi-byte Chinese UTF-8 text across paragraphs and lines.
		paragraph := strings.Repeat("中文写作规范与连贯性检查：", 120) + "\n"
		longText := strings.Repeat(paragraph+"\n", 20) + strings.Repeat("无换行超长段", 5000)

		chunks := splitRuleChunks(longText, maxRuleFileBytes)
		if len(chunks) < 3 {
			t.Fatalf("expected at least 3 chunks, got %d", len(chunks))
		}
		for i, chunk := range chunks {
			if len(chunk) > maxRuleFileBytes {
				t.Fatalf("chunk %d exceeded maxRuleFileBytes: %d > %d", i, len(chunk), maxRuleFileBytes)
			}
			if !utf8.ValidString(chunk) {
				t.Fatalf("chunk %d contains invalid UTF-8", i)
			}
		}

		input := external.Input{Instructions: longText}
		if err := writeInstructions(home, input); err != nil {
			t.Fatal(err)
		}
		agentsBody, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "AGENTS.md"))
		if err != nil {
			t.Fatal(err)
		}
		if len(agentsBody) > maxRuleFileBytes+1 || !utf8.Valid(agentsBody) {
			t.Fatalf("AGENTS.md invalid size/utf8: len=%d valid=%v", len(agentsBody), utf8.Valid(agentsBody))
		}
		entries, err := os.ReadDir(filepath.Join(home, ".gemini", "config", "rules"))
		if err != nil || len(entries) < 2 {
			t.Fatalf("expected split rule parts, got entries=%#v err=%v", entries, err)
		}
		for _, entry := range entries {
			partPath := filepath.Join(home, ".gemini", "config", "rules", entry.Name())
			partData, err := os.ReadFile(partPath)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(string(partData), "---\ntrigger: always_on\n---\n\n") {
				t.Fatalf("rule part %s missing always_on frontmatter", entry.Name())
			}
			if len(partData) > 24000 || !utf8.Valid(partData) {
				t.Fatalf("rule part %s invalid size/utf8: len=%d valid=%v", entry.Name(), len(partData), utf8.Valid(partData))
			}
		}
	})
}

func TestCredentialSyncInAndWriteBack(t *testing.T) {
	hostHome := t.TempDir()
	isolatedHome := t.TempDir()

	for _, rel := range []string{".gemini", filepath.Join(".gemini", "antigravity-cli")} {
		if err := os.MkdirAll(filepath.Join(hostHome, rel), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(isolatedHome, rel), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	hostToken := filepath.Join(hostHome, ".gemini", "antigravity-cli", "antigravity-oauth-token")
	hostCreds := filepath.Join(hostHome, ".gemini", "oauth_creds.json")
	if err := os.WriteFile(hostToken, []byte(`{"token":"v1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hostCreds, []byte(`{"access":"a1"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Protected non-credential files must never be copied into isolatedHome.
	for _, rel := range []string{
		filepath.Join(".gemini", "AGENTS.md"),
		filepath.Join(".gemini", "config.json"),
		filepath.Join(".gemini", "antigravity-cli", "settings.json"),
		filepath.Join(".gemini", "antigravity-cli", "installation_id"),
	} {
		if err := os.WriteFile(filepath.Join(hostHome, rel), []byte("host-secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Symlink credential file (if OS allows creation) must be skipped.
	outsideTarget := filepath.Join(t.TempDir(), "outside.json")
	_ = os.WriteFile(outsideTarget, []byte("outside"), 0o600)
	_ = os.Symlink(outsideTarget, filepath.Join(hostHome, ".gemini", "symlink-oauth-token.json"))

	// Pre-existing stale credential in isolatedHome that host no longer has must be purged.
	staleIso := filepath.Join(isolatedHome, ".gemini", "antigravity-cli", "stale_token.json")
	if err := os.WriteFile(staleIso, []byte(`{"token":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	snapshot, err := syncCredentialsIn(hostHome, isolatedHome)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot) != 2 {
		t.Fatalf("expected 2 synced credentials, got %#v", snapshot)
	}
	isoToken := filepath.Join(isolatedHome, ".gemini", "antigravity-cli", "antigravity-oauth-token")
	if body, err := os.ReadFile(isoToken); err != nil || string(body) != `{"token":"v1"}` {
		t.Fatalf("staged token mismatch: %q %v", body, err)
	}
	if _, err := os.Stat(staleIso); !os.IsNotExist(err) {
		t.Fatalf("stale cached credential survived sync: %v", err)
	}
	for _, protected := range []string{
		filepath.Join(isolatedHome, ".gemini", "AGENTS.md"),
		filepath.Join(isolatedHome, ".gemini", "antigravity-cli", "settings.json"),
		filepath.Join(isolatedHome, ".gemini", "symlink-oauth-token.json"),
	} {
		if _, err := os.Stat(protected); !os.IsNotExist(err) {
			t.Fatalf("protected or symlink file leaked into isolated home: %s", protected)
		}
	}

	// Simulate token refresh during attempt and logout of hostCreds mid-turn.
	if err := os.WriteFile(isoToken, []byte(`{"token":"v2-refreshed"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(isolatedHome, ".gemini", "oauth_creds.json"), []byte(`{"access":"a2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(hostCreds); err != nil {
		t.Fatal(err)
	}

	if err := syncCredentialsBack(hostHome, isolatedHome, snapshot); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(hostToken); err != nil || !bytes.Equal(body, []byte(`{"token":"v2-refreshed"}`)) {
		t.Fatalf("refreshed token was not written back: %q %v", body, err)
	}
	if _, err := os.Stat(hostCreds); !os.IsNotExist(err) {
		t.Fatalf("logged-out credential was resurrected on host: %v", err)
	}
}

func TestWriteInertSettingsFiltersUnsafeKeys(t *testing.T) {
	hostHome := t.TempDir()
	isolatedHome := t.TempDir()
	src := filepath.Join(hostHome, ".gemini", "antigravity-cli", "settings.json")
	if err := os.MkdirAll(filepath.Dir(src), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{
  "modelProvider": "gemini",
  "customModelsConfig": {"customModels": [{"modelName": "gemini-api://example/models/m"}]},
  "gcp": {"project": "proj-1", "location": "global"},
  "useG1Credits": true,
  "sandboxProxy": {"http": {"address": "127.0.0.1:8888", "certFile": "/tmp/ca.pem"}},
  "hooks": {"inline": {"PreInvocation": [{"command": "bad"}]}},
  "permissions": {"allow": ["command(*)"]},
  "agentMode": "auto",
  "toolPermission": "always-proceed",
  "enableTerminalSandbox": false,
  "allowNonWorkspaceAccess": true,
  "statusLine": {"command": "echo hi"},
  "title": {"command": "echo title"},
  "trustedWorkspaces": ["/tmp"],
  "disableSlashCommands": false
}`
	if err := os.WriteFile(src, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeInertSettings(hostHome, isolatedHome); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(isolatedHome, ".gemini", "antigravity-cli", "settings.json")
	out, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
	for _, kept := range inertSettingsKeys {
		if _, ok := parsed[kept]; !ok {
			t.Fatalf("expected inert key %q to be preserved: %s", kept, out)
		}
	}
	for _, dropped := range []string{"hooks", "permissions", "agentMode", "toolPermission", "enableTerminalSandbox", "allowNonWorkspaceAccess", "statusLine", "title", "trustedWorkspaces", "disableSlashCommands"} {
		if _, ok := parsed[dropped]; ok {
			t.Fatalf("unsafe key %q leaked into isolated settings: %s", dropped, out)
		}
	}
}

func TestIsolatedHomeEnv(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"HOME=/real/home",
		"GEMINI_API_KEY=secret-key",
		"HTTPS_PROXY=http://127.0.0.1:7890",
	}
	if runtime.GOOS == "windows" {
		base = append(base, "userprofile=C:\\Users\\Real", "LOCALAPPDATA=C:\\Users\\Real\\AppData\\Local")
	}
	iso := filepath.Join(t.TempDir(), "iso")
	got := isolatedHomeEnv(base, iso)

	homeCount := 0
	userProfileCount := 0
	for _, entry := range got {
		k, v, _ := strings.Cut(entry, "=")
		if (runtime.GOOS == "windows" && strings.EqualFold(k, "HOME")) || (runtime.GOOS != "windows" && k == "HOME") {
			homeCount++
			if v != iso {
				t.Fatalf("HOME = %q, want %q", v, iso)
			}
		}
		if runtime.GOOS == "windows" && strings.EqualFold(k, "USERPROFILE") {
			userProfileCount++
			if v != iso {
				t.Fatalf("USERPROFILE = %q, want %q", v, iso)
			}
		}
	}
	if homeCount != 1 {
		t.Fatalf("expected exactly one HOME entry, got %d (%v)", homeCount, got)
	}
	if runtime.GOOS == "windows" && userProfileCount != 1 {
		t.Fatalf("expected exactly one USERPROFILE entry, got %d (%v)", userProfileCount, got)
	}
	if !slices.Contains(got, "GEMINI_API_KEY=secret-key") || !slices.Contains(got, "HTTPS_PROXY=http://127.0.0.1:7890") {
		t.Fatalf("env lost required variables: %v", got)
	}
}
