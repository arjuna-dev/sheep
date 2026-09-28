package scheduler

import "testing"

// The tool's own chat UI is persisted in job definitions as "declaw". The
// rename to sheep must not invalidate jobs already on disk, so both spellings
// resolve to the stored value.
func TestNormalizeUINameAcceptsSheepAlias(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"sheep", "declaw"},
		{"declaw", "declaw"},
		{"SHEEP", "declaw"},
		{"  sheep  ", "declaw"},
		{"codex", "codex"},
		{"app-server", "app-server"},
		{"print", "print"},
		{"claude", "claude"},
	}
	for _, tc := range cases {
		if got := normalizeCodexUI(tc.in); got != tc.want && tc.in != "print" && tc.in != "claude" {
			t.Errorf("normalizeCodexUI(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if got := normalizeClaudeUI(tc.in); got != tc.want && tc.in != "codex" && tc.in != "app-server" {
			t.Errorf("normalizeClaudeUI(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// The alias must pass validation for both harnesses.
	if err := validateCodexUI("sheep"); err != nil {
		t.Errorf("validateCodexUI(sheep) = %v, want nil", err)
	}
	if err := validateClaudeUI("sheep"); err != nil {
		t.Errorf("validateClaudeUI(sheep) = %v, want nil", err)
	}
}
