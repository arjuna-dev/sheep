package bridge

import (
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/arjuna-dev/sheep/internal/conversations"
	"github.com/arjuna-dev/sheep/internal/projects"
)

type tokenUsage struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
}

func (usage tokenUsage) total() int64 {
	return usage.Input + usage.Output
}

type usageEvent struct {
	Harness string
	Model   string
	Project string
	Chat    string
	ChatKey string
	At      time.Time
	Usage   tokenUsage
}

type usageGroup struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	tokenUsage
}

type dailyUsage struct {
	Date string `json:"date"`
	tokenUsage
}

type dailyModelUsage struct {
	Date  string `json:"date"`
	Model string `json:"model"`
	tokenUsage
}

type usageBreakdown struct {
	Totals         tokenUsage        `json:"totals"`
	ByHarness      []usageGroup      `json:"byHarness"`
	ByModel        []usageGroup      `json:"byModel"`
	ByHarnessModel []usageGroup      `json:"byHarnessModel"`
	TopChats       []usageGroup      `json:"topChats"`
	TopProjects    []usageGroup      `json:"topProjects"`
	Daily          []dailyUsage      `json:"daily"`
	ByModelDaily   []dailyModelUsage `json:"byModelDaily"`
}

type usageReport struct {
	GeneratedAt      time.Time      `json:"generatedAt"`
	Available        bool           `json:"available"`
	SessionsWithData int            `json:"sessionsWithData"`
	SevenDays        usageBreakdown `json:"sevenDays"`
	ThirtyDays       usageBreakdown `json:"thirtyDays"`
}

type usageCacheEntry struct {
	size       int64
	modifiedNS int64
	events     []usageEvent
}

type usageCache struct {
	entries map[string]usageCacheEntry
}

func newUsageCache() *usageCache {
	return &usageCache{entries: map[string]usageCacheEntry{}}
}

func (cache *usageCache) report(registry *conversations.Registry, projectsList []projects.Project, now time.Time) (usageReport, error) {
	items, listErr := registry.List()
	events := make([]usageEvent, 0)
	current := make(map[string]bool, len(items))
	sessionsWithData := 0
	for _, conversation := range items {
		key := conversation.Key()
		current[key] = true
		info, err := os.Stat(conversation.Location)
		if err != nil {
			continue
		}
		entry, ok := cache.entries[key]
		if !ok || entry.size != info.Size() || entry.modifiedNS != info.ModTime().UnixNano() {
			entry = usageCacheEntry{size: info.Size(), modifiedNS: info.ModTime().UnixNano()}
			codex := codexUsageState{}
			readErr := registry.VisitNativeRecords(conversation, func(record conversations.NativeRecord) error {
				var records []parsedRecordUsage
				if conversation.Harness == "codex" {
					records = codex.parse(record.Raw, record.At)
				} else {
					records = tokenUsageFromRecord(record.Raw, record.At)
				}
				for _, recordUsage := range records {
					at := recordUsage.at
					if at.IsZero() {
						at = conversation.UpdatedAt
					}
					entry.events = append(entry.events, usageEvent{
						Harness: string(conversation.Harness),
						Model:   firstNonEmpty(recordUsage.model, "unknown"),
						Project: firstNonEmpty(projectForPath(projectsList, conversation.Path), conversation.Path, "unassigned"),
						Chat:    firstNonEmpty(conversation.Title, "(untitled)"),
						ChatKey: key, At: at, Usage: recordUsage.usage,
					})
				}
				return nil
			})
			if readErr != nil {
				continue
			}
			cache.entries[key] = entry
		}
		if len(entry.events) > 0 {
			sessionsWithData++
			events = append(events, entry.events...)
		}
	}
	for key := range cache.entries {
		if !current[key] {
			delete(cache.entries, key)
		}
	}
	return usageReport{
		GeneratedAt:      now,
		Available:        len(events) > 0,
		SessionsWithData: sessionsWithData,
		SevenDays:        summarizeUsage(events, now.Add(-7*24*time.Hour), now, 7),
		ThirtyDays:       summarizeUsage(events, now.Add(-30*24*time.Hour), now, 30),
	}, listErr
}

type parsedRecordUsage struct {
	model string
	at    time.Time
	usage tokenUsage
}

// Codex writes response deltas, legacy token_count events, and cumulative
// snapshots. Use the native response stream once present, keeping any older
// legacy prefix. The same response must not be counted through both streams.
type codexUsageState struct {
	model      string
	native     bool
	responses  map[string]bool
	lastTotals tokenUsage
	haveTotals bool
	lastDelta  tokenUsage
	lastAt     time.Time
}

