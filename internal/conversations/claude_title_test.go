package conversations

import (
	"os"
	"path/filepath"
	"testing"
)

// Claude records its generated title on an "ai-title" record under the key
// "aiTitle". Decoding it as "title" silently yielded an empty string and every
// Claude chat fell back to its raw opening prompt.
func TestClaudeSummaryUsesAITitle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	content := `{"type":"ai-title","aiTitle":"Head-and-neck placeholder sizing strategy","sessionId":"abc"}
{"type":"user","sessionId":"abc","cwd":"/Users/me/Documents/Faceoff","timestamp":"2026-09-29T13:13:00Z","message":{"role":"user","content":"make the placeholder bigger"}}
{"type":"assistant","sessionId":"abc","timestamp":"2026-09-29T13:13:05Z","message":{"role":"assistant","content":"done"}}
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	reader := &claudeReader{}
	conversation, ok := reader.summarize(path)
	if !ok {
		t.Fatal("summarize returned not ok")
	}
	if got, want := conversation.Title, "Head-and-neck placeholder sizing strategy"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}

// Without an ai-title record the conversation still gets an identifiable name
// rather than an empty one.
func TestClaudeSummaryFallsBackToProjectAndPrompt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	content := `{"type":"user","sessionId":"abc","cwd":"/Users/me/projects/pm-at-heydata","timestamp":"2026-09-28T09:00:00Z","message":{"role":"user","content":"This is a scheduled Claude readiness probe. Run the check."}}
{"type":"assistant","sessionId":"abc","timestamp":"2026-09-28T09:00:05Z","message":{"role":"assistant","content":"ok"}}
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	reader := &claudeReader{}
	conversation, ok := reader.summarize(path)
	if !ok {
		t.Fatal("summarize returned not ok")
	}
	if got, want := conversation.Title, "pm-at-heydata: This is a scheduled…"; got != want {
		t.Errorf("fallback title = %q, want %q", got, want)
	}
}
