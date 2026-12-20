package conversations

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/arjuna-dev/sheep/internal/activity"
)

func TestOpenCodeMessageTextReadsV2ContentArray(t *testing.T) {
	raw := `{"time":{"created":1797789073454,"completed":1797789075174},"content":[{"type":"reasoning","text":"thinking"},{"type":"text","text":"First"},{"type":"tool","id":"call_1","name":"shell"},{"type":"text","text":"Second"}]}`
	role, text := openCodeMessageText(raw)
	if role != "" {
		t.Fatalf("role = %q, want empty", role)
	}
	if text != "First\nSecond" {
		t.Fatalf("text = %q, want %q", text, "First\nSecond")
	}

	raw = `{"time":{"created":1797789073454},"text":"Hello","files":[],"agents":[]}`
	if role, text := openCodeMessageText(raw); role != "" || text != "Hello" {
		t.Fatalf("user message = (%q, %q), want (empty, Hello)", role, text)
	}
}

func TestOpenCodeReaderLoadsV2SessionMessages(t *testing.T) {
	if !commandExists("sqlite3") {
		t.Skip("sqlite3 not installed")
	}
	database := filepath.Join(t.TempDir(), "opencode.db")
	query := `CREATE TABLE session_message (
		id text PRIMARY KEY,
		session_id text NOT NULL,
		type text NOT NULL,
		seq integer NOT NULL,
		time_created integer NOT NULL,
		time_updated integer NOT NULL,
		data text NOT NULL
	);
	INSERT INTO session_message VALUES ('msg_1','ses_test','user',1,1000,1000,'{"text":"Hello","files":[],"agents":[]}');
	INSERT INTO session_message VALUES ('msg_2','ses_test','assistant',2,2000,2000,'{"content":[{"type":"reasoning","text":"thinking"},{"type":"text","text":"Hi"}]}');`
	if output, err := exec.Command("sqlite3", database, query).CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 setup failed: %v: %s", err, output)
	}

	reader := &openCodeReader{}
	transcript, err := reader.Load(Conversation{
		ID:       "ses_test",
		Harness:  activity.OpenCode,
		Location: database,
	})
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if len(transcript.Messages) != 2 {
		t.Fatalf("messages = %d, want 2: %#v", len(transcript.Messages), transcript.Messages)
	}
	if transcript.Messages[0].Role != "user" || transcript.Messages[0].Content != "Hello" {
		t.Errorf("first message = %#v, want user Hello", transcript.Messages[0])
	}
	if transcript.Messages[1].Role != "assistant" || transcript.Messages[1].Content != "Hi" {
		t.Errorf("second message = %#v, want assistant Hi", transcript.Messages[1])
	}
}
