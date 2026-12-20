package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

// Each invocation owns its staged state and surfaces. No writes are visible
// elsewhere until CommitExecution, except diagnostic logs and external effects.
type programHost struct {
	job           model.Job
	program       store.ExecutionProgram
	data          programData
	changes       store.StateChanges
	surfaces      *surfaceBatch
	record        func(model.Event) model.Event
	client        *http.Client
	externalWrite bool
}

type programData interface {
	StateGet(programID, key string) ([]byte, bool, error)
	StateList(programID, prefix string) (map[string]json.RawMessage, error)
	ProgramSecret(programID, versionID, name string) (string, bool, error)
	BeginExternalWrite(job model.Job, versionID string) error
}

func (s *Service) newProgramHost(job model.Job, program store.ExecutionProgram) *programHost {
	return &programHost{
		job: job, program: program, data: s.Store, changes: make(store.StateChanges),
		surfaces: s.newSurfaceBatch(job.ProgramID), record: s.recordEvent, client: s.HTTPClient,
	}
}

func (h *programHost) Secret(name string) (string, bool, error) {
	if !slices.Contains(h.program.Permissions.Secrets, name) {
		return "", false, fmt.Errorf("secret %q is not allowed by program permissions", name)
	}
	return h.data.ProgramSecret(h.job.ProgramID, h.program.VersionID, name)
}

func (h *programHost) Log(message string, data any) error {
	if len([]rune(message)) > 1000 {
		message = string([]rune(message)[:1000])
	}
	payload := map[string]any{}
	if data != nil {
		b, err := json.Marshal(data)
		if err == nil && len(b) <= 16*1024 {
			payload["data"] = json.RawMessage(b)
		}
	}
	pid := h.job.ProgramID
	h.record(model.Event{
		Type: "program.log", Level: "info", ProgramID: &pid, Message: message, Data: mustJSON(payload),
	})
	return nil
}
