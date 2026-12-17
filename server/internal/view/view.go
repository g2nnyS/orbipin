package view

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	MaxViewBytes         = 32 * 1024
	MaxLiveActivityBytes = 4096
	MaxNodes             = 96
	MaxDepth             = 12
)

type SizeError struct {
	Bytes int
	Limit int
	Kind  string
}

func (e *SizeError) Error() string {
	return fmt.Sprintf("%s is %d bytes, exceeds %d byte limit", e.Kind, e.Bytes, e.Limit)
}

var variantNames = map[string]bool{
	"widgetSmall": true, "widgetMedium": true, "widgetLarge": true, "widgetExtraLarge": true,
	"lockScreen": true, "islandMinimal": true, "islandCompact": true, "islandExpanded": true,
	"menuBar": true,
}

var texts = map[string]bool{"title": true, "body": true, "caption": true, "code": true}
var weights = map[string]bool{"regular": true, "medium": true, "semibold": true}
var aligns = map[string]bool{"leading": true, "center": true, "trailing": true}
var colors = map[string]bool{"text": true, "muted": true, "brand": true, "accent": true, "success": true, "warning": true, "danger": true}
var tones = map[string]bool{"neutral": true, "brand": true, "success": true, "warning": true, "danger": true}
var symbolSizes = map[string]bool{"small": true, "medium": true, "large": true}
var buttonStyles = map[string]bool{"primary": true, "secondary": true, "plain": true}
var gaugeStyles = map[string]bool{"circular": true, "linear": true}
var directions = map[string]bool{"vertical": true, "horizontal": true}
var timerDirections = map[string]bool{"down": true, "up": true}
var gaps = map[int]bool{0: true, 4: true, 8: true, 12: true, 16: true, 20: true, 24: true}

