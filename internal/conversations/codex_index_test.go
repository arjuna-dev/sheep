package conversations

import (
	"os"
	"path/filepath"
	"testing"
)

// Codex keeps thread names outside the rollout files, in session_index.jsonl.
// The index is keyed by the ROOT thread id, which appears in a rollout's
// session_meta as payload.session_id -- not the uuid in the filename.
func TestCodexTitleIndexLookup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, indexFileName)
	body := `{"id":"01a0e790","thread_name":"Build watermarked training PDFs","updated_at":"2026-09-28T12:29:00Z"}
not valid json
{"id":"01a0e41c","thread_name":"Explain multicam setup and use"}
{"id":"blank","thread_name":"   "}
{"id":"01a0e790","thread_name":"Renamed later"}
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	index := &codexTitleIndex{}
	index.titles = map[string]string{}
	// Load directly from the fixture rather than the user's real Codex home.
	index.once.Do(func() {})
	loadCodexIndexFile(path, index.titles)

	if got, ok := index.lookup("01a0e41c"); !ok || got != "Explain multicam setup and use" {
		t.Fatalf("lookup of indexed thread = %q, %v", got, ok)
	}
	// A thread can be renamed; the append-only index must yield the last name.
	if got, _ := index.lookup("01a0e790"); got != "Renamed later" {
		t.Fatalf("rename should win, got %q", got)
	}
	// Blank names are not titles and must fall through to the caller's fallback.
	if _, ok := index.lookup("blank"); ok {
		t.Fatal("blank thread_name should not count as a title")
	}
	// Malformed lines must not abort the rest of the file.
	if _, ok := index.lookup("missing"); ok {
		t.Fatal("unknown id should not resolve")
	}
}
