package model

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ProgramMetadata is author-provided copy. Permissions and triggers remain
// authoritative even when the descriptions are incomplete or inaccurate.
type ProgramMetadata struct {
	DisplayName string            `json:"displayName,omitempty"`
	Symbol      string            `json:"symbol,omitempty"`
	Behaviors   []string          `json:"behaviors,omitempty"`
	Actions     map[string]string `json:"actions,omitempty"`
}

var symbolName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

// ValidateMetadata bounds labels shown in program lists and details. Empty
// strings clear the title and symbol, an empty array or object clears a group.
func (in ProgramInput) ValidateMetadata() error {
	if in.DisplayName != nil && *in.DisplayName != "" && !programLabel(*in.DisplayName, 60) {
		return errors.New("displayName must be a single line of at most 60 characters")
	}
	if in.Symbol != nil && *in.Symbol != "" && !symbolName.MatchString(*in.Symbol) {
		return errors.New("symbol must be a symbol name of at most 80 characters")
	}
	if in.Behaviors != nil {
		if len(*in.Behaviors) > 10 {
			return errors.New("behaviors accepts at most 10 entries")
		}
		for _, label := range *in.Behaviors {
			if !programLabel(label, 160) {
				return errors.New("each behavior must be a nonblank line of at most 160 characters")
			}
		}
	}
	if in.Actions != nil {
		if len(*in.Actions) > 24 {
			return errors.New("actions accepts at most 24 entries")
		}
		for id, label := range *in.Actions {
			if len(id) > 80 || strings.TrimSpace(id) != id || !programLabel(id, 80) {
				return errors.New("each actionId must be a nonblank identifier of at most 80 bytes")
			}
			if !programLabel(label, 120) {
				return errors.New("each action description must be a nonblank line of at most 120 characters")
			}
		}
	}
	return nil
}

func programLabel(s string, maxRunes int) bool {
	if len(s) > maxRunes*utf8.UTFMax || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxRunes || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}
