package bridge

import "testing"

func TestFuzzyTextMatchFindsExactAndTypoMatches(t *testing.T) {
	for _, tc := range []struct {
		name  string
		text  string
		query string
	}{
		{name: "exact phrase", text: "Search across all chat content", query: "all chat"},
		{name: "small typo", text: "The command launcher is ready", query: "comand"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			score, at := fuzzyTextMatch(tc.text, tc.query)
			if score <= 0 || at < 0 {
				t.Fatalf("fuzzyTextMatch(%q, %q) = %d at %d", tc.text, tc.query, score, at)
			}
		})
	}
}

func TestSearchSnippetAddsSurroundingContext(t *testing.T) {
	text := "one two three four five six seven eight nine ten eleven"
	snippet := searchSnippet(text, 20, 5)
	if snippet == "" || len(snippet) <= 5 {
		t.Fatalf("searchSnippet() = %q, want surrounding content", snippet)
	}
}
