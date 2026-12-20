package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func validStateKey(key string) error {
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return fmt.Errorf("state key must be 1..128 characters")
	}
	return nil
}

func (h *programHost) StateGet(key string) (any, error) {
	if !h.program.Permissions.State {
		return nil, errors.New("state permission denied")
	}
	if err := validStateKey(key); err != nil {
		return nil, err
	}
	raw, staged := h.changes[key]
	if !staged {
		b, ok, err := h.data.StateGet(h.job.ProgramID, key)
		if err != nil || !ok {
			return nil, err
		}
		raw = b
	}
	if raw == nil {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return v, nil
}

func (h *programHost) StateSet(key string, value any) error {
	if !h.program.Permissions.State {
		return errors.New("state permission denied")
	}
	if err := validStateKey(key); err != nil {
		return err
	}
	b, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("state value: %w", err)
	}
	if len(b) > 256*1024 {
		return errors.New("state value exceeds 256 KB")
	}
	h.changes[key] = b
	return nil
}

func (h *programHost) StateDelete(key string) error {
	if !h.program.Permissions.State {
		return errors.New("state permission denied")
	}
	if err := validStateKey(key); err != nil {
		return err
	}
	h.changes[key] = nil
	return nil
}

func (h *programHost) StateList(prefix string) (map[string]any, error) {
	if !h.program.Permissions.State {
		return nil, errors.New("state permission denied")
	}
	raw, err := h.data.StateList(h.job.ProgramID, prefix)
	if err != nil {
		return nil, err
	}
	for key, value := range h.changes {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		if value == nil {
			delete(raw, key)
		} else {
			raw[key] = value
		}
	}
	out := map[string]any{}
	for k, v := range raw {
		var parsed any
		if err := json.Unmarshal(v, &parsed); err != nil {
			return nil, err
		}
		out[k] = parsed
	}
	return out, nil
}
