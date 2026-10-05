package scheduler

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAskAgentTerminalScriptRunsCommandInWorkspace(t *testing.T) {
	script := AskAgentTerminalScript("codex", []string{"--sandbox", "danger-full-access", "it's a quoted prompt"}, "/tmp/agent workspace")
	want := "#!/bin/zsh\n" +
		"set -e\n" +
		"if ! mkdir \"$0.lock\" 2>/dev/null; then\n" +
		"  echo \"sheep: this ask is already running in another tab\"\n" +
		"  exit 0\n" +
		"fi\n" +
		"cd '/tmp/agent workspace'\n" +
		"exec 'codex' '--sandbox' 'danger-full-access' 'it'\\''s a quoted prompt'\n"
	if script != want {
		t.Fatalf("script = %q, want %q", script, want)
	}
}

func TestAskAgentTerminalScriptSkipsEmptyWorkspace(t *testing.T) {
	script := AskAgentTerminalScript("/bin/true", []string{"hello"}, "")
	want := "#!/bin/zsh\n" +
		"set -e\n" +
		"if ! mkdir \"$0.lock\" 2>/dev/null; then\n" +
		"  echo \"sheep: this ask is already running in another tab\"\n" +
		"  exit 0\n" +
		"fi\n" +
		"exec '/bin/true' 'hello'\n"
	if script != want {
		t.Fatalf("script = %q, want %q", script, want)
	}
}

// Terminal has been seen to deliver the same document open twice, which used
// to start the agent in two tabs. Whatever the cause, a second execution of
// the same script must never start a second agent: the atomic lock claim
// makes the duplicate a no-op. This runs the generated script twice the way
// two Terminal tabs would.
func TestAskAgentTerminalScriptDuplicateExecutionRunsAgentOnce(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("zsh execution check only runs on macOS")
	}
	if _, err := exec.LookPath("/bin/zsh"); err != nil {
		t.Skip("/bin/zsh not available")
	}

	dir := t.TempDir()
	countFile := filepath.Join(dir, "ran.times")
	marker := filepath.Join(dir, "agent")
	if err := os.WriteFile(marker, []byte("#!/bin/sh\necho x >> \""+countFile+"\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(dir, "ask-agent.command")
	if err := os.WriteFile(scriptPath, []byte(AskAgentTerminalScript(marker, nil, "")), 0o700); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		// Two separate zsh invocations of the same script path: exactly what
		// the duplicate tab delivery produces.
		cmd := exec.Command("/bin/zsh", scriptPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("execution %d failed: %v\n%s", i+1, err, out)
		}
	}

	raw, err := os.ReadFile(countFile)
	if err != nil {
		t.Fatalf("the agent never ran: %v", err)
	}
	if lines := strings.Count(strings.TrimSpace(string(raw)), "\n") + 1; lines != 1 {
		t.Fatalf("agent ran %d times, want exactly 1", lines)
	}
}
