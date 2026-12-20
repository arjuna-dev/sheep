package conversations

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
)

// ImportTranscript creates a new native conversation in target. It never edits
// the source conversation. Each successful import has its own harness-native
// ID and appears as a separate conversation in both harnesses.
func ImportTranscript(transcript Transcript, target activity.Harness) (Conversation, error) {
	if len(transcript.Messages) == 0 {
		return Conversation{}, errors.New("the conversation has no readable messages to import")
	}
	cwd := transcript.Conversation.Path
	if strings.TrimSpace(cwd) == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return Conversation{}, err
		}
	}
	if absolute, err := filepath.Abs(cwd); err == nil {
		cwd = absolute
	}
	title := importTitle(transcript)
	messages := importMessages(transcript.Messages)
	created := time.Now().UTC()

	switch target {
	case activity.Pi:
		return importPiTranscript(messages, cwd, title, created)
	case activity.Claude:
		return importClaudeTranscript(messages, cwd, title, created)
	case activity.Codex:
		return importCodexTranscript(messages, cwd, title, created)
	case activity.Hermes:
		return importHermesTranscript(messages, cwd, title, created)
	case activity.OpenCode:
		return importOpenCodeTranscript(messages, cwd, title, created)
	case activity.Antigravity:
		return Conversation{}, errors.New("native conversation import to Antigravity is not supported: its documented importer only copies Antigravity desktop sessions, and it exposes no external transcript import format")
	default:
		return Conversation{}, fmt.Errorf("native conversation import to %q is not supported", target)
	}
}

func importTitle(transcript Transcript) string {
	if title := CleanTitle(transcript.Conversation.Title); title != "" {
		return title
	}
	for _, message := range transcript.Messages {
		if normalizeRole(message.Role) == "user" {
			if title := TitleCandidate(message.Content); title != "" {
				return title
			}
		}
	}
	return FallbackTitle(transcript.Conversation.Path, "Imported conversation")
}

func importMessages(messages []Message) []Message {
	out := make([]Message, 0, len(messages))
	for _, message := range messages {
		message.Role = normalizeRole(message.Role)
		switch message.Role {
		case "user", "assistant":
		default:
			label := message.Role
			if label == "" {
				label = "context"
			}
			message.Role = "user"
			message.Content = "[Imported " + label + " context]\n" + message.Content
		}
		if strings.TrimSpace(message.Content) != "" {
			out = append(out, message)
		}
	}
	return out
}

func importID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(raw[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

func shortImportID(used map[string]bool) (string, error) {
	for range 8 {
		var raw [4]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return "", err
		}
		id := hex.EncodeToString(raw[:])
		if !used[id] {
			used[id] = true
			return id, nil
		}
	}
	return "", errors.New("could not generate a unique session entry id")
}

func expandImportPath(path string) string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	return filepath.Clean(path)
}

func importRoot(envNames []string, defaultPath string) string {
	for _, name := range envNames {
		if value := strings.TrimSpace(os.Getenv(name)); value != "" {
			return expandImportPath(value)
		}
	}
	if strings.HasPrefix(defaultPath, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(defaultPath, "~/"))
		}
	}
	return filepath.Clean(defaultPath)
}

func sessionRoot(root, child string) string {
	if strings.EqualFold(filepath.Base(root), child) {
		return root
	}
	return filepath.Join(root, child)
}

func piSessionRoot() string {
	if value := strings.TrimSpace(os.Getenv("PI_CODING_AGENT_SESSION_DIR")); value != "" {
		return expandImportPath(value)
	}
	root := importRoot([]string{"SHEEP_PI_HOME", "PI_CODING_AGENT_DIR", "PI_HOME", "PI_CONFIG_DIR", "PI_DATA_DIR"}, "~/.pi/agent")
	if strings.EqualFold(filepath.Base(root), "sessions") {
		return root
	}
	if strings.EqualFold(filepath.Base(root), ".pi") {
		return filepath.Join(root, "agent", "sessions")
	}
	return filepath.Join(root, "sessions")
}

func claudeProjectsRoot() string {
	root := importRoot([]string{"SHEEP_CLAUDE_HOME", "CLAUDE_CONFIG_DIR", "CLAUDE_HOME", "CLAUDE_DATA_DIR", "CLAUDE_STATE_DIR"}, "~/.claude")
	return sessionRoot(root, "projects")
}

func codexSessionsRoot() string {
	root := importRoot([]string{"SHEEP_CODEX_HOME", "CODEX_HOME", "CODEX_CONFIG_DIR", "CODEX_DATA_DIR"}, "~/.codex")
	return sessionRoot(root, "sessions")
}