// Validate checks the View document against the protocol v1 whitelist.
func Validate(raw json.RawMessage) error {
	if len(raw) == 0 {
		return fmt.Errorf("view is required")
	}
	if len(raw) > MaxViewBytes {
		return fmt.Errorf("view is %d bytes, exceeds %d byte limit", len(raw), MaxViewBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return fmt.Errorf("view must be a JSON object: %v", err)
	}
	for k := range doc {
		if k != "version" && k != "root" && k != "variants" {
			return fmt.Errorf("unknown view field %q", k)
		}
	}
	if v, ok := doc["version"]; !ok || !isNumberEq(v, 1) {
		return fmt.Errorf("view.version must be 1")
	}
	root, ok := doc["root"]
	if !ok {
		return fmt.Errorf("view.root is required")
	}
	nodes := 0
	if err := validateNode(root, 0, &nodes); err != nil {
		return err
	}
	if variants, ok := doc["variants"]; ok && variants != nil {
		vm, ok := variants.(map[string]any)
		if !ok {
			return fmt.Errorf("view.variants must be an object")
		}
		for name, node := range vm {
			if !variantNames[name] {
				return fmt.Errorf("unknown view variant %q", name)
			}
			if err := validateNode(node, 0, &nodes); err != nil {
				return fmt.Errorf("variants.%s: %v", name, err)
			}
		}
	}
	return nil
}

func validateNode(n any, depth int, nodes *int) error {
	if depth > MaxDepth {
		return fmt.Errorf("view nesting exceeds depth %d", MaxDepth)
	}
	*nodes++
	if *nodes > MaxNodes {
		return fmt.Errorf("view contains more than %d nodes", MaxNodes)
	}
	m, ok := n.(map[string]any)
	if !ok {
		return fmt.Errorf("node must be an object")
	}
	t, ok := m["type"].(string)
	if !ok {
		return fmt.Errorf("node.type is required")
	}
	if err := checkAllowed(m, allowedKeys(t), t); err != nil {
		return err
	}
	switch t {
	case "spacer", "divider":
		return nil
	case "stack":
		if d, ok := m["direction"]; ok {
			if s, ok := d.(string); !ok || !directions[s] {
				return fmt.Errorf("stack.direction must be vertical or horizontal")
			}
		}
		if g, ok := m["gap"]; ok {
			num, ok := g.(json.Number)
			if !ok {
				return fmt.Errorf("stack.gap must be a number")
			}
			i, err := num.Int64()
			if err != nil || !gaps[int(i)] {
				return fmt.Errorf("stack.gap must be one of 0,4,8,12,16,20,24")
			}
		}
		if a, ok := m["align"]; ok {
			if err := checkEnum("stack.align", a, aligns); err != nil {
				return err
			}
		}
		children, ok := m["children"].([]any)
		if !ok {
			return fmt.Errorf("stack.children must be an array")
		}
		if len(children) > 24 {
			return fmt.Errorf("stack.children exceeds 24 items")
		}
		for i, c := range children {
			if err := validateNode(c, depth+1, nodes); err != nil {
				return fmt.Errorf("children[%d]: %v", i, err)
			}
		}
	case "text":
		if err := checkString("text.text", m["text"], 1, 240, true); err != nil {
			return err
		}
		if v, ok := m["style"]; ok {
			if err := checkEnum("text.style", v, texts); err != nil {
				return err
			}
		}
		if v, ok := m["weight"]; ok {
			if err := checkEnum("text.weight", v, weights); err != nil {
				return err
			}
		}
		if v, ok := m["color"]; ok {
			if err := checkEnum("text.color", v, colors); err != nil {
				return err
			}
		}
		if v, ok := m["align"]; ok {
			if err := checkEnum("text.align", v, aligns); err != nil {
				return err
			}
		}
		if v, ok := m["maxLines"]; ok {
			i, ok := v.(json.Number)
			if !ok {
				return fmt.Errorf("text.maxLines must be an integer")
			}
			iv, err := i.Int64()
			if err != nil || iv < 1 || iv > 3 {
				return fmt.Errorf("text.maxLines must be 1..3")
			}
		}
	case "symbol":
		if err := checkString("symbol.name", m["name"], 1, 80, true); err != nil {
			return err
		}
		if v, ok := m["size"]; ok {
			if err := checkEnum("symbol.size", v, symbolSizes); err != nil {
				return err
			}
		}
		if v, ok := m["color"]; ok {
			if err := checkEnum("symbol.color", v, colors); err != nil {
				return err
			}
		}
	case "timer":
		s, err := requireString("timer.target", m["target"])
		if err != nil {
			return err
		}
		if len(s) > 64 {
			return fmt.Errorf("timer.target is too long")
		}
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			if _, err2 := time.Parse(time.RFC3339Nano, s); err2 != nil {
				return fmt.Errorf("timer.target must be RFC 3339")
			}
		}
		if v, ok := m["direction"]; ok {
			if err := checkEnum("timer.direction", v, timerDirections); err != nil {
				return err
			}
		}
		if v, ok := m["style"]; ok {
			if err := checkEnum("timer.style", v, texts); err != nil {
				return err
			}
		}
		if v, ok := m["weight"]; ok {
			if err := checkEnum("timer.weight", v, weights); err != nil {
				return err
			}
		}
		if v, ok := m["color"]; ok {
			if err := checkEnum("timer.color", v, colors); err != nil {
				return err
			}
		}
	case "progress":
		if err := checkUnit("progress.value", m["value"]); err != nil {
			return err
		}
		if v, ok := m["color"]; ok {
			if err := checkEnum("progress.color", v, colors); err != nil {
				return err
			}
		}
	case "gauge":
		if err := checkUnit("gauge.value", m["value"]); err != nil {
			return err
		}
		if v, ok := m["style"]; ok {
			if err := checkEnum("gauge.style", v, gaugeStyles); err != nil {
				return err
			}
		}
		if v, ok := m["color"]; ok {
			if err := checkEnum("gauge.color", v, colors); err != nil {
				return err
			}
		}
	case "badge":
		if err := checkString("badge.text", m["text"], 1, 40, true); err != nil {
			return err
		}
		if v, ok := m["tone"]; ok {
			if err := checkEnum("badge.tone", v, tones); err != nil {
				return err
			}
		}
	case "button":
		if err := checkString("button.label", m["label"], 1, 40, true); err != nil {
			return err
		}
		if err := checkActionId("button.actionId", m["actionId"]); err != nil {
			return err
		}
		if v, ok := m["style"]; ok {
			if err := checkEnum("button.style", v, buttonStyles); err != nil {
				return err
			}
		}
		if v, ok := m["symbol"]; ok {
			if err := checkString("button.symbol", v, 1, 80, false); err != nil {
				return err
			}
		}
		if v, ok := m["disabled"]; ok {
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("button.disabled must be a boolean")
			}
		}
		if err := checkParams(m["params"]); err != nil {
			return err
		}
	case "toggle":
		if err := checkString("toggle.label", m["label"], 1, 40, true); err != nil {
			return err
		}
		if _, ok := m["isOn"].(bool); !ok {
			return fmt.Errorf("toggle.isOn must be a boolean")
		}
		if err := checkActionId("toggle.actionId", m["actionId"]); err != nil {
			return err
		}
		if err := checkParams(m["params"]); err != nil {
			return err
		}
		if v, ok := m["symbol"]; ok {
			if err := checkString("toggle.symbol", v, 1, 80, false); err != nil {
				return err
			}
		}
	case "link":
		if err := checkString("link.label", m["label"], 1, 40, true); err != nil {
			return err
		}
		if err := checkString("link.url", m["url"], 1, 1024, true); err != nil {
			return err
		}
		if v, ok := m["symbol"]; ok {
			if err := checkString("link.symbol", v, 1, 80, false); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unsupported node type %q", t)
	}
	return nil
}

