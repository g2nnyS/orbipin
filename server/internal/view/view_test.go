package view

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func loadSampleView(t *testing.T) json.RawMessage {
	t.Helper()
	b, err := os.ReadFile("../../../protocol/examples/sample-surface.json")
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}
	var m struct {
		View json.RawMessage `json:"view"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("parse sample: %v", err)
	}
	return m.View
}

func TestSampleViewIsValid(t *testing.T) {
	if err := Validate(loadSampleView(t)); err != nil {
		t.Fatalf("sample view invalid: %v", err)
	}
}

func TestViewRejectsUnknownTypeAndFields(t *testing.T) {
	raw := json.RawMessage(`{"version":1,"root":{"type":"text","text":"ok","bogus":1}}`)
	if err := Validate(raw); err == nil {
		t.Fatal("expected error for unknown field")
	}
	raw = json.RawMessage(`{"version":1,"root":{"type":"script","code":"alert(1)"}}`)
	if err := Validate(raw); err == nil {
		t.Fatal("expected error for unsupported node type")
	}
	raw = json.RawMessage(`{"version":1,"root":{"type":"button","label":"X","actionId":"go","params":{"a":1}}}`)
	if err := Validate(raw); err == nil {
		t.Fatal("expected error for non-string params")
	}
	raw = json.RawMessage(`{"version":1,"root":{"type":"stack","children":[{"type":"text","text":"x"}]},"variants":{"unknown":{}}}`)
	if err := Validate(raw); err == nil {
		t.Fatal("expected error for unknown variant")
	}
}

func TestLiveActivitySizeLimit(t *testing.T) {
	children := make([]map[string]any, 0, 24)
	for i := 0; i < 20; i++ {
		children = append(children, map[string]any{"type": "text", "text": strings.Repeat("a", 240)})
	}
	doc := map[string]any{
		"version": 1,
		"root": map[string]any{
			"type": "stack", "direction": "vertical", "gap": 0, "children": children,
		},
	}
	raw, _ := json.Marshal(doc)
	if err := Validate(raw); err != nil {
		t.Fatalf("view should be valid: %v", err)
	}
	err := CheckLiveActivitySize("srf_00000000000000000000", "Big", raw, 1, "2026-12-17T00:00:00Z")
	var se *SizeError
	if !errors.As(err, &se) {
		t.Fatalf("expected SizeError, got %v", err)
	}
	if se.Limit != 4096 {
		t.Fatalf("unexpected limit %d", se.Limit)
	}
}
