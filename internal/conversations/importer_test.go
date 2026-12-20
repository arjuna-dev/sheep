package conversations

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
)

func TestParseOpenCodeSessionImportHelpDetectsV2Flags(t *testing.T) {
	help := `DESCRIPTION
  Import session data from a JSON file or URL

USAGE
  opencode session import [flags] <file>

FLAGS
  --standalone          Run with a private server instead of the background service
  --directory string    Directory in which to import the session
`
	support, ok := parseOpenCodeSessionImportHelp(help)
	if !ok {
		t.Fatal("parseOpenCodeSessionImportHelp() did not recognize v2 help")
	}
	if support.format != openCodeImportFormatV2 {
		t.Fatalf("format = %v, want v2", support.format)
	}
	if !support.standalone {
		t.Fatal("expected --standalone support to be detected")
	}
	gotArgs := support.args("/tmp/import.json", "/tmp/project")
	wantArgs := []string{"session", "import", "--standalone", "--directory", "/tmp/project", "/tmp/import.json"}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("args = %#v, want %#v", gotArgs, wantArgs)
	}
}

func TestOpenCodeLegacyImportHelpUsesTopLevelCommand(t *testing.T) {
	help := `USAGE
  opencode <command> [flags]

COMMANDS
  import <file>    import session data from a JSON file`
	if !openCodeLegacyImportUsage.MatchString(help) {
		t.Fatal("legacy import usage was not recognized")
	}
	support := openCodeImportSupport{format: openCodeImportFormatLegacy}
	gotArgs := support.args("/tmp/import.json", "/tmp/project")
	wantArgs := []string{"import", "/tmp/import.json"}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("args = %#v, want %#v", gotArgs, wantArgs)
	}
}

func TestImportOpenCodeTranscriptUsesV2PayloadAndArgs(t *testing.T) {
	binDir := t.TempDir()
	projectDir := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error: %v", err)
	}
	argsPath := filepath.Join(t.TempDir(), "args.txt")
	importPath := filepath.Join(t.TempDir(), "import.json")
	t.Setenv("SHEEP_HOME", t.TempDir())
	t.Setenv("SHEEP_FAKE_OPENCODE_ARGS", argsPath)
	t.Setenv("SHEEP_FAKE_OPENCODE_IMPORT", importPath)
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "2.1.3"
  exit 0
fi
if [ "$1" = "session" ] && [ "$2" = "import" ] && [ "$3" = "--help" ]; then
  echo "USAGE"
  echo "  opencode session import [flags] <file>"
  echo "FLAGS"
  echo "  --standalone"
  echo "  --directory string"
  exit 0
fi
if [ "$1" = "session" ] && [ "$2" = "import" ]; then
  printf '%s\n' "$@" > "$SHEEP_FAKE_OPENCODE_ARGS"
  for arg in "$@"; do
    last="$arg"
  done
  cp "$last" "$SHEEP_FAKE_OPENCODE_IMPORT"
  exit 0
