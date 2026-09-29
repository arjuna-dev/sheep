package conversations

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/arjuna-dev/sheep/internal/paths"
)

// handoffDirName holds rendered transcripts handed to another harness. They
// live under sheep's own directory rather than a temporary one because the
// agent may open the file hours into a session, long after /tmp would have
// been swept.
const handoffDirName = "handoffs"

var unsafeFileChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// HandoffDir is the directory holding rendered transcripts.
func HandoffDir() (string, error) {
	support, err := paths.SupportDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(support, handoffDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// WriteHandoffTranscript renders the conversation to a stable path and returns
// it. The name is derived from the conversation key, so continuing the same
// chat twice overwrites one file instead of accumulating copies.
func WriteHandoffTranscript(transcript Transcript) (string, error) {
	dir, err := HandoffDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, handoffFileName(transcript.Conversation))
	if err := os.WriteFile(path, []byte(TranscriptDocument(transcript)), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func handoffFileName(conversation Conversation) string {
	key := strings.TrimSpace(conversation.Key())
	if key == "" {
		key = "conversation"
	}
	name := unsafeFileChars.ReplaceAllString(key, "-")
	name = strings.Trim(name, "-")
	if name == "" {
		name = "conversation"
	}
	return name + ".md"
}
