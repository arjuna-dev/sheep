package conversations

import (
	"fmt"
	"strings"
)

// Rendering budget for a handoff prompt. Harnesses differ in context size, so
// this stays conservative: the goal is to carry the thread of the conversation,
// not to replay every token. When a transcript exceeds the budget the oldest
// middle turns are dropped and an explicit elision marker is inserted, because
// silently truncating context produces confidently wrong continuations.
const (
	maxPromptCharacters  = 24000
	maxMessageCharacters = 4000
	headMessages         = 4
	tailMessages         = 20
)

// Render turns a transcript into the plain-text conversation body.
func Render(transcript Transcript) string {
	messages := budgetMessages(transcript.Messages)
	var builder strings.Builder
	for _, message := range messages {
		if message.Elision != "" {
			builder.WriteString("\n[" + message.Elision + "]\n\n")
			continue
		}
		builder.WriteString(strings.ToUpper(message.Role))
		builder.WriteString(":\n")
		builder.WriteString(clampText(message.Content, maxMessageCharacters))
		builder.WriteString("\n\n")
	}
	return strings.TrimSpace(builder.String())
}

// renderedMessage is a Message plus an optional elision marker used when the
// transcript had to be shortened to fit the prompt budget.
type renderedMessage struct {
	Message
	Elision string
}

func budgetMessages(messages []Message) []renderedMessage {
	rendered := make([]renderedMessage, 0, len(messages))
	total := 0
	for _, message := range messages {
		total += len(message.Content)
		rendered = append(rendered, renderedMessage{Message: message})
	}
	if total <= maxPromptCharacters || len(messages) <= headMessages+tailMessages {
		return rendered
	}
	dropped := len(messages) - headMessages - tailMessages
	out := make([]renderedMessage, 0, headMessages+tailMessages+1)
	out = append(out, rendered[:headMessages]...)
	out = append(out, renderedMessage{
		Elision: fmt.Sprintf("%d earlier messages omitted to fit the new session's context", dropped),
	})
	out = append(out, rendered[len(rendered)-tailMessages:]...)
	return out
}

func clampText(text string, limit int) string {
	text = strings.TrimSpace(text)
	if len(text) <= limit {
		return text
	}
	return strings.TrimSpace(text[:limit]) + "\n[… message truncated …]"
}

// TranscriptDocument renders the full conversation as a standalone file. Unlike
// the prompt this carries no instructions and is not budget-trimmed: the agent
// reads it only when it needs the history, so there is no reason to spend the
// new session's context on turns it may never look at.
func TranscriptDocument(transcript Transcript) string {
	conversation := transcript.Conversation
	var builder strings.Builder
	title := strings.TrimSpace(conversation.Title)
	if title == "" {
		title = "Conversation"
	}
	builder.WriteString("# " + title + "\n\n")
	builder.WriteString("Origin harness: " + string(conversation.Harness) + "\n")
	if conversation.Path != "" {
		builder.WriteString("Working directory: " + conversation.Path + "\n")
	}
	if !conversation.UpdatedAt.IsZero() {
		builder.WriteString("Last active: " + conversation.UpdatedAt.Local().Format("2006-01-02 15:04") + "\n")
	}
	if transcript.Compacted {
		builder.WriteString("Note: the origin harness compacted this conversation, so what follows is its own condensed summary rather than the full turn-by-turn history.\n")
	}
	builder.WriteString("\n")
	for _, message := range transcript.Messages {
		builder.WriteString("## " + strings.ToUpper(strings.TrimSpace(message.Role)) + "\n\n")
		builder.WriteString(strings.TrimSpace(message.Content))
		builder.WriteString("\n\n")
	}
	return strings.TrimSpace(builder.String()) + "\n"
}

// HandoffPrompt builds the prompt injected when continuing a conversation in a
// different harness. It points at the transcript file rather than inlining it:
// the history is often tens of thousands of characters, and pasting it in costs
// the new session's context whether or not the agent ever needs it.
//
// The agent is told explicitly not to read the file yet. It has nothing to act
// on until the user speaks, and reading now would only duplicate the read it
// will do when the history actually matters.
func HandoffPrompt(transcript Transcript, targetHarness, transcriptPath string) string {
	conversation := transcript.Conversation
	var builder strings.Builder
	builder.WriteString("You are continuing a conversation that was started in a different agent harness.\n\n")
	builder.WriteString("Origin harness: " + string(conversation.Harness) + "\n")
	builder.WriteString("Continuing in: " + strings.TrimSpace(targetHarness) + "\n")
	if conversation.Path != "" {
		builder.WriteString("Working directory: " + conversation.Path + "\n")
	}
	if !conversation.UpdatedAt.IsZero() {
		builder.WriteString("Last active: " + conversation.UpdatedAt.Local().Format("2006-01-02 15:04") + "\n")
	}
	if transcript.Compacted {
		builder.WriteString("Note: the origin harness compacted this conversation, so the transcript is its own condensed summary rather than the full turn-by-turn history.\n")
	}
	builder.WriteString("\nThe previous conversation is saved at:\n")
	builder.WriteString(transcriptPath + "\n")
	builder.WriteString("\nDo not read it now and do not take any action yet. Wait for the user's next message, and read that file when you need the earlier context.\n")
	builder.WriteString("\nReply with exactly: Okay, I'm ready to continue working.\n")
	return builder.String()
}
