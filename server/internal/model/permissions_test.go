package model

import (
	"encoding/json"
	"testing"
)

func TestNotificationsRequireOptIn(t *testing.T) {
	p := DefaultPermissions()
	if p.Notifications {
		t.Fatal("notification permission enabled by default")
	}
	for _, tc := range []struct {
		input   string
		allowed bool
	}{
		{`{"notifications":true}`, true},
		{`{"surfaces":true}`, false},
		{`{"notifications":false}`, false},
		{`{"notifications":null}`, false},
	} {
		if err := json.Unmarshal([]byte(tc.input), &p); err != nil || p.Normalize().Notifications != tc.allowed {
			t.Fatalf("%s: %+v (%v)", tc.input, p, err)
		}
	}
	if err := json.Unmarshal([]byte(`{"notifications":"true"}`), &p); err == nil {
		t.Fatal("accepted string notification permission")
	}
}
