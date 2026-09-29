package conversations

import "testing"

// An untitled conversation is still identifiable by where it ran plus how it
// opened, rather than showing a wall of prompt text.
func TestFallbackTitleCombinesProjectAndExcerpt(t *testing.T) {
	got := FallbackTitle("/Users/me/projects/pm-at-heydata", "This is a scheduled Claude readiness probe that runs every weekday")
	want := "pm-at-heydata: This is a scheduled…"
	if got != want {
		t.Errorf("FallbackTitle = %q, want %q", got, want)
	}
}

func TestFallbackTitleHandlesMissingParts(t *testing.T) {
	if got, want := FallbackTitle("/Users/me/repo", ""), "repo"; got != want {
		t.Errorf("no prompt: got %q, want %q", got, want)
	}
	if got, want := FallbackTitle("", "short prompt"), "short prompt"; got != want {
		t.Errorf("no path: got %q, want %q", got, want)
	}
	if got, want := FallbackTitle("", ""), ""; got != want {
		t.Errorf("neither: got %q, want %q", got, want)
	}
}

// A prompt shorter than the excerpt budget is not given a misleading ellipsis.
func TestFallbackTitleOmitsEllipsisWhenShort(t *testing.T) {
	got := FallbackTitle("/Users/me/repo", "fix bug")
	if want := "repo: fix bug"; got != want {
		t.Errorf("FallbackTitle = %q, want %q", got, want)
	}
}

// Scheduler scaffolding must not become a title; it is the same for every
// scheduled run and identifies nothing.
func TestScheduledProbePromptIsPreamble(t *testing.T) {
	if !LooksLikePreamble("This is a scheduled Claude readiness probe. Your first and only task is to run") {
		t.Error("scheduled probe prompt should be treated as preamble")
	}
}
