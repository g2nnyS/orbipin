package model

import (
	"strings"
	"testing"
)

func TestParseNotification(t *testing.T) {
	input := map[string]any{"key": strings.Repeat("甲", 120), "title": strings.Repeat("乙", 60), "body": strings.Repeat("丙", 200)}
	if _, err := ParseNotification(input); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"key", "title", "body"} {
		original := input[key].(string)
		for _, bad := range []any{nil, false, 3, " ", original + "!", "a\nb", "a\tb", "b\u0085", "c\x00", "\u202eflip", "\u2028after"} {
			input[key] = bad
			if _, err := ParseNotification(input); err == nil {
				t.Fatalf("accepted %s=%q", key, bad)
			}
		}
		input[key] = original
	}
	input["private-value"] = true
	if _, err := ParseNotification(input); err == nil || strings.Contains(err.Error(), "private-value") {
		t.Fatal("unknown input accepted or logged")
	}
}
