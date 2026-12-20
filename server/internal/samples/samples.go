// Package samples supplies small, editable programs for the starter library.
// Installing one uses the same runtime and permissions as any other program.
package samples

import (
	_ "embed"
	"strconv"

	"github.com/orbipin/orbipin/server/internal/model"
)

//go:generate go test . -run ^TestCatalog$ -update-starters

//go:embed focus.js
var focus string

//go:embed counter.js
var counter string

//go:embed checklist.js
var checklist string

// Lookup returns a fresh definition. Neither the language nor the ID is
// interpolated into executable source.
func Lookup(id, language string) (model.ProgramInput, bool) {
	if language != "en" && language != "zh" {
		return model.ProgramInput{}, false
	}
	var source string
	var actions []string
	switch id {
	case "focus":
		source, actions = focus, []string{"stop"}
	case "counter":
		source, actions = counter, []string{"increment", "reset"}
	case "checklist":
		source, actions = checklist, []string{"toggle"}
	default:
		return model.ProgramInput{}, false
	}
	source = "const zh = " + strconv.FormatBool(language == "zh") + ";\n\n" + source
	name := "starter-" + id
	permissions := model.DefaultPermissions()
	permissions.State = id != "focus"
	triggers := make([]model.TriggerInput, 0, len(actions))
	for _, action := range actions {
		triggers = append(triggers, model.TriggerInput{Kind: "action", Config: map[string]any{"actionId": action}})
	}
	return model.ProgramInput{Name: &name, Source: &source, Permissions: &permissions, Triggers: &triggers}, true
}