func writeNewFile(path string, contents []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err = file.Write(contents); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	if err = file.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func appendJSONLine(buffer *bytes.Buffer, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	buffer.Write(encoded)
	buffer.WriteByte('\n')
	return nil
}

func importPiTranscript(messages []Message, cwd, title string, created time.Time) (Conversation, error) {
	id, err := importID()
	if err != nil {
		return Conversation{}, err
	}
	root := piSessionRoot()
	encodedCWD := strings.Trim(filepath.ToSlash(strings.TrimPrefix(cwd, string(os.PathSeparator))), "/")
	encodedCWD = strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(encodedCWD)
	directory := filepath.Join(root, "--"+encodedCWD+"--")
	filename := created.Format("2006-01-02T15-04-05-000Z") + "_" + id + ".jsonl"
	path := filepath.Join(directory, filename)

	var contents bytes.Buffer
	if err := appendJSONLine(&contents, map[string]any{
		"type": "session", "version": 3, "id": id,
		"timestamp": created.Format(time.RFC3339Nano), "cwd": cwd, "name": title,
	}); err != nil {
		return Conversation{}, err
	}
	used := map[string]bool{}
	var parentID any
	for _, message := range messages {
		entryID, err := shortImportID(used)
		if err != nil {
			return Conversation{}, err
		}
		stamp := message.At.UTC()
		if message.At.IsZero() {
			stamp = created
		}
		var content any = message.Content
		messageEntry := map[string]any{
			"role":      message.Role,
			"content":   content,
			"timestamp": stamp.UnixMilli(),
		}
		if message.Role == "assistant" {
			messageEntry["content"] = []map[string]string{{"type": "text", "text": message.Content}}
			messageEntry["api"] = "imported"
			messageEntry["provider"] = "imported"
			messageEntry["model"] = "imported"
			messageEntry["usage"] = map[string]any{
				"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "totalTokens": 0,
				"cost": map[string]any{
					"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0, "total": 0,
				},
			}
			messageEntry["stopReason"] = "stop"
		}
		if err := appendJSONLine(&contents, map[string]any{
			"type": "message", "id": entryID, "parentId": parentID,
			"timestamp": stamp.Format(time.RFC3339Nano),
			"message":   messageEntry,
		}); err != nil {
			return Conversation{}, err
		}
		parentID = entryID
	}
	infoID, err := shortImportID(used)
	if err != nil {
		return Conversation{}, err
	}
	if err := appendJSONLine(&contents, map[string]any{
		"type": "session_info", "id": infoID, "parentId": parentID,
		"timestamp": created.Format(time.RFC3339Nano), "name": title,
	}); err != nil {
		return Conversation{}, err
	}
	if err := writeNewFile(path, contents.Bytes(), 0o600); err != nil {
		return Conversation{}, err
	}
	return Conversation{ID: id, Harness: activity.Pi, Path: cwd, Title: title, UpdatedAt: created, MessageCount: len(messages), Location: path, Source: "imported pi session"}, nil
}

func importClaudeTranscript(messages []Message, cwd, title string, created time.Time) (Conversation, error) {
	id, err := importID()
	if err != nil {
		return Conversation{}, err
	}
	projectsRoot := claudeProjectsRoot()
	encodedCWD := strings.NewReplacer("/", "-", "\\", "-").Replace(filepath.ToSlash(cwd))
	directory := filepath.Join(projectsRoot, encodedCWD)
	path := filepath.Join(directory, id+".jsonl")

	var contents bytes.Buffer
	var parentID any
	for _, message := range messages {
		recordID, err := importID()
		if err != nil {
			return Conversation{}, err
		}
		stamp := message.At.UTC()
		if message.At.IsZero() {
			stamp = created
		}
		var content any = message.Content
		if message.Role == "assistant" {
			content = []map[string]string{{"type": "text", "text": message.Content}}
		}
		if err := appendJSONLine(&contents, map[string]any{
			"type": message.Role, "uuid": recordID, "parentUuid": parentID,
			"sessionId": id, "cwd": cwd, "timestamp": stamp.Format(time.RFC3339Nano),
			"isSidechain": false, "isMeta": false,
			"message": map[string]any{"role": message.Role, "content": content},
		}); err != nil {
			return Conversation{}, err
		}
		parentID = recordID
	}
	if err := appendJSONLine(&contents, map[string]any{
		"type": "ai-title", "sessionId": id, "cwd": cwd,
		"timestamp": created.Format(time.RFC3339Nano), "aiTitle": title,
	}); err != nil {
		return Conversation{}, err
	}
	if err := writeNewFile(path, contents.Bytes(), 0o600); err != nil {
		return Conversation{}, err
	}
	return Conversation{ID: id, Harness: activity.Claude, Path: cwd, Title: title, UpdatedAt: created, MessageCount: len(messages), Location: path, Source: "imported claude session"}, nil
}

func codexTranscriptBytes(messages []Message, cwd string, id string, created time.Time) ([]byte, error) {
	var contents bytes.Buffer
	stamp := created.Format(time.RFC3339Nano)
	if err := appendJSONLine(&contents, map[string]any{
		"timestamp": stamp, "type": "session_meta",
		"payload": map[string]any{
			"id": id, "session_id": id, "timestamp": stamp, "cwd": cwd,
			"originator": "sheep", "cli_version": "0.0.0", "source": "cli", "model_provider": "openai",
		},
	}); err != nil {
		return nil, err
	}
	for _, message := range messages {
		messageTime := message.At.UTC()
		if message.At.IsZero() {
			messageTime = created
		}
		messageStamp := messageTime.Format(time.RFC3339Nano)
		textType := "output_text"
		if message.Role == "user" {
			textType = "input_text"
		}
		payload := map[string]any{
			"type": "message", "role": message.Role,
			"content": []map[string]string{{"type": textType, "text": message.Content}},
		}
		if err := appendJSONLine(&contents, map[string]any{"timestamp": messageStamp, "type": "response_item", "payload": payload}); err != nil {
			return nil, err
		}
		if message.Role == "user" {
			if err := appendJSONLine(&contents, map[string]any{
				"timestamp": messageStamp, "type": "event_msg",
				"payload": map[string]any{"type": "user_message", "message": message.Content, "text_elements": []any{}, "local_images": []any{}},
			}); err != nil {
				return nil, err
			}
		}
	}
	return contents.Bytes(), nil
}

func importCodexTranscript(messages []Message, cwd, title string, created time.Time) (Conversation, error) {
	id, err := importID()
	if err != nil {
		return Conversation{}, err
	}
	sessionsRoot := codexSessionsRoot()
	filenameTime := created.Format("2006-01-02T15-04-05")
	path := filepath.Join(sessionsRoot, created.Format("2006"), created.Format("01"), created.Format("02"), "rollout-"+filenameTime+"-"+id+".jsonl")
	contents, err := codexTranscriptBytes(messages, cwd, id, created)
	if err != nil {
		return Conversation{}, err
	}
	if err := writeNewFile(path, contents, 0o600); err != nil {
		return Conversation{}, err
	}
	return Conversation{ID: id, Harness: activity.Codex, Path: cwd, Title: title, UpdatedAt: created, MessageCount: len(messages), Location: path, Source: "imported codex rollout"}, nil
}

var hermesResumeID = regexp.MustCompile(`--resume\s+([A-Za-z0-9_-]+)`)
var hermesImportedID = regexp.MustCompile(`(?i)imported session\s*:?\s*([A-Za-z0-9_-]+)`)

func importHermesTranscript(messages []Message, cwd, title string, created time.Time) (Conversation, error) {
	program := "hermes"
	if _, err := exec.LookPath(program); err != nil {
		program = "hermes-agent"
		if _, err := exec.LookPath(program); err != nil {
			return Conversation{}, errors.New("hermes command not found in PATH")
		}
	}
	id, err := importID()
	if err != nil {
		return Conversation{}, err
	}
	contents, err := codexTranscriptBytes(messages, cwd, id, created)
	if err != nil {
		return Conversation{}, err
	}
	importsDir, err := HandoffDir()
	if err != nil {
		return Conversation{}, err
	}
	file, err := os.CreateTemp(importsDir, "hermes-import-*.jsonl")
	if err != nil {
		return Conversation{}, err
	}
	path := file.Name()
	if _, err := file.Write(contents); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return Conversation{}, err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return Conversation{}, err
	}
	defer os.Remove(path)

	command := exec.Command(program, "sessions", "import", "--from", "codex", path)
	command.Dir = cwd
	output, err := command.CombinedOutput()
	if err != nil {
		return Conversation{}, fmt.Errorf("Hermes could not import the conversation: %s", strings.TrimSpace(string(output)))
	}
	text := string(output)
	if match := hermesResumeID.FindStringSubmatch(text); len(match) > 1 {
		id = match[1]
	} else if match := hermesImportedID.FindStringSubmatch(text); len(match) > 1 {
		id = match[1]
	} else {
		return Conversation{}, fmt.Errorf("Hermes imported the session but did not report its ID: %s", strings.TrimSpace(text))
	}
	return Conversation{ID: id, Harness: activity.Hermes, Path: cwd, Title: title, UpdatedAt: created, MessageCount: len(messages), Source: "imported hermes session"}, nil
}

