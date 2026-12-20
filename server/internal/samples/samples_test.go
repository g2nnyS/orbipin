package samples_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"os"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/samples"
)

const snapshot = "../../../apple/OrbiPinShared/Resources/StarterCards.json"

var update = flag.Bool("update-starters", false, "rebuild the bundled starter previews")

type starter struct {
	ID      string        `json:"id"`
	Surface model.Surface `json:"surface"`
}

func TestCatalog(t *testing.T) {
	if _, ok := samples.Lookup("bogus", "en"); ok {
		t.Fatal("unknown sample accepted")
	}
	if _, ok := samples.Lookup("counter", "es"); ok {
		t.Fatal("unknown language accepted")
	}

	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	catalog := map[string][]starter{}
	for _, lang := range []string{"en", "zh"} {
		for _, id := range []string{"focus", "counter", "checklist"} {
			def, ok := samples.Lookup(id, lang)
			if !ok || *def.Name != "starter-"+id {
				t.Fatalf("missing %s in %s", id, lang)
			}
			if err := def.ValidateMetadata(); err != nil {
				t.Fatal(err)
			}
			if def.Behaviors == nil || len(*def.Behaviors) == 0 || def.Actions == nil || len(*def.Actions) != len(*def.Triggers) {
				t.Fatalf("incomplete program description for %s in %s", id, lang)
			}
			permissions := def.Permissions
			if !permissions.Surfaces || len(permissions.HTTP) > 0 || len(permissions.Secrets) > 0 || permissions.Notifications {
				t.Fatalf("unexpected permissions for %s", id)
			}
			for _, trigger := range *def.Triggers {
				action, _ := trigger.Config["actionId"].(string)
				if trigger.Kind != "action" || (*def.Actions)[action] == "" {
					t.Fatalf("unexpected or undocumented trigger for %s", id)
				}
			}
			var preview core.Preview
			surfaces, err := preview.Run(t.Context(), def, now.UnixMilli(), io.Discard)
			if err != nil || len(surfaces) != 1 {
				t.Fatalf("preview %s %s returned %d surfaces: %v", id, lang, len(surfaces), err)
			}
			sf := surfaces[0]
			if sf.Key == nil || *sf.Key != id || sf.CardKey != id || sf.CardTitle == "" || sf.CardSymbol == "" {
				t.Fatalf("incomplete %s metadata", id)
			}
			if def.DisplayName == nil || *def.DisplayName != sf.CardTitle || def.Symbol == nil || *def.Symbol != sf.CardSymbol {
				t.Fatalf("program identity differs from the bundled example for %s in %s", id, lang)
			}
			// Preview allocates a new surface ID every run. The client needs
			// stable preview identities isolated from the installed cards.
			sf.ID = "preview-" + id
			sf.ProgramName = *def.Name
			sf.Permissions = permissions
			catalog[lang] = append(catalog[lang], starter{id, sf})
		}
	}
	encoded, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	encoded = append(encoded, '\n')
	if *update {
		if err := os.WriteFile(snapshot, encoded, 0644); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := os.ReadFile(snapshot)
	if err != nil || !bytes.Equal(encoded, saved) {
		t.Fatal("starter previews have changed; run go generate ./server/internal/samples")
	}
}
