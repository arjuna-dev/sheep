package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arjuna-dev/sheep/internal/paths"
)

// Asking sheep from the interactive launcher must hand the question to a new
// terminal window carrying the same invocation the foreground ai-agent
// command would run, so the launcher session survives.
func TestAskSheepOpensAgentInNewTerminal(t *testing.T) {
	home := t.TempDir()
	binDir := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "codex"), []byte("#!/bin/sh\ntrue\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	settingsPath := filepath.Join(home, "Library", "Application Support", "sheep", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte("{\"default_provider\":\"codex\",\"codex_reasoning_mode\":\"default\",\"default_codex_ui\":\"codex\",\"default_claude_ui\":\"claude\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var openedTerminal, openedScript string
	original := openAskChatTerminal
	openAskChatTerminal = func(terminal, scriptPath string) error {
		openedTerminal = terminal
		openedScript = scriptPath
		return nil
	}
	t.Cleanup(func() { openAskChatTerminal = original })

	application, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := application.askSheepInNewTerminal("Say hi there"); err != nil {
		t.Fatal(err)
	}

	if openedTerminal != "terminal" {
		t.Fatalf("terminal = %q, want terminal", openedTerminal)
	}
	if openedScript == "" {
		t.Fatal("no script was handed to the terminal")
	}
	raw, err := os.ReadFile(openedScript)
	if err != nil {
		t.Fatal(err)
	}
	script := string(raw)
	if !strings.Contains(script, "exec '"+binDir+string(os.PathSeparator)+"codex'") {
		t.Fatalf("script = %q, want the resolved absolute codex exec line", script)
	}
	if !strings.Contains(script, "Say hi there") {
		t.Fatalf("script = %q, want the prompt", script)
	}
	workspace, err := paths.AgentWorkspaceDir()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, "cd '"+workspace+"'") {
		t.Fatalf("script = %q, want cd into %s", script, workspace)
	}
}