func (state *codexUsageState) parse(raw json.RawMessage, recordAt *time.Time) []parsedRecordUsage {
	var record struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Payload   struct {
			Type       string         `json:"type"`
			Model      string         `json:"model"`
			ResponseID string         `json:"response_id"`
			Usage      map[string]any `json:"usage"`
			Info       struct {
				Last  map[string]any `json:"last_token_usage"`
				Total map[string]any `json:"total_token_usage"`
			} `json:"info"`
		} `json:"payload"`
	}
	if json.Unmarshal(raw, &record) != nil {
		return nil
	}
	if record.Type == "turn_context" {
		state.model = record.Payload.Model
		return nil
	}
	at, _ := time.Parse(time.RFC3339Nano, record.Timestamp)
	if recordAt != nil {
		at = *recordAt
	}
	var usage tokenUsage
	var ok bool
	if record.Type == "token_usage_record" {
		usage, ok = tokenUsageFromObject(record.Payload.Usage)
		if !ok {
			return nil
		}
		if state.responses == nil {
			state.responses = map[string]bool{}
		}
		id := record.Payload.ResponseID
		if id != "" {
			if state.responses[id] {
				return nil
			}
			state.responses[id] = true
		}
		duplicateLegacy := !state.native && usage == state.lastDelta && !at.IsZero() && !state.lastAt.IsZero() && at.Sub(state.lastAt).Abs() <= 10*time.Second
		state.native = true
		if duplicateLegacy {
			return nil
		}
	} else if record.Type == "event_msg" && record.Payload.Type == "token_count" && !state.native {
		totals, haveTotals := tokenUsageFromObject(record.Payload.Info.Total)
		if haveTotals && state.haveTotals && totals == state.lastTotals {
			return nil
		}
		state.lastTotals, state.haveTotals = totals, haveTotals
		usage, ok = tokenUsageFromObject(record.Payload.Info.Last)
		if !ok {
			return nil
		}
	} else {
		return nil
	}
	state.lastDelta, state.lastAt = usage, at
	return []parsedRecordUsage{{model: state.model, at: at, usage: usage}}
}

func tokenUsageFromRecord(raw json.RawMessage, recordAt *time.Time) []parsedRecordUsage {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return nil
	}
	at := time.Time{}
	if recordAt != nil {
		at = *recordAt
	}
	var out []parsedRecordUsage
	inspectUsage(value, "", at, false, &out)
	return out
}

func inspectUsage(value any, model string, at time.Time, inUsage bool, out *[]parsedRecordUsage) {
	object, ok := value.(map[string]any)
	if !ok {
		if children, ok := value.([]any); ok {
			for _, child := range children {
				inspectUsage(child, model, at, inUsage, out)
			}
		}
		return
	}
	if candidate := firstString(object, "model", "model_name", "modelName", "model_id", "modelId"); candidate != "" {
		model = candidate
	}
	if at.IsZero() {
		at = firstTime(object, "timestamp", "created_at", "createdAt", "time")
	}
	if last, ok := object["last_token_usage"]; ok {
		inspectUsage(last, model, at, true, out)
		return
	}
	if last, ok := object["lastTokenUsage"]; ok {
		inspectUsage(last, model, at, true, out)
		return
	}
	if inUsage {
		if usage, ok := tokenUsageFromObject(object); ok {
			*out = append(*out, parsedRecordUsage{model: model, at: at, usage: usage})
			return
		}
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		child := object[key]
		normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
		childIsUsage := inUsage || strings.Contains(normalized, "usage") || normalized == "tokens" || normalized == "tokeninfo"
		inspectUsage(child, model, at, childIsUsage, out)
	}
}

func tokenUsageFromObject(object map[string]any) (tokenUsage, bool) {
	usage := tokenUsage{
		Input:      firstNumber(object, "input_tokens", "inputTokens", "input", "prompt_tokens", "promptTokens"),
		Output:     firstNumber(object, "output_tokens", "outputTokens", "output", "completion_tokens", "completionTokens"),
		CacheRead:  firstNumber(object, "cache_read_input_tokens", "cacheReadInputTokens", "cache_read", "cacheRead", "cached_input_tokens", "cachedInputTokens"),
		CacheWrite: firstNumber(object, "cache_creation_input_tokens", "cacheCreationInputTokens", "cache_write_input_tokens", "cache_write", "cacheWrite"),
	}
	return usage, usage.Input != 0 || usage.Output != 0 || usage.CacheRead != 0 || usage.CacheWrite != 0
}

