package activity

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// scanCache memoizes the expensive part of filesystem discovery: parsing agent
// session files. Walking the tree is cheap, but parsing 15k+ JSON documents on
// every launch is not, and those files are immutable once written.
//
// Each entry is keyed by path and validated against the file's mtime and size.
// A file whose stat still matches replays its cached records without being
// reopened; anything new or modified is parsed and written back.
//
// The cache is sheep-owned (never inside a harness store) and is strictly an
// optimization: every failure path falls back to a normal parse, so a missing
// sqlite3, an unwritable directory, or a corrupt cache costs speed and never
// correctness.
type scanCache struct {
	mu      sync.Mutex
	path    string
	entries map[string]scanCacheEntry
	dirty   bool
	usable  bool
}

type scanCacheEntry struct {
	ModTimeUnixNano int64    `json:"m"`
	Size            int64    `json:"s"`
	Records         []Record `json:"r"`
}

var (
	sharedScanCache     *scanCache
	sharedScanCacheOnce sync.Once
)

// defaultScanCache returns the process-wide cache, loading it once.
func defaultScanCache() *scanCache {
	sharedScanCacheOnce.Do(func() {
		sharedScanCache = openScanCache()
	})
	return sharedScanCache
}

func scanCachePath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("SHEEP_CACHE_DIR")); override != "" {
		return filepath.Join(override, "activity-scan.db"), nil
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "sheep", "cache", "activity-scan.db"), nil
}

func openScanCache() *scanCache {
	cache := &scanCache{entries: map[string]scanCacheEntry{}}
	path, err := scanCachePath()
	if err != nil {
		return cache
	}
	if _, err := exec.LookPath("sqlite3"); err != nil {
		// No sqlite3 on this machine: run uncached rather than failing.
		return cache
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return cache
	}
	cache.path = path
	cache.usable = true
	cache.load()
	return cache
}

func (c *scanCache) load() {
	if !c.usable {
		return
	}
	if _, err := os.Stat(c.path); err != nil {
		return
	}
	out, err := sqliteQuery(c.path, "SELECT source, path, mtime, size, records FROM scan;")
	if err != nil {
		return
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\x1e", 5)
		if len(fields) != 5 {
			continue
		}
		modTime, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			continue
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil {
			continue
		}
		var records []Record
		if err := json.Unmarshal([]byte(fields[4]), &records); err != nil {
			continue
		}
		c.entries[cacheKey(fields[1], fields[0])] = scanCacheEntry{ModTimeUnixNano: modTime, Size: size, Records: records}
	}
}

// cacheKey scopes an entry to the source that produced it.
//
// Records carry the harness and source name that parsed them, and several
// harnesses scan overlapping roots concurrently. Keying on the path alone lets
// whichever goroutine wins the race attribute a file to the wrong harness,
// which changes results between runs.
func cacheKey(path, sourceName string) string {
	// Stored as two columns rather than a delimited key: control bytes do not
	// survive the sqlite3 CLI intact, and the in-memory map only needs a
	// separator that cannot occur in a source name.
	return sourceName + "\x00" + path
}

// lookup returns cached records when the file's stat is unchanged.
func (c *scanCache) lookup(path, sourceName string, info os.FileInfo) ([]Record, bool) {
	if c == nil || !c.usable {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[cacheKey(path, sourceName)]
	if !ok {
		return nil, false
	}
	if entry.ModTimeUnixNano != info.ModTime().UnixNano() || entry.Size != info.Size() {
		return nil, false
	}
	return entry.Records, true
}

func (c *scanCache) store(path, sourceName string, info os.FileInfo, records []Record) {
	if c == nil || !c.usable {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[cacheKey(path, sourceName)] = scanCacheEntry{
		ModTimeUnixNano: info.ModTime().UnixNano(),
		Size:            info.Size(),
		Records:         records,
	}
	c.dirty = true
}

// flushScope persists the cache after one root has been walked.
//
// Pruning is deliberately based on the file still existing rather than on the
// caller's seen set: each root walk only observes its own subtree, so dropping
// everything it did not see would evict the other harnesses' entries on every
// scan and defeat the cache entirely.
func (c *scanCache) flushScope(seen map[string]bool) {
	if c == nil || !c.usable {
		return
	}
	c.mu.Lock()
	if !c.dirty {
		c.mu.Unlock()
		return
	}
	for key := range c.entries {
		if seen[key] {
			continue
		}
		parts := strings.SplitN(key, "\x00", 2)
		if len(parts) != 2 {
			delete(c.entries, key)
			continue
		}
		if _, err := os.Stat(parts[1]); os.IsNotExist(err) {
			delete(c.entries, key)
		}
	}

	var statements strings.Builder
	statements.WriteString("PRAGMA journal_mode=WAL;\n")
	statements.WriteString("CREATE TABLE IF NOT EXISTS scan (source TEXT, path TEXT, mtime INTEGER, size INTEGER, records TEXT, PRIMARY KEY(source, path));\n")
	statements.WriteString("BEGIN;\n")
	statements.WriteString("DELETE FROM scan;\n")
	for key, entry := range c.entries {
		parts := strings.SplitN(key, "\x00", 2)
		if len(parts) != 2 {
			continue
		}
		payload, err := json.Marshal(entry.Records)
		if err != nil {
			continue
		}
		statements.WriteString(fmt.Sprintf(
			"INSERT OR REPLACE INTO scan VALUES(%s,%s,%d,%d,%s);\n",
			sqliteQuote(parts[0]), sqliteQuote(parts[1]), entry.ModTimeUnixNano, entry.Size, sqliteQuote(string(payload)),
		))
	}
	statements.WriteString("COMMIT;\n")
	c.dirty = false
	c.mu.Unlock()

	// A failed write only costs the next run its speedup.
	_ = sqliteExec(c.path, statements.String())
}

func sqliteQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func sqliteQuery(database, query string) (string, error) {
	cmd := exec.Command("sqlite3", "-readonly", "-separator", "\x1e", database, query)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func sqliteExec(database, statements string) error {
	cmd := exec.Command("sqlite3", database)
	cmd.Stdin = strings.NewReader(statements)
	return cmd.Run()
}
