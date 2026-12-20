package model

import (
	"strconv"
	"strings"
	"testing"
)

func TestProgramMetadataLimits(t *testing.T) {
	name, symbol := strings.Repeat("名", 60), "square.and.arrow.up"
	actions := map[string]string{}
	for i := range 24 {
		actions[strconv.Itoa(i)] = strings.Repeat("点", 120)
	}
	behaviors := make([]string, 10)
	for i := range behaviors {
		behaviors[i] = strings.Repeat("字", 160)
	}
	in := ProgramInput{DisplayName: &name, Symbol: &symbol, Actions: &actions, Behaviors: &behaviors}
	if err := in.ValidateMetadata(); err != nil {
		t.Fatal(err)
	}
	name += "X"
	if in.ValidateMetadata() == nil {
		t.Fatal("oversize display name accepted")
	}
	name = ""
	for _, val := range []string{"bad symbol", "../path", strings.Repeat("a", 81)} {
		symbol = val
		if in.ValidateMetadata() == nil {
			t.Fatal("invalid symbol accepted")
		}
	}
	symbol = ""
	behaviors = append(behaviors, "extra")
	if in.ValidateMetadata() == nil {
		t.Fatal("oversize behavior list accepted")
	}
	for _, val := range []string{" ", strings.Repeat("例", 161), "unsafe\u202ehere", "bad\nline", "\u2028", "\x00"} {
		behaviors = []string{val}
		if in.ValidateMetadata() == nil {
			t.Fatal("invalid behavior accepted")
		}
	}
	behaviors = []string{}
	actions["extra"] = "Add"
	if in.ValidateMetadata() == nil {
		t.Fatal("oversize action map accepted")
	}
	for _, bad := range []map[string]string{{" ": "Reset"}, {"x\t": "Reset"}, {"x": ""}, {strings.Repeat("名", 27): "Reset"}, {"add": strings.Repeat("名", 121)}} {
		actions = bad
		if in.ValidateMetadata() == nil {
			t.Fatal("invalid action accepted")
		}
	}
	actions = map[string]string{}
	if err := in.ValidateMetadata(); err != nil {
		t.Fatal(err)
	}
}
