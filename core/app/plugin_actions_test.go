package app

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/playnux/core/plugins/api"
)

type actionTestPlugin struct{ calls []string }

func (p *actionTestPlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         "echo",
		Name:       "Echo",
		Version:    "1.0.0",
		Kind:       pluginapi.KindUtility,
		Screens: []pluginapi.PluginScreen{{
			ID: "main", Title: "Main",
			Tabs: []pluginapi.PluginTab{{
				ID: "main", Title: "Main",
				Actions: []pluginapi.UIAction{
					{ID: "echo.echo", Label: "Echo", Type: "plugin"},
					{ID: "echo.find", Label: "Find", Type: "search"},
					{ID: "echo.sign-in", Label: "Sign in", Type: "login"},
				},
			}},
		}},
	}
}

func (p *actionTestPlugin) RunAction(_ context.Context, actionID string, args json.RawMessage) (json.RawMessage, error) {
	p.calls = append(p.calls, actionID)
	switch actionID {
	case "echo.echo":
		var input map[string]any
		if err := json.Unmarshal(args, &input); err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"ok": true, "args": input})
	case "echo.find":
		return json.RawMessage(`[{"id":"1","title":"One","value":{"app_id":"1"}}]`), nil
	default:
		return nil, fmt.Errorf("unsupported action %q", actionID)
	}
}

func TestRunPluginActionDispatchesNamespacedJSONActions(t *testing.T) {
	plugin := &actionTestPlugin{}
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{plugin})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	ctx := context.Background()

	result, err := core.RunPluginAction(ctx, "echo.echo", json.RawMessage(`{"name":"Ada","count":2}`))
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		OK   bool           `json:"ok"`
		Args map[string]any `json:"args"`
	}
	if err := json.Unmarshal(result, &decoded); err != nil {
		t.Fatalf("result is not structured JSON: %s (%v)", result, err)
	}
	if !decoded.OK || decoded.Args["name"] != "Ada" || decoded.Args["count"] != float64(2) {
		t.Fatalf("unexpected result: %s", result)
	}

	list, err := core.RunPluginAction(ctx, "echo.find", json.RawMessage(`{"query":"one"}`))
	if err != nil {
		t.Fatal(err)
	}
	var options []pluginapi.UIOption
	if err := json.Unmarshal(list, &options); err != nil || len(options) != 1 || options[0].Title != "One" {
		t.Fatalf("search result is not an option list: %s (%v)", list, err)
	}

	empty, err := core.RunPluginAction(ctx, "echo.echo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(empty) == "" {
		t.Fatal("empty args should default to an empty object")
	}

	for _, actionID := range []string{"echo", "missing.action", "other.echo", "echo.missing", "echo.sign-in"} {
		if _, err := core.RunPluginAction(ctx, actionID, json.RawMessage(`{}`)); err == nil {
			t.Fatalf("action %q should be rejected", actionID)
		}
	}
	if _, err := core.RunPluginAction(ctx, "echo.echo", json.RawMessage(`{broken`)); err == nil {
		t.Fatal("invalid JSON arguments were accepted")
	}
}

type dottedIDActionPlugin struct{}

func (dottedIDActionPlugin) Manifest() pluginapi.Manifest {
	return pluginapi.Manifest{
		APIVersion: pluginapi.SupportedAPIVersion,
		ID:         "org.example",
		Name:       "Dotted ID",
		Version:    "1.0.0",
		Kind:       pluginapi.KindUtility,
		Screens: []pluginapi.PluginScreen{{
			ID: "main", Title: "Main",
			Tabs: []pluginapi.PluginTab{{
				ID: "main", Title: "Main",
				Actions: []pluginapi.UIAction{{ID: "org.example.ping", Label: "Ping", Type: "plugin"}},
			}},
		}},
	}
}

func (dottedIDActionPlugin) RunAction(_ context.Context, actionID string, _ json.RawMessage) (json.RawMessage, error) {
	if actionID != "org.example.ping" {
		return nil, fmt.Errorf("unexpected action %q", actionID)
	}
	return json.RawMessage(`{"ok":true}`), nil
}

func TestRunPluginActionRoutesPluginIDsContainingDots(t *testing.T) {
	core, err := newApp(":memory:", nil, nil, nil, []pluginapi.Plugin{dottedIDActionPlugin{}})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	result, err := core.RunPluginAction(context.Background(), "org.example.ping", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(result) != `{"ok":true}` {
		t.Fatalf("result = %s", result)
	}
}
