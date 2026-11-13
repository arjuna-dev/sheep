package conversations

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
)

// NativeRecord is one source record from a harness conversation. Raw keeps
// fields that the portable transcript projection does not understand.
type NativeRecord struct {
	Index int             `json:"index"`
	Kind  string          `json:"kind,omitempty"`
	At    *time.Time      `json:"at,omitempty"`
	Raw   json.RawMessage `json:"raw"`
}

// NativeSessionPage is a bounded, read-only view of records available from a
// harness store. Cursors are opaque to callers and are local to a session.
type NativeSessionPage struct {
	Harness   activity.Harness `json:"harness"`
	SessionID string           `json:"sessionId"`
	Format    string           `json:"format"`
	Cursor    string           `json:"cursor,omitempty"`
	Next      string           `json:"nextCursor,omitempty"`
	Complete  bool             `json:"complete"`
	Records   []NativeRecord   `json:"records"`
	Summary   json.RawMessage  `json:"summary,omitempty"`
	Note      string           `json:"note,omitempty"`
}

const (
	defaultNativePageSize = 100
	maxNativePageSize     = 500
	maxNativeRecordBytes  = 32 * 1024 * 1024
)

// Find resolves a public harness/session identity to a local conversation
// record. Callers never supply a source path to the native reader.
func (r *Registry) Find(harness, id string) (Conversation, error) {
	if r == nil {
		return Conversation{}, errors.New("conversation registry is unavailable")
	}
	selectedHarness, err := activity.NormalizeHarness(harness)
	if err != nil {
		return Conversation{}, err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return Conversation{}, errors.New("conversation id is required")
	}
	key := string(selectedHarness) + ":" + id
	r.indexMu.RLock()
	cached, found := r.index[key]
	indexed := r.indexed
	r.indexMu.RUnlock()
	if indexed {
		if found {
			return cached, nil
		}
		return Conversation{}, fmt.Errorf("conversation %s was not found in the latest inventory", key)
	}
	conversations, listErr := r.List()
	for _, conversation := range conversations {
		if conversation.Harness == selectedHarness && conversation.ID == id {
			return conversation, nil
		}
	}
	if listErr != nil {
		return Conversation{}, fmt.Errorf("conversation not found (%s): %w", selectedHarness, listErr)
	}
	return Conversation{}, fmt.Errorf("conversation %s:%s was not found", selectedHarness, id)
}

// ReadNative returns records from the selected session without changing its
// source file or database. The existing Load method remains the compact text
// projection used by Sheep's cross-harness checkout flow.
func (r *Registry) ReadNative(harness, id, cursor string, limit int) (NativeSessionPage, error) {
	conversation, err := r.Find(harness, id)
	if err != nil {
		return NativeSessionPage{}, err
	}
	if limit <= 0 {
		limit = defaultNativePageSize
	}
	if limit > maxNativePageSize {
		limit = maxNativePageSize
	}
	position, err := parseCursor(cursor)
	if err != nil {
		return NativeSessionPage{}, err
	}
	return r.readNativePage(conversation, position, limit)
}

func (r *Registry) readNativePage(conversation Conversation, position, limit int) (NativeSessionPage, error) {
	reader, ok := r.ReaderFor(conversation.Harness)
	if !ok {
		return NativeSessionPage{}, fmt.Errorf("no conversation reader for harness %s", conversation.Harness)
	}
	switch reader.(type) {
	case *codexReader:
		return readJSONLLines(conversation, "codex rollout JSONL", position, limit)
	case *claudeReader:
		return readJSONLLines(conversation, "Claude session JSONL", position, limit)
	case *piReader:
		return readJSONLLines(conversation, "Pi session JSONL", position, limit)
	case *hermesReader:
		return readHermesRecords(conversation, position, limit)
	case *openCodeReader:
		return readOpenCodeRecords(conversation, position, limit)
	case *antigravityReader:
		return readAntigravityRecords(conversation, position, limit)
	default:
		return NativeSessionPage{}, fmt.Errorf("native record reads are not available for %s", conversation.Harness)
	}
}

func parseCursor(cursor string) (int, error) {
	if strings.TrimSpace(cursor) == "" {
		return 0, nil
	}
	position, err := strconv.Atoi(cursor)
	if err != nil || position < 0 {
		return 0, errors.New("invalid native-record cursor")
	}
	return position, nil
}