type openCodeSessionExport struct {
	Info     map[string]any          `json:"info"`
	Messages []openCodeMessageExport `json:"messages"`
}

type openCodeMessageExport struct {
	Info  map[string]any   `json:"info"`
	Parts []map[string]any `json:"parts"`
}

type openCodeV2SessionExport struct {
	Info     map[string]any   `json:"info"`
	Messages []map[string]any `json:"messages"`
}

type openCodeImportFormat int

const (
	openCodeImportFormatLegacy openCodeImportFormat = iota
	openCodeImportFormatV2
)

type openCodeImportSupport struct {
	format     openCodeImportFormat
	standalone bool
}

var (
	openCodeSessionImportUsage = regexp.MustCompile(`(?m)^\s*(?:opencode\s+)?session\s+import(?:\s+\[[^\]]*\])*\s+<file>(?:\s|$)`)
	openCodeLegacyImportUsage  = regexp.MustCompile(`(?m)^\s*(?:opencode\s+)?import(?:\s+\[[^\]]*\])*\s+<file>(?:\s|$)`)
)

func importOpenCodeTranscript(messages []Message, cwd, title string, created time.Time) (Conversation, error) {
	program, err := exec.LookPath("opencode")
	if err != nil {
		return Conversation{}, errors.New("opencode command not found in PATH")
	}
	support, err := openCodeImportSupportFor(program)
	if err != nil {
		return Conversation{}, err
	}
	id, err := importID()
	if err != nil {
		return Conversation{}, err
	}
	version := "unknown"
	if output, err := exec.Command(program, "--version").CombinedOutput(); err == nil {
		version = strings.TrimSpace(string(output))
	}
	sessionID := "ses_" + strings.ReplaceAll(id, "-", "")
	var data any
	switch support.format {
	case openCodeImportFormatV2:
		data, err = buildOpenCodeV2Export(sessionID, messages, cwd, title, created)
	default:
		data, err = buildOpenCodeLegacyExport(sessionID, messages, cwd, title, version, created)
	}
	if err != nil {
		return Conversation{}, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return Conversation{}, err
	}
	importsDir, err := HandoffDir()
	if err != nil {
		return Conversation{}, err
	}
	file, err := os.CreateTemp(importsDir, "opencode-import-*.json")
	if err != nil {
		return Conversation{}, err
	}
	path := file.Name()
	if _, err := file.Write(encoded); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return Conversation{}, err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return Conversation{}, err
	}
	defer os.Remove(path)

	args := support.args(path, cwd)
	command := exec.Command(program, args...)
	command.Dir = cwd
	output, err := command.CombinedOutput()
	if err != nil {
		return Conversation{}, fmt.Errorf("OpenCode could not import the conversation: %s", strings.TrimSpace(string(output)))
	}
	importedID := sessionID
	if match := regexp.MustCompile(`(?m)^Imported session:\s*(\S+)`).FindSubmatch(output); len(match) > 1 {
		importedID = string(match[1])
	}
	return Conversation{ID: importedID, Harness: activity.OpenCode, Path: cwd, Title: title, UpdatedAt: created, MessageCount: len(messages), Source: "imported OpenCode session"}, nil
}

