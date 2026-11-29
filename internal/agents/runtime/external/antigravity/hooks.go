package antigravity

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrUnsafeCustomization means the installed CLI cannot isolate executable
// ambient hooks or enforce its OS terminal sandbox. User files stay intact.
var ErrUnsafeCustomization = errors.New("Antigravity runtime isolation cannot be verified")

func checkIsolation(dir string) error {
	if err := checkAmbientHooksInDir(dir); err != nil {
		if errors.Is(err, ErrUnsafeCustomization) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrUnsafeCustomization, err)
	}
	if err := verifyOSSandbox(); err != nil {
		return fmt.Errorf("%w: %w", ErrUnsafeCustomization, err)
	}
	return nil
}

// Attempts run inside an isolated HOME, so user global hooks under ~/.gemini
// never load. Keep checkAmbientHooksInDir as defense-in-depth for any workspace
// hooks inside the session or attempt working directory.
func checkAmbientHooks() error {
	return checkAmbientHooksInDir("")
}

func checkAmbientHooksInDir(dir string) error {
	if dir == "" {
		return nil
	}
	paths := []string{
		filepath.Join(dir, ".agents", "hooks.json"),
		filepath.Join(dir, attemptWorkSubdir, ".agents", "hooks.json"),
	}
	for _, path := range paths {
		body, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect Antigravity hook configuration: %w", err)
		}
		var hooks map[string]json.RawMessage
		if err := json.Unmarshal(body, &hooks); err != nil {
			return fmt.Errorf("inspect Antigravity hook configuration: %w", err)
		}
		for _, raw := range hooks {
			var definition struct {
				Enabled *bool `json:"enabled"`
			}
			if err := json.Unmarshal(raw, &definition); err != nil {
				return fmt.Errorf("inspect Antigravity hook definition: %w", err)
			}
			if definition.Enabled == nil || *definition.Enabled {
				return fmt.Errorf("%w: active hooks in %s", ErrUnsafeCustomization, path)
			}
		}
	}
	return nil
}