func readJSONLLines(conversation Conversation, format string, position, limit int) (NativeSessionPage, error) {
	page := NativeSessionPage{
		Harness: conversation.Harness, SessionID: conversation.ID,
		Format: format, Cursor: strconv.Itoa(position), Records: []NativeRecord{},
	}
	file, err := os.Open(conversation.Location)
	if err != nil {
		return page, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), maxNativeRecordBytes)
	index := 0
	hasMore := false
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) > 0 && index >= position && len(page.Records) >= limit {
			hasMore = true
			break
		}
		if index >= position && len(line) > 0 {
			record := nativeJSONLRecord(line, index)
			page.Records = append(page.Records, record)
		}
		index++
	}
	if err := scanner.Err(); err != nil {
		return page, err
	}
	// A full page may have stopped before EOF. Check whether more records exist
	// without retaining them; the next request resumes at the physical line.
	page.Complete = !hasMore
	if hasMore {
		page.Next = strconv.Itoa(index)
	}
	if page.Complete {
		page.Next = ""
	}
	return page, nil
}

func readHermesRecords(conversation Conversation, position, limit int) (NativeSessionPage, error) {
	page := NativeSessionPage{
		Harness: conversation.Harness, SessionID: conversation.ID,
		Format: "Hermes session JSON", Cursor: strconv.Itoa(position), Records: []NativeRecord{},
	}
	file, err := os.Open(conversation.Location)
	if err != nil {
		return page, err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return page, errors.New("invalid Hermes session JSON")
	}
	metadata := map[string]json.RawMessage{}
	messageIndex := 0
	messageLimit := limit
	if position == 0 {
		messageLimit--
	}
	if messageLimit < 0 {
		messageLimit = 0
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return page, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return page, errors.New("invalid Hermes session field")
		}
		if key != "messages" {
			var raw json.RawMessage
			if err := decoder.Decode(&raw); err != nil {
				return page, err
			}
			metadata[key] = raw
			continue
		}
		arrayToken, err := decoder.Token()
		if err != nil || arrayToken != json.Delim('[') {
			return page, errors.New("invalid Hermes messages array")
		}
		for decoder.More() {
			var raw json.RawMessage
			if err := decoder.Decode(&raw); err != nil {
				return page, err
			}
			index := messageIndex + 1 // record zero is the session header.
			if index >= position && len(page.Records) < messageLimit {
				page.Records = append(page.Records, NativeRecord{Index: index, Kind: "message", Raw: raw})
			}
			messageIndex++
		}
		if _, err := decoder.Token(); err != nil {
			return page, err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return page, err
	}
	metadataRaw, err := json.Marshal(metadata)
	if err != nil {
		return page, err
	}
	if position == 0 {
		page.Records = append([]NativeRecord{{Index: 0, Kind: "session", Raw: metadataRaw}}, page.Records...)
	}
	page.Complete = position+len(page.Records) >= messageIndex+1
	if !page.Complete {
		page.Next = strconv.Itoa(position + len(page.Records))
	}
	return page, nil
}

func readOpenCodeRecords(conversation Conversation, position, limit int) (NativeSessionPage, error) {
	page := NativeSessionPage{
		Harness: conversation.Harness, SessionID: conversation.ID,
		Format: "OpenCode SQLite session_message rows", Cursor: strconv.Itoa(position), Records: []NativeRecord{},
	}
	rows, err := sqliteQuery(conversation.Location,
		"SELECT seq, type, hex(CAST(data AS BLOB)), COALESCE(time_created, 0) FROM session_message WHERE session_id='"+
			escapeSQLiteLiteral(conversation.ID)+"' ORDER BY seq ASC LIMIT "+strconv.Itoa(limit)+" OFFSET "+strconv.Itoa(position))
	if err != nil {
		return page, err
	}
	for _, row := range rows {
		if len(row) < 4 {
			continue
		}
		data, decodeErr := hex.DecodeString(row[2])
		if decodeErr != nil {
			continue
		}
		var payload json.RawMessage
		if json.Valid(data) {
			payload = data
		} else {
			payload, _ = json.Marshal(string(data))
		}
		stamp := parseEpoch(row[3])
		var at *time.Time
		if !stamp.IsZero() {
			at = &stamp
		}
		raw, marshalErr := json.Marshal(struct {
			Sequence int             `json:"sequence"`
			Type     string          `json:"type"`
			At       *time.Time      `json:"at,omitempty"`
			Data     json.RawMessage `json:"data"`
		}{Sequence: atoi(row[0]), Type: row[1], At: at, Data: payload})
		if marshalErr != nil {
			return page, marshalErr
		}
		page.Records = append(page.Records, NativeRecord{Index: atoi(row[0]), Kind: row[1], At: at, Raw: raw})
	}
	page.Complete = len(rows) < limit
	if !page.Complete {
		page.Next = strconv.Itoa(position + len(page.Records))
	}
	return page, nil
}

