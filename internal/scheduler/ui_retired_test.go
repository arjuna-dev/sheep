package scheduler

import (
	"strings"
	"testing"

	"github.com/arjuna-dev/sheep/internal/settings"
)

// The built-in chat UI was removed, but "declaw" (and the short-lived "sheep"
// alias) are still persisted in job definitions and settings on disk. Reading
// them must yield a UI the scheduler can actually dispatch.
func TestRetiredDeclawUIFallsBackToHarnessDefault(t *testing.T) {
	for _, stored := range []string{"declaw", "sheep", "DECLAW", "  declaw  "} {
		if got := normalizeCodexUI(stored); got != settings.DefaultCodexUI {
			t.Errorf("normalizeCodexUI(%q) = %q, want %q", stored, got, settings.DefaultCodexUI)
		}
		if got := normalizeClaudeUI(stored); got != settings.DefaultClaudeUI {
			t.Errorf("normalizeClaudeUI(%q) = %q, want %q", stored, got, settings.DefaultClaudeUI)
		}
	}

	// Supported values must pass through untouched.
	for _, value := range []string{"codex", "app-server"} {
		if got := normalizeCodexUI(value); got != value {
			t.Errorf("normalizeCodexUI(%q) = %q, want unchanged", value, got)
		}
	}
	for _, value := range []string{"claude", "print"} {
		if got := normalizeClaudeUI(value); got != value {
			t.Errorf("normalizeClaudeUI(%q) = %q, want unchanged", value, got)
		}
	}
}

// A stored "declaw" value must not fail validation: normalization rewrites it
// to the harness default first, so existing jobs keep loading instead of
// erroring out on a value the user can no longer have chosen.
func TestStoredDeclawUIStillValidates(t *testing.T) {
	if err := validateCodexUI("declaw"); err != nil {
		t.Errorf("validateCodexUI(declaw) = %v, want nil", err)
	}
	if err := validateClaudeUI("declaw"); err != nil {
		t.Errorf("validateClaudeUI(declaw) = %v, want nil", err)
	}
	// It is no longer advertised as an option.
	if err := validateCodexUI("nonsense"); err == nil {
		t.Error("validateCodexUI(nonsense) = nil, want error")
	}
}

// --agent-color only ever styled the removed UI, so it is rejected outright
// rather than silently accepted and ignored.
func TestAgentColorFlagIsRejected(t *testing.T) {
	if err := validateAgentColorFlag("codex", ""); err != nil {
		t.Errorf("empty color should stay valid, got %v", err)
	}
	err := validateAgentColorFlag("codex", "cyan")
	if err == nil {
		t.Fatal("validateAgentColorFlag with a color = nil, want error")
	}
	if !strings.Contains(err.Error(), "no longer supported") {
		t.Errorf("error = %q, want it to explain the flag is gone", err)
	}
}
