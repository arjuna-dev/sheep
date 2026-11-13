package conversations

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/arjuna-dev/sheep/internal/activity"
	"github.com/arjuna-dev/sheep/internal/paths"
)

// Only list metadata is cached. Load and ReadNative always read the source.
// Bump this version when the list projection or its parsing rules change.
const summaryCacheVersion = 1

type summaryCacheEntry struct {
	Modified     int64        `json:"mtime"`
	Size         int64        `json:"size"`
	Dependency   string       `json:"dependency,omitempty"`
	Conversation Conversation `json:"conversation"`
}

type summaryCache struct {
	database string
	harness  activity.Harness
	entries  map[string]summaryCacheEntry
	used     map[string]summaryCacheEntry
}

func canonicalSessionPath(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Clean(path)
}

// Keep the original spelling for harness-specific directory checks while
// deduplicating physical roots, including symlinks and relative paths.
func uniqueSessionPaths(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		key := canonicalSessionPath(path)
		if !seen[key] {
			seen[key] = true
			out = append(out, path)
		}
	}
	return out
}

func openSummaryCache(harness activity.Harness) *summaryCache {
	c := &summaryCache{harness: harness, entries: map[string]summaryCacheEntry{}, used: map[string]summaryCacheEntry{}}
	if _, err := exec.LookPath("sqlite3"); err != nil {
		return c
	}
	directory := strings.TrimSpace(os.Getenv("SHEEP_CACHE_DIR"))
	if directory == "" {
		root, err := paths.RootDir()
		if err != nil {
			return c
		}
		directory = filepath.Join(root, "cache")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return c
	}
	c.database = filepath.Join(directory, "conversation-scan.db")
	query := "SELECT hex(payload) FROM summaries WHERE harness='" + string(harness) + "' AND version=" + strconv.Itoa(summaryCacheVersion) + ";"
	out, err := exec.Command("sqlite3", "-readonly", c.database, query).Output()
	if err != nil {
		return c
	}
	payload, err := hex.DecodeString(strings.TrimSpace(string(out)))
	if err != nil {
		return c
	}
	var entries map[string]summaryCacheEntry
	if json.Unmarshal(payload, &entries) == nil && entries != nil {
		c.entries = entries
	}
	return c
}

func (c *summaryCache) summarize(path string, parse func(string) (Conversation, bool), dependency func(Conversation) string) (Conversation, bool) {
	key := canonicalSessionPath(path)
	info, err := os.Stat(path)
	if err != nil {
		return Conversation{}, false
	}
	if entry, ok := c.entries[key]; ok && entry.Conversation.Harness == c.harness && entry.Conversation.ID != "" && entry.Modified == info.ModTime().UnixNano() && entry.Size == info.Size() {
		if dependency == nil || entry.Dependency == dependency(entry.Conversation) {
			c.used[key] = entry
			conversation := entry.Conversation
			conversation.Location = path
			return conversation, true
		}
	}
	conversation, ok := parse(path)
	if !ok {
		return conversation, false
	}
	// An active session can grow while it is being parsed. Do not cache a
	// potentially incomplete projection under the newer file fingerprint.
	after, err := os.Stat(path)
	if err == nil && after.ModTime().Equal(info.ModTime()) && after.Size() == info.Size() {
		entry := summaryCacheEntry{Modified: info.ModTime().UnixNano(), Size: info.Size(), Conversation: conversation}
		if dependency != nil {
			entry.Dependency = dependency(conversation)
		}
		c.used[key] = entry
	}
	return conversation, true
}

func (c *summaryCache) flush() {
	if c.database == "" || reflect.DeepEqual(c.entries, c.used) {
		return
	}
	payload, err := json.Marshal(c.used)
	if err != nil {
		return
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }
	cmd := exec.Command("sqlite3", c.database)
	cmd.Stdin = strings.NewReader("PRAGMA busy_timeout=1000;\nCREATE TABLE IF NOT EXISTS summaries (harness TEXT PRIMARY KEY, version INTEGER NOT NULL, payload TEXT NOT NULL);\nINSERT OR REPLACE INTO summaries VALUES(" + quote(string(c.harness)) + "," + strconv.Itoa(summaryCacheVersion) + "," + quote(string(payload)) + ");\n")
	// A missing, unwritable, or damaged cache only costs performance.
	if cmd.Run() == nil {
		_ = os.Chmod(c.database, 0600)
	}
}