func readAntigravityRecords(conversation Conversation, position, limit int) (NativeSessionPage, error) {
	page := NativeSessionPage{
		Harness: conversation.Harness, SessionID: conversation.ID,
		Format: "Antigravity conversation SQLite/protobuf records", Cursor: strconv.Itoa(position), Records: []NativeRecord{},
	}
	if !safeSessionFilename(conversation.ID) {
		return page, errors.New("invalid Antigravity conversation id")
	}
	query := "SELECT json_object('conversationId', conversation_id, 'title', title, 'preview', preview, 'stepCount', step_count, 'lastModifiedTime', last_modified_time, 'workspaceUris', workspace_uris) FROM conversation_summaries WHERE conversation_id='" + escapeSQLiteLiteral(conversation.ID) + "' LIMIT 1"
	rows, err := sqliteQuery(conversation.Location, query)
	if err == nil && len(rows) > 0 && len(rows[0]) > 0 && json.Valid([]byte(rows[0][0])) {
		page.Summary = json.RawMessage(rows[0][0])
	}
	conversationDB := filepath.Join(filepath.Dir(conversation.Location), "conversations", conversation.ID+".db")
	if _, err := os.Stat(conversationDB); err != nil {
		page.Note = "Antigravity exposes a summary preview here; no per-conversation database was found."
		page.Complete = true
		return page, nil
	}
	page.Records, page.Next, page.Complete, err = readSQLiteTableRecords(conversationDB, position, limit)
	if err != nil {
		page.Note = "The per-conversation store could not be read with the available SQLite reader."
		page.Complete = true
		return page, nil
	}
	if len(page.Records) == 0 && page.Summary != nil {
		page.Note = "The summary is available; the per-conversation database has no readable rows."
	}
	return page, nil
}

func readSQLiteTableRecords(database string, position, limit int) ([]NativeRecord, string, bool, error) {
	tables, err := sqliteQuery(database, "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		return nil, "", false, err
	}
	remaining := position
	records := []NativeRecord{}
	nextIndex := position
	for _, tableRow := range tables {
		if len(tableRow) == 0 {
			continue
		}
		table := tableRow[0]
		quotedTable := quoteSQLiteIdentifier(table)
		countRows, countErr := sqliteQuery(database, "SELECT COUNT(*) FROM "+quotedTable)
		if countErr != nil || len(countRows) == 0 || len(countRows[0]) == 0 {
			continue
		}
		count := atoi(countRows[0][0])
		if remaining >= count {
			remaining -= count
			continue
		}
		columns, columnErr := sqliteQuery(database, "PRAGMA table_info("+quotedTable+")")
		if columnErr != nil {
			continue
		}
		pairs := make([]string, 0, len(columns)*2)
		for _, column := range columns {
			if len(column) < 2 {
				continue
			}
			name := column[1]
			quotedColumn := quoteSQLiteIdentifier(name)
			pairs = append(pairs, "'"+escapeSQLiteLiteral(name)+"'", "CASE WHEN typeof("+quotedColumn+")='blob' THEN '__SHEEP_HEX__'||hex("+quotedColumn+") ELSE "+quotedColumn+" END")
		}
		if len(pairs) == 0 {
			continue
		}
		query := "SELECT json_object('table', '" + escapeSQLiteLiteral(table) + "', 'rowid', rowid, 'values', json_object(" + strings.Join(pairs, ",") + ")) FROM " + quotedTable + " ORDER BY rowid LIMIT " + strconv.Itoa(limit-len(records)) + " OFFSET " + strconv.Itoa(remaining)
		rows, queryErr := sqliteQuery(database, query)
		if queryErr != nil {
			// Some private harness tables may be WITHOUT ROWID. A table scan is
			// still read-only; SQLite's primary-key order is used in that case.
			query = "SELECT json_object('table', '" + escapeSQLiteLiteral(table) + "', 'values', json_object(" + strings.Join(pairs, ",") + ")) FROM " + quotedTable + " LIMIT " + strconv.Itoa(limit-len(records)) + " OFFSET " + strconv.Itoa(remaining)
			rows, queryErr = sqliteQuery(database, query)
		}
		if queryErr != nil {
			return records, "", false, queryErr
		}
		for _, row := range rows {
			if len(row) == 0 || !json.Valid([]byte(row[0])) {
				continue
			}
			raw, transformErr := replaceSQLiteBlobMarkers(json.RawMessage(row[0]))
			if transformErr != nil {
				return records, "", false, transformErr
			}
			records = append(records, NativeRecord{Index: nextIndex, Kind: table, Raw: raw})
			nextIndex++
			if len(records) >= limit {
				break
			}
		}
		remaining = 0
		if len(records) >= limit {
			break
		}
	}
	if len(records) < limit {
		return records, "", true, nil
	}
	return records, strconv.Itoa(position + len(records)), false, nil
}