func firstNumber(object map[string]any, keys ...string) int64 {
	for _, key := range keys {
		value, ok := object[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case float64:
			if typed > 0 {
				return int64(typed)
			}
		case json.Number:
			parsed, _ := typed.Int64()
			if parsed > 0 {
				return parsed
			}
		case string:
			parsed, _ := strconv.ParseInt(typed, 10, 64)
			if parsed > 0 {
				return parsed
			}
		}
	}
	return 0
}

func firstString(object map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := object[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func firstTime(object map[string]any, keys ...string) time.Time {
	for _, key := range keys {
		value, ok := object[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case string:
			for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999 -0700 MST", "2006-01-02T15:04:05.999Z07:00"} {
				if parsed, err := time.Parse(layout, typed); err == nil {
					return parsed
				}
			}
		case float64:
			if typed > 1e12 {
				return time.UnixMilli(int64(typed)).UTC()
			}
			if typed > 1e9 {
				return time.Unix(int64(typed), 0).UTC()
			}
		}
	}
	return time.Time{}
}

func summarizeUsage(events []usageEvent, start, end time.Time, days int) usageBreakdown {
	breakdown := usageBreakdown{}
	byHarness, byModel, byHarnessModel, byChat, byProject := map[string]tokenUsage{}, map[string]tokenUsage{}, map[string]tokenUsage{}, map[string]tokenUsage{}, map[string]tokenUsage{}
	daily := map[string]tokenUsage{}
	dailyByModel := map[string]tokenUsage{}
	for _, event := range events {
		if event.At.Before(start) || event.At.After(end) {
			continue
		}
		breakdown.Totals.add(event.Usage)
		byHarness[event.Harness] = addUsage(byHarness[event.Harness], event.Usage)
		byModel[event.Model] = addUsage(byModel[event.Model], event.Usage)
		harnessModel := event.Harness + " / " + event.Model
		byHarnessModel[harnessModel] = addUsage(byHarnessModel[harnessModel], event.Usage)
		byChat[event.ChatKey+"\n"+event.Chat] = addUsage(byChat[event.ChatKey+"\n"+event.Chat], event.Usage)
		byProject[event.Project] = addUsage(byProject[event.Project], event.Usage)
		date := event.At.Local().Format("2006-01-02")
		daily[date] = addUsage(daily[date], event.Usage)
		dailyByModel[date+"\n"+event.Model] = addUsage(dailyByModel[date+"\n"+event.Model], event.Usage)
	}
	breakdown.ByHarness = groups(byHarness, 0)
	breakdown.ByModel = groups(byModel, 0)
	breakdown.ByHarnessModel = groups(byHarnessModel, 0)
	breakdown.TopChats = groups(byChat, 10)
	breakdown.TopProjects = groups(byProject, 10)
	topModels := make(map[string]bool, len(breakdown.ByModel))
	for _, model := range breakdown.ByModel {
		topModels[model.Key] = true
	}
	for offset := days - 1; offset >= 0; offset-- {
		date := end.AddDate(0, 0, -offset).Local().Format("2006-01-02")
		breakdown.Daily = append(breakdown.Daily, dailyUsage{Date: date, tokenUsage: daily[date]})
	}
	for key, usage := range dailyByModel {
		parts := strings.SplitN(key, "\n", 2)
		if len(parts) != 2 || !topModels[parts[1]] {
			continue
		}
		breakdown.ByModelDaily = append(breakdown.ByModelDaily, dailyModelUsage{Date: parts[0], Model: parts[1], tokenUsage: usage})
	}
	sort.SliceStable(breakdown.ByModelDaily, func(i, j int) bool {
		if breakdown.ByModelDaily[i].Date != breakdown.ByModelDaily[j].Date {
			return breakdown.ByModelDaily[i].Date < breakdown.ByModelDaily[j].Date
		}
		return breakdown.ByModelDaily[i].Model < breakdown.ByModelDaily[j].Model
	})
	return breakdown
}

func (usage *tokenUsage) add(other tokenUsage) {
	usage.Input += other.Input
	usage.Output += other.Output
	usage.CacheRead += other.CacheRead
	usage.CacheWrite += other.CacheWrite
}

func addUsage(left, right tokenUsage) tokenUsage {
	left.add(right)
	return left
}

func groups(values map[string]tokenUsage, limit int) []usageGroup {
	out := make([]usageGroup, 0, len(values))
	for key, usage := range values {
		label := key
		if parts := strings.SplitN(key, "\n", 2); len(parts) == 2 {
			label = parts[1]
		}
		out = append(out, usageGroup{Key: key, Label: label, tokenUsage: usage})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].total() > out[j].total()
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
