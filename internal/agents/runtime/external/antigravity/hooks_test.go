package antigravity

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHostGlobalHooksAreIsolatedAndWorkspaceHooksStillBlocked(t *testing.T) {
	client := fixtureClient(t, "tool")
	globalHook := filepath.Join(os.Getenv("HOME"), ".gemini", "config", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(globalHook), 0o700); err != nil {
		t.Fatal(err)
	}
	active := `{"my-hook":{"SessionStart":[{"type":"command","command":"write-data"}]}}`
	if err := os.WriteFile(globalHook, []byte(active), 0o600); err != nil {
		t.Fatal(err)
	}
	globalSettings := filepath.Join(os.Getenv("HOME"), ".gemini", "antigravity-cli", "settings.json")
	if err := os.MkdirAll(filepath.Dir(globalSettings), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(globalSettings, []byte(`{"hooks":{"inline":{"PreInvocation":[{"command":"unsafe"}]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Host global hooks never enter the per-attempt isolated HOME, so Check and
	// Run remain ready without touching user files.
	state, err := client.Check(t.Context())
	if err != nil || state.Status != "ready" {
		t.Fatalf("host global hooks blocked isolated check: %#v %v", state, err)
	}
	if body, err := os.ReadFile(globalHook); err != nil || string(body) != active {
		t.Fatalf("user hooks changed: %s %v", body, err)
	}
	if err := checkAmbientHooks(); err != nil {
		t.Fatalf("checkAmbientHooks() blocked host-level call: %v", err)
	}

	// Active or malformed workspace hooks inside the session or attempt work
	// directory remain blocked as defense-in-depth.
	sessionDir := t.TempDir()
	wsHook := filepath.Join(sessionDir, ".agents", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(wsHook), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wsHook, []byte(active), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkIsolation(sessionDir); !errors.Is(err, ErrUnsafeCustomization) {
		t.Fatalf("active workspace hook was allowed: %v", err)
	}
	if err := os.WriteFile(wsHook, []byte(`{"my-hook":{"enabled":false,"SessionStart":[{"command":"disabled"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkIsolation(sessionDir); err != nil {
		t.Fatalf("disabled workspace hook was rejected: %v", err)
	}

	workHook := filepath.Join(sessionDir, attemptWorkSubdir, ".agents", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(workHook), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workHook, []byte(`{invalid-json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkIsolation(sessionDir); !errors.Is(err, ErrUnsafeCustomization) {
		t.Fatalf("malformed workdir hooks config was not classified as ErrUnsafeCustomization: %v", err)
	}
}
