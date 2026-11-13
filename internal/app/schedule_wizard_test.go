package app

import (
	"reflect"
	"testing"
	"time"
)

func TestGuidedScheduleArgsDaily(t *testing.T) {
	got, err := guidedScheduleArgs("codex", "codex-review-20261012-0930", "repo", "09:30", "daily", "", "Review this repository")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"create", "codex-review-20261012-0930", "--provider", "codex", "--project", "repo", "--daily", "09:30", "--prompt", "Review this repository"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("guidedScheduleArgs() = %#v, want %#v", got, want)
	}
}

func TestGuidedScheduleArgsWeekly(t *testing.T) {
	got, err := guidedScheduleArgs("hermes", "weekly-check", "repo", "08:05", "weekly", "fri", "Review blockers")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"create", "weekly-check", "--provider", "hermes", "--project", "repo", "--weekly", "fri@08:05", "--prompt", "Review blockers"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("guidedScheduleArgs() = %#v, want %#v", got, want)
	}
}

func TestGuidedScheduleArgsRejectsInvalidTimeAndFrequency(t *testing.T) {
	for _, tc := range []struct {
		name      string
		timeText  string
		frequency string
		weekday   string
	}{
		{name: "bad time", timeText: "25:61", frequency: "daily"},
		{name: "bad frequency", timeText: "09:00", frequency: "monthly"},
		{name: "bad weekday", timeText: "09:00", frequency: "weekly", weekday: "funday"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := guidedScheduleArgs("codex", "review", "repo", tc.timeText, tc.frequency, tc.weekday, "Review"); err == nil {
				t.Fatal("expected invalid guided schedule to fail")
			}
		})
	}
}

func TestGuidedJobNameUsesHarnessPromptAndTime(t *testing.T) {
	got := guidedJobName("claude", "Review the release blockers", time.Date(2026, time.October, 12, 9, 30, 0, 0, time.Local))
	if got != "claude-review-the-release-blockers-20261012-0930" {
		t.Fatalf("guidedJobName() = %q", got)
	}
}
