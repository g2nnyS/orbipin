package preview

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orbipin/orbipin/server/internal/model"
)

func TestOfflineFrames(t *testing.T) {
	d := t.TempDir()
	sf := model.Surface{View: json.RawMessage(`{"version":2,"root":{"type":"text","text":"下一节课"},"variants":{"widgetSmall":{"type":"text","maxLines":1,"text":"This title is intentionally far too wide to fit in a small widget"},"islandCompactLeading":{"type":"symbol","name":"timer"},"islandCompactTrailing":{"type":"text","text":"25:00","style":"caption"}}}`), Presentations: []string{"widget", "live_activity"}}
	if err := Write(d, []model.Surface{sf}, time.Unix(0, 0), "both", model.Notification{Title: "课程取消", Body: "下午的课程取消了"}); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(d, "images", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var manifest struct {
		Frames      []shot
		Approximate bool
	}
	if err := json.Unmarshal(read("manifest.json"), &manifest); err != nil || !manifest.Approximate {
		t.Fatal(err)
	}
	if _, err := png.DecodeConfig(bytes.NewReader(read("overview.png"))); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, f := range manifest.Frames {
		found[f.Target] = true
		cfg, err := png.DecodeConfig(bytes.NewReader(read(f.File)))
		if err != nil || cfg.Width != f.Width || cfg.Height != f.Height {
			t.Fatal(f, err)
		}
		if f.Target == "widgetSmall" && !strings.Contains(strings.Join(f.Warnings, " "), "truncate") {
			t.Fatal("expected truncation warning")
		}
		if f.Target == "islandCompactLeading" && len(f.Warnings) != 0 {
			t.Fatal(f.Warnings)
		}
		if f.Target == "notification" && len(f.Warnings) != 0 {
			t.Fatal(f.Warnings)
		}
	}
	for _, key := range []string{"islandCompactLeading", "notification", "widgetSmall", "lockScreen"} {
		if !found[key] {
			t.Fatal(key)
		}
	}
	if bytes.Equal(read("01-widgetMedium-light.png"), read("01-widgetMedium-dark.png")) {
		t.Fatal("light and dark frames identical")
	}
	if !strings.Contains(FontLicense, "SIL OPEN FONT LICENSE") {
		t.Fatal("missing font license")
	}
}