func openCodeImportSupportFor(program string) (openCodeImportSupport, error) {
	if help, err := exec.Command(program, "session", "import", "--help").CombinedOutput(); err == nil {
		if support, ok := parseOpenCodeSessionImportHelp(string(help)); ok {
			return support, nil
		}
	}
	if help, _ := exec.Command(program, "--help").CombinedOutput(); openCodeLegacyImportUsage.Match(help) {
		return openCodeImportSupport{format: openCodeImportFormatLegacy}, nil
	}
	if help, err := exec.Command(program, "import", "--help").CombinedOutput(); err == nil && strings.Contains(string(help), "<file>") {
		return openCodeImportSupport{format: openCodeImportFormatLegacy}, nil
	}
	return openCodeImportSupport{}, errors.New("installed OpenCode version has no session import command")
}

func parseOpenCodeSessionImportHelp(help string) (openCodeImportSupport, bool) {
	if !openCodeSessionImportUsage.MatchString(help) {
		return openCodeImportSupport{}, false
	}
	return openCodeImportSupport{
		format:     openCodeImportFormatV2,
		standalone: strings.Contains(help, "--standalone"),
	}, true
}

func (support openCodeImportSupport) args(path, cwd string) []string {
	if support.format == openCodeImportFormatV2 {
		args := []string{"session", "import"}
		if support.standalone {
			args = append(args, "--standalone")
		}
		return append(args, "--directory", cwd, path)
	}
	return []string{"import", path}
}

