package conversations

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/arjuna-dev/sheep/internal/activity"
)

// codexTitleIndex resolves the human-readable thread names Codex keeps outside
// the rollout files.
//
// Rollouts themselves carry no title. Codex maintains ~/.codex/session_index.jsonl
// with one record per thread:
//
//	{"id":"<thread id>","thread_name":"Fix cron scheduling","updated_at":"..."}
//
// The id there is the ROOT thread id, which appears in a rollout's session_meta
// as payload.session_id. It is not the uuid in the rollout filename: matching on
// the filename yields nothing, while matching on session_id resolves most
// rollouts. Older rollouts predate the index and subagent spawns never get their
// own entry, so callers must keep a fallback.
type codexTitleIndex struct {
	once   sync.Once
	titles map[string]string
}

// indexFileName is the on-disk index Codex maintains beside its sessions tree.
const indexFileName = "session_index.jsonl"

// lookup returns the recorded thread name for a root thread id.
func (c *codexTitleIndex) lookup(sessionID string) (string, bool) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "", false
	}
	c.once.Do(c.load)
	title, found := c.titles[sessionID]
	return title, found
}

// load reads the index once. A missing or malformed index is not an error: the
// caller falls back to deriving a title from the first user turn.
func (c *codexTitleIndex) load() {
	c.titles = map[string]string{}
	for _, path := range codexIndexPaths() {
		loadCodexIndexFile(path, c.titles)
	}
}

// loadCodexIndexFile merges one index file into titles. A missing or malformed
// file is not an error: the caller falls back to deriving a title from the
// first user turn.
func loadCodexIndexFile(path string, titles map[string]string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		var record struct {
			ID         string `json:"id"`
			ThreadName string `json:"thread_name"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			continue
		}
		name := strings.TrimSpace(record.ThreadName)
		if record.ID == "" || name == "" {
			continue
		}
		// Later records win: the file is append-only and a thread can be
		// renamed, so the last entry is the current name.
		titles[record.ID] = name
	}
}

// codexIndexPaths locates session_index.jsonl next to each known sessions root.
func codexIndexPaths() []string {
	var out []string
	seen := map[string]bool{}
	for _, root := range uniqueSessionPaths(append([]string{codexSessionsRoot()}, activity.KnownDataLocations(string(activity.Codex))...)) {
		// roots are .../sessions and .../archived_sessions; the index sits in
		// the codex home directory that contains them.
		candidate := filepath.Join(filepath.Dir(filepath.Clean(root)), indexFileName)
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		if _, err := os.Stat(candidate); err == nil {
			out = append(out, candidate)
		}
	}
	return out
}
