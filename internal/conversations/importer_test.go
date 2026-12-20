package conversations

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
)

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