func replaceSQLiteBlobMarkers(raw json.RawMessage) (json.RawMessage, error) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	var visit func(any) any
	visit = func(item any) any {
		switch typed := item.(type) {
		case string:
			if strings.HasPrefix(typed, "__SHEEP_HEX__") {
				return map[string]string{"encoding": "hex", "data": strings.TrimPrefix(typed, "__SHEEP_HEX__")}
			}
			return typed
		case []any:
			for index := range typed {
				typed[index] = visit(typed[index])
			}
			return typed
		case map[string]any:
			for key, entry := range typed {
				typed[key] = visit(entry)
			}
			return typed
		default:
			return item
		}
	}
	return json.Marshal(visit(value))
}

func safeSessionFilename(value string) bool {
	return value != "" && filepath.Base(value) == value && !strings.ContainsAny(value, `/\\`)
}

func quoteSQLiteIdentifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}

func atoi(value string) int {
	result, _ := strconv.Atoi(strings.TrimSpace(value))
	return result
}

func nativeJSONLRecord(line []byte, index int) NativeRecord {
	record := NativeRecord{Index: index}
	if json.Valid(line) {
		record.Raw = append(json.RawMessage(nil), line...)
	} else {
		record.Kind = "invalid-json-line"
		record.Raw, _ = json.Marshal(string(line))
	}
	var shape struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Message   struct {
			Role string `json:"role"`
		} `json:"message"`
		Payload struct {
			Type string `json:"type"`
			Role string `json:"role"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &shape) == nil {
		record.Kind = firstNonEmptyString(shape.Type, shape.Payload.Type, shape.Message.Role, shape.Payload.Role)
		if timestamp, ok := parseTimestamp(shape.Timestamp); ok {
			record.At = &timestamp
		}
	}
	return record
}

// VisitNativeRecords streams JSONL sessions once. Callers that already listed
// conversations avoid repeated discovery and rescanning every preceding page.
// The paged ReadNative protocol remains unchanged for other clients.
func (r *Registry) VisitNativeRecords(conversation Conversation, visit func(NativeRecord) error) error {
	reader, ok := r.ReaderFor(conversation.Harness)
	if !ok {
		return fmt.Errorf("no conversation reader for harness %s", conversation.Harness)
	}
	switch reader.(type) {
	case *codexReader, *claudeReader, *piReader:
		file, err := os.Open(conversation.Location)
		if err != nil {
			return err
		}
		defer file.Close()
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64*1024), maxNativeRecordBytes)
		for index := 0; scanner.Scan(); index++ {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 {
				continue
			}
			if err := visit(nativeJSONLRecord(line, index)); err != nil {
				return err
			}
		}
		return scanner.Err()
	default:
		position := 0
		for {
			page, err := r.readNativePage(conversation, position, maxNativePageSize)
			if err != nil {
				return err
			}
			for _, record := range page.Records {
				if err := visit(record); err != nil {
					return err
				}
			}
			if page.Complete || page.Next == "" {
				return nil
			}
			next, err := parseCursor(page.Next)
			if err != nil {
				return err
			}
			if next <= position {
				return errors.New("native-record cursor did not advance")
			}
			position = next
		}
	}
}
