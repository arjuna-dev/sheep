package app

import (
	"reflect"
	"testing"
)

func TestAskCommandUsesHarnessHeadlessInterface(t *testing.T) {
	tests := []struct {
		harness string
		want    []string
	}{
		{harness: "codex", want: []string{"codex", "exec", "--sandbox", "read-only", "--ask-for-approval", "never", "Summarize this project"}},
		{harness: "claude", want: []string{"claude", "-p", "Summarize this project", "--permission-mode", "plan"}},
		{harness: "pi", want: []string{"pi", "--tools", "read,grep,find,ls", "--print", "Summarize this project"}},
		{harness: "hermes", want: []string{"hermes", "chat", "--oneshot", "--toolsets", "safe", "-q", "Summarize this project"}},
		{harness: "opencode", want: []string{"opencode", "run", "--agent", "plan", "Summarize this project"}},
		{harness: "antigravity", want: []string{"agy", "--sandbox", "--print", "Summarize this project"}},
	}
	for _, test := range tests {
		t.Run(test.harness, func(t *testing.T) {
			program, args, err := askCommand(test.harness, "Summarize this project")
			if err != nil {
				t.Fatal(err)
			}
			got := append([]string{program}, args...)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("askCommand() = %#v, want %#v", got, test.want)
			}
		})
	}
}
