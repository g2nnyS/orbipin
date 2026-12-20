package model

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ParseNotification accepts only the public JS fields. Never reflect supplied
// names or values into an error, which could be persisted in program history.
func ParseNotification(input map[string]any) (Notification, error) {
	for key := range input {
		switch key {
		case "key", "title", "body":
		default:
			return Notification{}, errors.New("notify accepts only key, title and body")
		}
	}
	var n Notification
	n.Key, _ = input["key"].(string)
	n.Title, _ = input["title"].(string)
	n.Body, _ = input["body"].(string)
	if err := n.Validate(); err != nil {
		return Notification{}, err
	}
	return n, nil
}

func (n Notification) Validate() error {
	for _, field := range []struct {
		name, value string
		max         int
	}{
		{"key", n.Key, 120}, {"title", n.Title, 60}, {"body", n.Body, 200},
	} {
		v := field.value
		if len(v) > field.max*utf8.UTFMax || strings.TrimSpace(v) == "" ||
			!utf8.ValidString(v) || utf8.RuneCountInString(v) > field.max {
			return fmt.Errorf("notify.%s must be a nonblank string of 1..%d characters", field.name, field.max)
		}
		for _, r := range v {
			if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp) {
				return fmt.Errorf("notify.%s cannot contain control characters or line breaks", field.name)
			}
		}
	}
	return nil
}
