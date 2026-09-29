package activity

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NormalizeDirectory exposes the shared directory canonicalization used by
// activity adapters so other packages resolve paths identically.
func NormalizeDirectory(value string) (string, bool) {
	return normalizeDirectory(value)
}

func normalizeDirectory(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	if strings.HasPrefix(value, "~"+string(os.PathSeparator)) {
		if home, err := os.UserHomeDir(); err == nil {
			value = filepath.Join(home, strings.TrimPrefix(value, "~"+string(os.PathSeparator)))
		}
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", false
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = filepath.Clean(resolved)
	}
	return abs, true
}

func shouldIgnoreActivityPath(harness Harness, path string) bool {
	path = filepath.ToSlash(filepath.Clean(strings.TrimSpace(path)))
	if filepath.Base(path) == ".git" {
		return true
	}
	if isInternalActivityPath(path) {
		return true
	}
	if harness != Codex {
		return false
	}
	return strings.Contains(path, "/.codex/visualizations/") || strings.Contains(path, "/.codex/attachments/")
}

// IsInternalActivityPath identifies agent-owned and sheep-owned workspaces
// that should not become automatically discovered user projects. Explicitly
// tracked projects are still retained by the project registry.
func IsInternalActivityPath(path string) bool {
	return isInternalActivityPath(filepath.ToSlash(filepath.Clean(strings.TrimSpace(path))))
}

func isInternalActivityPath(path string) bool {
	if hasPathComponent(path, ".git") || hasPathComponent(path, "node_modules") {
		return true
	}
	home, err := activityHomeDir()
	if err != nil {
		return false
	}
	applicationSupport := filepath.Join(home, "Library", "Application Support")
	internalRoots := []string{
		filepath.Join(home, ".claude"),
		filepath.Join(home, ".codex"),
		filepath.Join(home, ".hermes"),
		filepath.Join(home, ".pi"),
		filepath.Join(applicationSupport, "Claude"),
		filepath.Join(applicationSupport, "Claude Desktop"),
		filepath.Join(applicationSupport, "Anthropic", "Claude"),
		filepath.Join(applicationSupport, "com.anthropic.claude"),
		filepath.Join(applicationSupport, "com.anthropic.claude.desktop"),
		filepath.Join(applicationSupport, "Hermes"),
		filepath.Join(applicationSupport, "Hermes Agent"),
		filepath.Join(applicationSupport, "com.hermes.agent"),
		filepath.Join(applicationSupport, "Pi"),
		filepath.Join(applicationSupport, "pi"),
	}
	// Both the current and former support directory names are matched: a
	// rename does not move the data already on disk, and scheduled run slots
	// left under the old name are still not projects.
	for _, own := range []string{"sheep", "declaw"} {
		internalRoots = append(internalRoots,
			filepath.Join(applicationSupport, own, "ai-agent"),
			filepath.Join(applicationSupport, own, "support", "runs"),
		)
	}
	for _, root := range internalRoots {
		if pathWithin(path, filepath.ToSlash(filepath.Clean(root))) {
			return true
		}
	}
	for _, own := range []string{"sheep", "declaw"} {
		projectsRoot := filepath.Join(applicationSupport, own, "projects")
		if pathWithin(path, filepath.ToSlash(filepath.Clean(projectsRoot))) && hasPathComponent(path, "WORKSPACE") {
			return true
		}
	}
	return false
}

// IsOneOffWorkspacePath identifies the scratch directories a harness creates
// for a single run, such as ~/Documents/Codex/2026-09-26/s. They are named
// after the first word of the prompt, so they are meaningless as projects, but
// the conversations that happened inside them are still worth listing.
func IsOneOffWorkspacePath(path string) bool {
	cleaned := filepath.ToSlash(filepath.Clean(strings.TrimSpace(path)))
	if cleaned == "" {
		return false
	}
	home, err := activityHomeDir()
	if err != nil {
		return false
	}
	// activityHomeDir resolves symlinks, so the candidate must be resolved the
	// same way or the two never share a prefix (on macOS /var vs /private/var).
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		cleaned = filepath.ToSlash(filepath.Clean(resolved))
	}
	root := filepath.ToSlash(filepath.Join(home, "Documents", "Codex"))
	if !pathWithin(cleaned, root) || cleaned == root {
		return false
	}
	relative := strings.TrimPrefix(strings.TrimPrefix(cleaned, root), "/")
	parts := strings.Split(relative, "/")
	// The first component below the root is the run date, either alone with
	// the prompt slug nested beneath it (2026-09-26/s) or joined to the slug
	// in the older layout (2026-04-22-use-computer-use-plugin).
	return len(parts) > 0 && startsWithRunDate(parts[0])
}

// startsWithRunDate reports whether a path component begins with a YYYY-MM-DD
// run date.
func startsWithRunDate(value string) bool {
	const dateLength = len("2006-01-02")
	if len(value) < dateLength {
		return false
	}
	if len(value) > dateLength && value[dateLength] != '-' {
		return false
	}
	_, err := time.Parse("2006-01-02", value[:dateLength])
	return err == nil
}

func hasPathComponent(path, component string) bool {
	for _, part := range strings.Split(filepath.ToSlash(filepath.Clean(path)), "/") {
		if part == component {
			return true
		}
	}
	return false
}

func activityHomeDir() (string, error) {
	if home := strings.TrimSpace(os.Getenv("HOME")); home != "" {
		home = filepath.Clean(home)
		if resolved, err := filepath.EvalSymlinks(home); err == nil {
			home = filepath.Clean(resolved)
		}
		return home, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = filepath.Clean(resolved)
	}
	return home, nil
}

func pathWithin(path, root string) bool {
	path = filepath.Clean(filepath.FromSlash(path))
	root = filepath.Clean(filepath.FromSlash(root))
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)))
}
