package activity

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanCacheRoundTripsRecords(t *testing.T) {
	t.Setenv("SHEEP_CACHE_DIR", t.TempDir())
	cache := openScanCache()
	if !cache.usable {
		t.Skip("sqlite3 unavailable")
	}

	file := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(file, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}

	want := []Record{{Path: "/tmp/demo", Harness: Claude, LastUsedAt: time.Unix(1700000000, 0).UTC(), Source: "claude local files"}}
	cache.store(file, "claude local files", info, want)
	cache.flushScope(map[string]bool{cacheKey(file, "claude local files"): true})

	reopened := openScanCache()
	got, ok := reopened.lookup(file, "claude local files", info)
	if !ok {
		t.Fatal("lookup miss after flush")
	}
	if len(got) != 1 || got[0].Path != want[0].Path || got[0].Harness != want[0].Harness {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// Overlapping roots are scanned concurrently by several harnesses, so an entry
// must never be served to a source that did not produce it.
func TestScanCacheIsScopedPerSource(t *testing.T) {
	t.Setenv("SHEEP_CACHE_DIR", t.TempDir())
	cache := openScanCache()
	if !cache.usable {
		t.Skip("sqlite3 unavailable")
	}

	file := filepath.Join(t.TempDir(), "shared.json")
	if err := os.WriteFile(file, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}

	cache.store(file, "claude local files", info, []Record{{Path: "/a", Harness: Claude}})
	if _, ok := cache.lookup(file, "codex local files", info); ok {
		t.Fatal("codex read an entry cached by claude")
	}
	if _, ok := cache.lookup(file, "claude local files", info); !ok {
		t.Fatal("claude lost its own entry")
	}
}

// A rewritten file must not replay stale parsed records.
func TestScanCacheInvalidatesOnChange(t *testing.T) {
	t.Setenv("SHEEP_CACHE_DIR", t.TempDir())
	cache := openScanCache()
	if !cache.usable {
		t.Skip("sqlite3 unavailable")
	}

	file := filepath.Join(t.TempDir(), "session.json")
	if err := os.WriteFile(file, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(file)
	cache.store(file, "claude local files", info, []Record{{Path: "/old"}})

	if err := os.WriteFile(file, []byte(`{"changed":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, _ := os.Stat(file)
	if _, ok := cache.lookup(file, "claude local files", changed); ok {
		t.Fatal("served stale records for a modified file")
	}
}

// Without sqlite3 the cache degrades to a no-op instead of failing.
func TestScanCacheWithoutSQLiteIsInert(t *testing.T) {
	cache := &scanCache{entries: map[string]scanCacheEntry{}}
	file := filepath.Join(t.TempDir(), "x.json")
	_ = os.WriteFile(file, []byte(`{}`), 0o644)
	info, _ := os.Stat(file)

	cache.store(file, "claude local files", info, []Record{{Path: "/a"}})
	if _, ok := cache.lookup(file, "claude local files", info); ok {
		t.Fatal("unusable cache returned a hit")
	}
	cache.flushScope(nil)
}
