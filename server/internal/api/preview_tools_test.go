package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewArchiveSelection(t *testing.T) {
	h := &Hosted{Server: &Server{}}
	dir := t.TempDir()
	if err := h.ConfigurePreviewTools(filepath.Join(dir, "not-installed")); err != nil {
		t.Fatal(err)
	}
	if len(h.tools) != 0 {
		t.Fatal("unexpected tool")
	}
	leak := filepath.Join(dir, "not-a-tool")
	os.WriteFile(leak, []byte("irrelevant"), 0600)
	good := filepath.Join(dir, "linux-amd64.tar.gz")
	if err := os.Symlink(leak, good); err != nil {
		t.Fatal(err)
	}
	if h.ConfigurePreviewTools(dir) == nil {
		t.Fatal("symlink accepted")
	}
	if err := os.Remove(good); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(good, []byte("fixture"), 0644)
	if err := h.ConfigurePreviewTools(dir); err != nil {
		t.Fatal(err)
	}
	if len(h.tools) != 1 || h.tools["linux-amd64"].Native {
		t.Fatal("wrong architecture or renderer")
	}
	for _, tt := range []struct {
		target string
		status int
	}{{"linux-amd64", 200}, {"darwin-arm64", 404}, {"../not-a-tool", 404}} {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("platform", tt.target)
		w := httptest.NewRecorder()
		h.previewTool(w, r, nil)
		if w.Code != tt.status || strings.Contains(w.Body.String(), "irrelevant") {
			t.Fatal(tt.target, w.Code)
		}
		if w.Code == 200 && !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("tool is cacheable")
		}
	}
}
