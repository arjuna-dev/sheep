package bridge

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTokenUsageFromClaudeNativeRecord(t *testing.T) {
	raw := json.RawMessage(`{"type":"assistant","timestamp":"2026-10-12T10:00:00Z","message":{"model":"claude-sonnet-4","usage":{"input_tokens":12,"output_tokens":5,"cache_read_input_tokens":8,"cache_creation_input_tokens":4}}}`)
	got := tokenUsageFromRecord(raw, nil)
	if len(got) != 1 {
		t.Fatalf("parsed usage events = %#v, want one", got)
	}
	if got[0].model != "claude-sonnet-4" || got[0].usage != (tokenUsage{Input: 12, Output: 5, CacheRead: 8, CacheWrite: 4}) {
		t.Fatalf("parsed event = %#v", got[0])
	}
	if got[0].at.IsZero() {
		t.Fatal("timestamp should be parsed from the native record")
	}
}

func TestTokenUsageUsesLastCodexDeltaInsteadOfCumulativeTotal(t *testing.T) {
	raw := json.RawMessage(`{"type":"event_msg","timestamp":"2026-10-12T10:00:00Z","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":2,"output_tokens":3},"total_token_usage":{"input_tokens":20,"output_tokens":30}}}}`)
	got := tokenUsageFromRecord(raw, nil)
	if len(got) != 1 || got[0].usage != (tokenUsage{Input: 2, Output: 3}) {
		t.Fatalf("parsed usage events = %#v, want last per-turn delta", got)
	}
}

func TestSummarizeUsageBuildsDailyAndHarnessBreakdowns(t *testing.T) {
	now := time.Date(2026, time.October, 12, 10, 0, 0, 0, time.UTC)
	events := []usageEvent{
		{Harness: "codex", Model: "gpt-x", Project: "repo", Chat: "Review", ChatKey: "codex:1", At: now.Add(-time.Hour), Usage: tokenUsage{Input: 10, Output: 2}},
		{Harness: "claude", Model: "claude-y", Project: "repo", Chat: "Review", ChatKey: "claude:2", At: now.Add(-8 * 24 * time.Hour), Usage: tokenUsage{Input: 3, Output: 4}},
	}
	week := summarizeUsage(events, now.Add(-7*24*time.Hour), now, 7)
	month := summarizeUsage(events, now.Add(-30*24*time.Hour), now, 30)
	if week.Totals.total() != 12 || len(week.ByHarness) != 1 || len(week.Daily) != 7 {
		t.Fatalf("seven day summary = %#v", week)
	}
	if month.Totals.total() != 19 || len(month.ByHarness) != 2 || len(month.Daily) != 30 || len(month.ByModelDaily) != 2 {
		t.Fatalf("thirty day summary = %#v", month)
	}
	if month.ByModelDaily[0].Model != "claude-y" || month.ByModelDaily[1].Model != "gpt-x" {
		t.Fatalf("model time series = %#v", month.ByModelDaily)
	}
}