func openCodeZeroTokens() map[string]any {
	return map[string]any{
		"input": 0, "output": 0, "reasoning": 0,
		"cache": map[string]int{"read": 0, "write": 0},
	}
}

func openCodeImportedMessageID(index int) (string, error) {
	messageID, err := importID()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("msg_%08x_%s", index, strings.ReplaceAll(messageID, "-", "")), nil
}

func openCodeMessageTime(message Message, fallback time.Time) time.Time {
	stamp := message.At.UTC()
	if message.At.IsZero() {
		stamp = fallback
	}
	return stamp
}

func buildOpenCodeLegacyExport(sessionID string, messages []Message, cwd, title, version string, created time.Time) (openCodeSessionExport, error) {
	createdMS := created.UnixMilli()
	data := openCodeSessionExport{
		Info: map[string]any{
			"id":   sessionID,
			"slug": slugify(title), "projectID": "prj_sheep", "directory": cwd,
			"title": title, "version": version,
			"cost":   0,
			"tokens": openCodeZeroTokens(),
			"time":   map[string]any{"created": createdMS, "updated": createdMS},
		},
	}
	previousMessageID := ""
	usedParts := map[string]bool{}
	for index, message := range messages {
		messageID, err := openCodeImportedMessageID(index)
		if err != nil {
			return openCodeSessionExport{}, err
		}
		createdAt := openCodeMessageTime(message, created).UnixMilli()
		info := map[string]any{
			"id": messageID, "sessionID": sessionID, "role": message.Role,
			"time": map[string]any{"created": createdAt},
		}
		if message.Role == "user" {
			info["agent"] = "build"
			info["model"] = map[string]string{"providerID": "unknown", "modelID": "unknown"}
		} else {
			info["parentID"] = previousMessageID
			info["modelID"] = "unknown"
			info["providerID"] = "unknown"
			info["mode"] = "build"
			info["agent"] = "build"
			info["path"] = map[string]string{"cwd": cwd, "root": cwd}
			info["cost"] = 0
			info["tokens"] = openCodeZeroTokens()
		}
		partID, err := importID()
		if err != nil {
			return openCodeSessionExport{}, err
		}
		partID = "prt_" + strings.ReplaceAll(partID, "-", "")
		if usedParts[partID] {
			return openCodeSessionExport{}, errors.New("could not generate a unique OpenCode text part ID")
		}
		usedParts[partID] = true
		data.Messages = append(data.Messages, openCodeMessageExport{
			Info: info,
			Parts: []map[string]any{{
				"id": partID, "sessionID": sessionID, "messageID": messageID,
				"type": "text", "text": message.Content,
			}},
		})
		previousMessageID = messageID
	}
	return data, nil
}

func buildOpenCodeV2Export(sessionID string, messages []Message, cwd, title string, created time.Time) (openCodeV2SessionExport, error) {
	createdMS := created.UnixMilli()
	data := openCodeV2SessionExport{
		Info: map[string]any{
			"id":        sessionID,
			"projectID": "prj_sheep",
			"cost":      0,
			"tokens":    openCodeZeroTokens(),
			"outcome":   "succeeded",
			"time":      map[string]any{"created": createdMS, "updated": createdMS},
			"title":     title,
			"location":  map[string]any{"directory": cwd},
		},
	}
	for index, message := range messages {
		messageID, err := openCodeImportedMessageID(index)
		if err != nil {
			return openCodeV2SessionExport{}, err
		}
		createdAt := openCodeMessageTime(message, created).UnixMilli()
		entry := map[string]any{
			"id":   messageID,
			"type": message.Role,
			"time": map[string]any{"created": createdAt},
		}
		if message.Role == "user" {
			entry["text"] = message.Content
			entry["files"] = []any{}
			entry["agents"] = []any{}
		} else {
			entry["time"] = map[string]any{"created": createdAt, "completed": createdAt}
			entry["agent"] = "build"
			entry["model"] = map[string]any{"id": "unknown", "providerID": "unknown"}
			entry["content"] = []map[string]any{{"type": "text", "text": message.Content}}
			entry["finish"] = "stop"
			entry["rawFinish"] = "stop"
			entry["cost"] = 0
			entry["tokens"] = openCodeZeroTokens()
		}
		data.Messages = append(data.Messages, entry)
	}
	return data, nil
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	lastDash := false
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			builder.WriteRune(char)
			lastDash = false
			continue
		}
		if !lastDash && builder.Len() > 0 {
			builder.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(builder.String(), "-")
}