fi
exit 1
`
	if err := os.WriteFile(filepath.Join(binDir, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatalf("WriteFile() error: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	created := time.Date(2026, 12, 20, 17, 50, 20, 0, time.UTC)
	transcript := Transcript{
		Conversation: Conversation{Harness: "codex", Path: projectDir, Title: "Fix crash"},
		Messages: []Message{
			{Role: "user", Content: "Hello", At: created.Add(-time.Minute)},
			{Role: "assistant", Content: "Hi", At: created},
		},
	}
	conversation, err := ImportTranscript(transcript, activity.OpenCode)
	if err != nil {
		t.Fatalf("ImportTranscript() error: %v", err)
	}

	argsData, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatalf("ReadFile(args) error: %v", err)
	}
	args := strings.Split(strings.TrimSpace(string(argsData)), "\n")
	if len(args) != 6 {
		t.Fatalf("opencode args = %#v, want 6 args", args)
	}
	wantPrefix := []string{"session", "import", "--standalone", "--directory", projectDir}
	if !reflect.DeepEqual(args[:5], wantPrefix) {
		t.Fatalf("opencode args prefix = %#v, want %#v", args[:5], wantPrefix)
	}
	if !strings.Contains(filepath.Base(args[5]), "opencode-import-") || !strings.HasSuffix(args[5], ".json") {
		t.Fatalf("import file arg = %q, want temporary opencode JSON path", args[5])
	}

	encoded, err := os.ReadFile(importPath)
	if err != nil {
		t.Fatalf("ReadFile(import) error: %v", err)
	}
	var payload struct {
		Info struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			Location struct {
				Directory string `json:"directory"`
			} `json:"location"`
		} `json:"info"`
		Messages []struct {
			ID        string           `json:"id"`
			Type      string           `json:"type"`
			Text      string           `json:"text"`
			Files     []any            `json:"files"`
			Agents    []any            `json:"agents"`
			Agent     string           `json:"agent"`
			Model     map[string]any   `json:"model"`
			Content   []map[string]any `json:"content"`
			Finish    string           `json:"finish"`
			RawFinish string           `json:"rawFinish"`
			Tokens    map[string]any   `json:"tokens"`
			Time      struct {
				Created   int64 `json:"created"`
				Completed int64 `json:"completed"`
			} `json:"time"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatalf("unmarshal v2 payload: %v", err)
	}
	if payload.Info.ID != conversation.ID {
		t.Errorf("payload info.id = %q, want %q", payload.Info.ID, conversation.ID)
	}
	if payload.Info.Title != "Fix crash" {
		t.Errorf("payload info.title = %q, want Fix crash", payload.Info.Title)
	}
	if payload.Info.Location.Directory != projectDir {
		t.Errorf("payload info.location.directory = %q, want %q", payload.Info.Location.Directory, projectDir)
	}
	if len(payload.Messages) != 2 {
		t.Fatalf("payload messages = %d, want 2", len(payload.Messages))
	}
	user := payload.Messages[0]
	if user.Type != "user" || user.Text != "Hello" || user.Files == nil || user.Agents == nil {
		t.Errorf("unexpected v2 user message: %#v", user)
	}
	if user.Time.Created != created.Add(-time.Minute).UnixMilli() {
		t.Errorf("user timestamp = %d, want %d", user.Time.Created, created.Add(-time.Minute).UnixMilli())
	}
	assistant := payload.Messages[1]
	if assistant.Type != "assistant" || assistant.Agent != "build" || assistant.Finish != "stop" || assistant.RawFinish != "stop" {
		t.Errorf("unexpected v2 assistant message: %#v", assistant)
	}
	if assistant.Model["id"] != "unknown" || assistant.Model["providerID"] != "unknown" {
		t.Errorf("assistant model = %#v, want unknown provider/model", assistant.Model)
	}
	if len(assistant.Content) != 1 || assistant.Content[0]["type"] != "text" || assistant.Content[0]["text"] != "Hi" {
		t.Errorf("assistant content = %#v, want text Hi", assistant.Content)
	}
	if assistant.Time.Created != created.UnixMilli() || assistant.Time.Completed != created.UnixMilli() {
		t.Errorf("assistant timestamps = %d/%d, want %d", assistant.Time.Created, assistant.Time.Completed, created.UnixMilli())
	}
	if assistant.Tokens == nil {
		t.Error("assistant message missing tokens")
	}
}

func TestImportPiTranscriptWritesCompleteAssistantMessages(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SHEEP_PI_HOME", home)
	created := time.Date(2026, 12, 20, 17, 50, 20, 0, time.UTC)
	transcript := Transcript{
		Conversation: Conversation{Harness: "codex", Path: "/tmp/project", Title: "Fix crash"},
		Messages: []Message{
			{Role: "user", Content: "Hello", At: created.Add(-time.Minute)},
			{Role: "assistant", Content: "Hi", At: created},
		},
	}

	conversation, err := ImportTranscript(transcript, activity.Pi)
	if err != nil {
		t.Fatalf("ImportTranscript() error: %v", err)
	}
	data, err := os.ReadFile(conversation.Location)
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4", len(lines))
	}

	var assistantLine struct {
		Message struct {
			Role       string         `json:"role"`
			Timestamp  int64          `json:"timestamp"`
			API        string         `json:"api"`
			Provider   string         `json:"provider"`
			Model      string         `json:"model"`
			StopReason string         `json:"stopReason"`
			Usage      map[string]any `json:"usage"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &assistantLine); err != nil {
		t.Fatalf("unmarshal assistant line: %v", err)
	}
	if assistantLine.Message.Timestamp != created.UnixMilli() {
		t.Errorf("assistant timestamp = %d, want %d", assistantLine.Message.Timestamp, created.UnixMilli())
	}
	for _, field := range []string{"api", "provider", "model", "stopReason"} {
		var value string
		switch field {
		case "api":
			value = assistantLine.Message.API
		case "provider":
			value = assistantLine.Message.Provider
		case "model":
			value = assistantLine.Message.Model
		case "stopReason":
			value = assistantLine.Message.StopReason
		}
		if value == "" {
			t.Errorf("assistant message missing %s", field)
		}
	}
	if assistantLine.Message.Usage == nil {
		t.Fatal("assistant message missing usage")
	}
	for _, key := range []string{"input", "output", "cacheRead", "cacheWrite", "totalTokens", "cost"} {
		if _, ok := assistantLine.Message.Usage[key]; !ok {
			t.Errorf("usage missing %s: %#v", key, assistantLine.Message.Usage)
		}
	}
	if _, ok := assistantLine.Message.Usage["cost"].(map[string]any)["total"]; !ok {
		t.Error("usage.cost missing total")
	}

	var userLine struct {
		Message struct {
			Timestamp int64 `json:"timestamp"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &userLine); err != nil {
		t.Fatalf("unmarshal user line: %v", err)
	}
	if userLine.Message.Timestamp != created.Add(-time.Minute).UnixMilli() {
		t.Errorf("user timestamp = %d, want %d", userLine.Message.Timestamp, created.Add(-time.Minute).UnixMilli())
	}
}
