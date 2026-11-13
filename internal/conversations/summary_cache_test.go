package conversations

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arjuna-dev/sheep/internal/activity"
)

func TestSummaryCacheReusesUnchangedFilesAndInvalidatesDependencies(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 unavailable")
	}
	t.Setenv("SHEEP_CACHE_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "chat.jsonl")
	os.WriteFile(path, []byte("first"), 0600)
	parses := 0
	parse := func(path string) (Conversation, bool) {
		parses++
		return Conversation{ID: "chat", Harness: activity.Pi, Location: path, Title: "Title"}, true
	}
	dependency := "title version 1"
	dep := func(Conversation) string { return dependency }
	first := openSummaryCache(activity.Pi)
	first.summarize(path, parse, dep)
	first.flush()
	warm := openSummaryCache(activity.Pi)
	warm.summarize(path, parse, dep)
	if parses != 1 {
		t.Fatalf("unchanged file reparsed: %d", parses)
	}
	dependency = "title version 2"
	warm.summarize(path, parse, dep)
	if parses != 2 {
		t.Fatalf("dependency change not parsed: %d", parses)
	}
	warm.flush()
	os.WriteFile(path, []byte("appended content"), 0600)
	changed := openSummaryCache(activity.Pi)
	changed.summarize(path, parse, dep)
	if parses != 3 {
		t.Fatalf("changed file not parsed: %d", parses)
	}
	changed.flush()
	os.Remove(path)
	deleted := openSummaryCache(activity.Pi)
	if _, ok := deleted.summarize(path, parse, dep); ok {
		t.Fatal("deleted session served from cache")
	}
	deleted.flush()
	if len(openSummaryCache(activity.Pi).entries) != 0 {
		t.Fatal("deleted session retained")
	}
}

func TestUniqueSessionPathsIncludesOverridesAndDeduplicatesAliases(t *testing.T) {
	root := t.TempDir()
	alias := root + "-alias"
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(alias) })
	extra := t.TempDir()
	got := uniqueSessionPaths([]string{root, filepath.Join(root, "."), alias, extra})
	if len(got) != 2 || got[0] != root || got[1] != extra {
		t.Fatalf("roots = %v", got)
	}
}

func TestSummaryCacheNeverReplacesLiveTranscriptOrNativeRecords(t *testing.T) {
	t.Setenv("SHEEP_CACHE_DIR", t.TempDir())
	root := filepath.Join(t.TempDir(), "sessions")
	os.MkdirAll(root, 0700)
	path := filepath.Join(root, "chat.jsonl")
	initial := "{\"type\":\"session\",\"id\":\"chat\",\"cwd\":\"" + root + "\"}\n{\"type\":\"message\",\"message\":{\"role\":\"user\",\"content\":\"Hello\"}}\n"
	os.WriteFile(path, []byte(initial), 0600)
	reader := &piReader{roots: []string{root, root}}
	registry := NewRegistry(reader)
	list, err := registry.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	appended := "{\"type\":\"message\",\"message\":{\"role\":\"assistant\",\"content\":\"Latest reply\"},\"extra\":{\"tool\":\"preserved\"}}\n"
	os.WriteFile(path, []byte(initial+appended), 0600)
	transcript, err := registry.Load(list[0])
	if err != nil || len(transcript.Messages) != 2 || transcript.Messages[1].Content != "Latest reply" {
		t.Fatalf("live transcript = %+v, %v", transcript, err)
	}
	page, err := registry.ReadNative("pi", "chat", "", 1)
	if err != nil || page.Complete {
		t.Fatalf("first native page = %+v, %v", page, err)
	}
	next, err := registry.ReadNative("pi", "chat", page.Next, 10)
	if err != nil || !next.Complete || len(next.Records) != 2 {
		t.Fatalf("remaining native page = %+v, %v", next, err)
	}
	if !strings.Contains(string(next.Records[1].Raw), `"tool":"preserved"`) {
		t.Fatal("native field was lost")
	}
	source, err := os.ReadFile(path)
	if err != nil || string(source) != initial+appended {
		t.Fatal("source changed during list or history reads")
	}
	updated, err := registry.List()
	if err != nil || updated[0].MessageCount != 2 {
		t.Fatalf("changed list = %+v, %v", updated, err)
	}
	newPath := filepath.Join(root, "second.jsonl")
	os.WriteFile(newPath, []byte(strings.Replace(initial, `"id":"chat"`, `"id":"second"`, 1)), 0600)
	added, err := registry.List()
	if err != nil || len(added) != 2 {
		t.Fatalf("new session not discovered: %+v %v", added, err)
	}
	os.Remove(path)
	remaining, err := registry.List()
	if err != nil || len(remaining) != 1 || remaining[0].ID != "second" {
		t.Fatalf("deleted session retained: %+v %v", remaining, err)
	}
}

func TestSummaryCacheFallbackAndChangingFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SHEEP_CACHE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "conversation-scan.db"), []byte("corrupt cache"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "session.jsonl")
	os.WriteFile(path, []byte("first"), 0600)
	cache := openSummaryCache(activity.Pi)
	got, ok := cache.summarize(path, func(path string) (Conversation, bool) {
		os.WriteFile(path, []byte("grew during parse"), 0600)
		return Conversation{ID: "live", Harness: activity.Pi}, true
	}, nil)
	if !ok || got.ID != "live" {
		t.Fatal("damaged cache prevented reading")
	}
	if len(cache.used) != 0 {
		t.Fatal("file changed during parse but was cached")
	}
	cache.flush()
}

func TestCodexCachedTitleUpdatesWithoutChangingRollout(t *testing.T) {
	t.Setenv("SHEEP_CACHE_DIR", t.TempDir())
	root := t.TempDir()
	t.Setenv("SHEEP_CODEX_HOME", root)
	sessions := filepath.Join(root, "sessions")
	os.MkdirAll(sessions, 0700)
	path := filepath.Join(sessions, "session.jsonl")
	os.WriteFile(path, []byte(`{"type":"session_meta","payload":{"id":"rename-test","cwd":"`+root+`"}}`+"\n"), 0600)
	index := filepath.Join(root, indexFileName)
	os.WriteFile(index, []byte(`{"id":"rename-test","thread_name":"Before"}`+"\n"), 0600)
	reader := &codexReader{roots: []string{sessions}}
	first, err := reader.List()
	if err != nil || len(first) != 1 || first[0].Title != "Before" {
		t.Fatalf("initial title: %+v %v", first, err)
	}
	os.WriteFile(index, []byte(`{"id":"rename-test","thread_name":"After"}`+"\n"), 0600)
	next, err := reader.List()
	if err != nil || len(next) != 1 || next[0].Title != "After" {
		t.Fatalf("cached title: %+v %v", next, err)
	}
}
