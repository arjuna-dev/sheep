// Package bridge exposes Sheep's local project and conversation readers over
// a versioned JSON-lines protocol. It does not start the interactive terminal UI.
package bridge

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/arjuna-dev/sheep/internal/activity"
	"github.com/arjuna-dev/sheep/internal/conversations"
	"github.com/arjuna-dev/sheep/internal/projects"
	"github.com/arjuna-dev/sheep/internal/scheduler"
	"github.com/arjuna-dev/sheep/internal/settings"
	"github.com/arjuna-dev/sheep/internal/ui"
)

const ProtocolVersion = "sheep.bridge.v1"

const maxRequestBytes = 2 * 1024 * 1024

type BuildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Date    string `json:"date"`
}

type request struct {
	ID      string          `json:"id"`
	Version string          `json:"version"`
	Op      string          `json:"op"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type response struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	OK      bool   `json:"ok"`
	Result  any    `json:"result,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Serve reads one request per line and writes exactly one JSON response per
// line. Diagnostics go to diagnostics, never to the protocol stream.
func Serve(input io.Reader, output, diagnostics io.Writer, build BuildInfo) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 32*1024), maxRequestBytes)
	writer := bufio.NewWriter(output)
	registry := conversations.DefaultRegistry()
	manager, managerErr := projects.NewManager()
	search := newSearchIndex()
	usage := newUsageCache()
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		var incoming request
		if err := json.Unmarshal(line, &incoming); err != nil {
			if writeErr := writeResponse(writer, response{Version: ProtocolVersion, Error: "invalid JSON request: " + err.Error()}); writeErr != nil {
				return writeErr
			}
			continue
		}
		result, err := dispatch(incoming, registry, manager, managerErr, build, search, usage)
		out := response{ID: incoming.ID, Version: ProtocolVersion, OK: err == nil, Result: result}
		if err != nil {
			out.Error = err.Error()
			if diagnostics != nil {
				_, _ = fmt.Fprintf(diagnostics, "sheep bridge request %q: %v\n", incoming.Op, err)
			}
		}
		if err := writeResponse(writer, out); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return writer.Flush()
}

func dispatch(in request, registry *conversations.Registry, manager *projects.Manager, managerErr error, build BuildInfo, search *searchIndex, usage *usageCache) (any, error) {
	if in.Version != ProtocolVersion {
		return nil, fmt.Errorf("unsupported protocol version %q", in.Version)
	}
	switch in.Op {
	case "health":
		return map[string]any{"protocol": ProtocolVersion, "sheep": build}, nil
	case "projects.list":
		if managerErr != nil {
			return nil, managerErr
		}
		items, err := manager.Projects()
		return map[string]any{"projects": items}, err
	case "catalog.snapshot":
		if managerErr != nil {
			return nil, managerErr
		}
		projectsList, err := manager.Projects()
		if err != nil {
			return nil, err
		}
		items, listErr := registry.List()
		store, storeErr := conversations.NewStore()
		if storeErr != nil {
			return nil, storeErr
		}
		stored, storeErr := store.All()
		if storeErr != nil {
			return nil, storeErr
		}
		settingsManager, settingsErr := settings.NewManager()
		if settingsErr != nil {
			return nil, settingsErr
		}
		defaultHarness, defaultErr := settingsManager.DefaultHarness()
		if defaultErr != nil {
			return nil, defaultErr
		}
		return map[string]any{
			"projects":        projectsList,
			"conversations":   conversations.Visible(conversations.Decorate(items, stored)),
			"defaultHarness":  defaultHarness,
			"placeholders":    ui.LauncherPlaceholders(),
			"checkoutActions": ui.CheckoutActionOrder(),
			"sourceError":     errorText(listErr),
		}, nil
	case "harnesses.list":
		return map[string]any{"harnesses": activity.HarnessCatalog()}, nil
	case "search.query":
		var payload struct {
			Query string `json:"query"`
			Limit int    `json:"limit"`
		}
		if err := decodePayload(in.Payload, &payload); err != nil {
			return nil, err
		}
		if managerErr != nil {
			return nil, managerErr
		}
		projectsList, err := manager.Projects()
		if err != nil {
			return nil, err
		}
		results, searchErr := search.query(registry, projectsList, payload.Query, payload.Limit)
		return map[string]any{"results": results, "sourceError": errorText(searchErr)}, nil
	case "usage.report":
		if managerErr != nil {
			return nil, managerErr
		}
		projectsList, err := manager.Projects()
		if err != nil {
			return nil, err
		}
		report, reportErr := usage.report(registry, projectsList, time.Now())
		return report, reportErr
	case "schedules.list":
		if managerErr != nil {
			return nil, managerErr
		}
		settingsManager, err := settings.NewManager()
		if err != nil {
			return nil, err
		}
		scheduleManager, err := scheduler.NewManager(manager, settingsManager)
		if err != nil {
			return nil, err
		}
		jobs, err := scheduleManager.Jobs()
		return map[string]any{"jobs": jobs}, err
	case "conversations.list":
		items, err := registry.List()
		return map[string]any{"conversations": items, "sourceError": errorText(err)}, nil
	case "conversations.read":
		var payload struct {
			Harness string `json:"harness"`
			ID      string `json:"id"`
		}
		if err := decodePayload(in.Payload, &payload); err != nil {
			return nil, err
		}
		conversation, err := registry.Find(payload.Harness, payload.ID)
		if err != nil {
			return nil, err
		}
		return registry.Load(conversation)
	case "conversations.readNative":
		var payload struct {
			Harness string `json:"harness"`
			ID      string `json:"id"`
			Cursor  string `json:"cursor"`
			Limit   int    `json:"limit"`
		}
		if err := decodePayload(in.Payload, &payload); err != nil {
			return nil, err
		}
		return registry.ReadNative(payload.Harness, payload.ID, payload.Cursor, payload.Limit)
	case "refresh":
		items, listErr := registry.List()
		if managerErr != nil {
			return nil, managerErr
		}
		projectsList, projectErr := manager.Projects()
		if projectErr != nil {
			return nil, projectErr
		}
		return map[string]any{
			"projects": projectsList, "conversations": items,
			"conversationSourceError": errorText(listErr),
		}, nil
	default:
		return nil, fmt.Errorf("unknown operation %q", in.Op)
	}
}

func decodePayload(raw json.RawMessage, destination any) error {
	if len(raw) == 0 {
		return errors.New("request payload is required")
	}
	if err := json.Unmarshal(raw, destination); err != nil {
		return fmt.Errorf("invalid request payload: %w", err)
	}
	return nil
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func writeResponse(writer *bufio.Writer, value response) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if _, err := writer.Write(encoded); err != nil {
		return err
	}
	if err := writer.WriteByte('\n'); err != nil {
		return err
	}
	return writer.Flush()
}