var allowedKeySets = map[string]map[string]bool{
	"spacer":   {"type": true},
	"divider":  {"type": true},
	"stack":    {"type": true, "direction": true, "gap": true, "align": true, "children": true},
	"text":     {"type": true, "text": true, "style": true, "weight": true, "color": true, "align": true, "maxLines": true},
	"symbol":   {"type": true, "name": true, "size": true, "color": true},
	"timer":    {"type": true, "target": true, "direction": true, "style": true, "weight": true, "color": true},
	"progress": {"type": true, "value": true, "color": true},
	"gauge":    {"type": true, "value": true, "style": true, "color": true},
	"badge":    {"type": true, "text": true, "tone": true},
	"button":   {"type": true, "label": true, "actionId": true, "params": true, "style": true, "symbol": true, "disabled": true},
	"toggle":   {"type": true, "label": true, "isOn": true, "actionId": true, "params": true, "symbol": true},
	"link":     {"type": true, "label": true, "url": true, "symbol": true},
}

func allowedKeys(t string) map[string]bool {
	if s, ok := allowedKeySets[t]; ok {
		return s
	}
	return map[string]bool{"type": true}
}

func checkAllowed(m map[string]any, allowed map[string]bool, nodeType string) error {
	if _, ok := allowedKeySets[nodeType]; !ok {
		return fmt.Errorf("unsupported node type %q", nodeType)
	}
	for k := range m {
		if !allowed[k] {
			return fmt.Errorf("%s has unsupported field %q", nodeType, k)
		}
	}
	return nil
}

func requireString(field string, v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", field)
	}
	return s, nil
}

func checkString(field string, v any, min, max int, required bool) error {
	if v == nil {
		if required {
			return fmt.Errorf("%s is required", field)
		}
		return nil
	}
	s, ok := v.(string)
	if !ok {
		return fmt.Errorf("%s must be a string", field)
	}
	if len([]rune(s)) < min || len([]rune(s)) > max {
		return fmt.Errorf("%s length must be %d..%d", field, min, max)
	}
	return nil
}

func checkEnum(field string, v any, set map[string]bool) error {
	s, ok := v.(string)
	if !ok || !set[s] {
		return fmt.Errorf("%s has unsupported value", field)
	}
	return nil
}

func checkActionId(field string, v any) error {
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" || len(s) > 80 {
		return fmt.Errorf("%s must be a non-empty string up to 80 chars", field)
	}
	return nil
}

func checkParams(v any) error {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("params must be an object of strings")
	}
	if len(m) > 16 {
		return fmt.Errorf("params exceeds 16 items")
	}
	for k, val := range m {
		if len(k) > 64 {
			return fmt.Errorf("params key is too long")
		}
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("params.%s must be a string", k)
		}
		if len(s) > 256 {
			return fmt.Errorf("params.%s is too long", k)
		}
	}
	return nil
}

func checkUnit(field string, v any) error {
	num, ok := v.(json.Number)
	if !ok {
		return fmt.Errorf("%s must be a number", field)
	}
	f, err := num.Float64()
	if err != nil || f < 0 || f > 1 {
		return fmt.Errorf("%s must be between 0 and 1", field)
	}
	return nil
}

func isNumberEq(v any, want int64) bool {
	num, ok := v.(json.Number)
	if !ok {
		return false
	}
	i, err := num.Int64()
	return err == nil && i == want
}

// LiveActivityContentState mirrors the Apple ContentState structure.
type LiveActivityContentState struct {
	SurfaceID string          `json:"surfaceId"`
	Version   int             `json:"version"`
	Title     string          `json:"title"`
	View      json.RawMessage `json:"view"`
	UpdatedAt string          `json:"updatedAt"`
}

type LiveActivityAttributes struct {
	SurfaceID string `json:"surfaceId"`
}

// LiveActivityView keeps only the parts of a View document that a Live Activity
// renders (root + lock screen / Dynamic Island variants), so widget-only
// variants do not count against the ActivityKit 4 KB limit.
func LiveActivityView(raw json.RawMessage) (json.RawMessage, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string]json.RawMessage{}
	if v, ok := doc["version"]; ok {
		out["version"] = v
	}
	if r, ok := doc["root"]; ok {
		out["root"] = r
	}
	if v, ok := doc["variants"]; ok {
		var vm map[string]json.RawMessage
		if err := json.Unmarshal(v, &vm); err == nil {
			kept := map[string]json.RawMessage{}
			for _, name := range []string{"lockScreen", "islandMinimal", "islandCompact", "islandExpanded"} {
				if node, ok := vm[name]; ok {
					kept[name] = node
				}
			}
			if len(kept) > 0 {
				b, err := json.Marshal(kept)
				if err == nil {
					out["variants"] = b
				}
			}
		}
	}
	return json.Marshal(out)
}

// CheckLiveActivitySize verifies static and dynamic data fit the 4 KB ActivityKit limit.
func CheckLiveActivitySize(surfaceID, title string, viewRaw json.RawMessage, version int, updatedAt string) error {
	liveView, err := LiveActivityView(viewRaw)
	if err != nil {
		return err
	}
	state, err := json.Marshal(LiveActivityContentState{
		SurfaceID: surfaceID, Version: version, Title: title, View: liveView, UpdatedAt: updatedAt,
	})
	if err != nil {
		return err
	}
	attrs, err := json.Marshal(LiveActivityAttributes{SurfaceID: surfaceID})
	if err != nil {
		return err
	}
	combined := len(state) + len(attrs)
	if combined > MaxLiveActivityBytes {
		return &SizeError{Bytes: combined, Limit: MaxLiveActivityBytes, Kind: "live activity data"}
	}
	updateEnvelope, err := json.Marshal(map[string]any{
		"aps": map[string]any{"timestamp": 0, "event": "update", "content-state": json.RawMessage(state)},
	})
	if err != nil {
		return err
	}
	if len(updateEnvelope) > MaxLiveActivityBytes {
		return &SizeError{Bytes: len(updateEnvelope), Limit: MaxLiveActivityBytes, Kind: "live activity payload"}
	}
	return nil
}
