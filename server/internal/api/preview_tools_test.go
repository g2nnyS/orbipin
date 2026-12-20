package api

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func previewRequest(h *Hosted, method, platform string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/", nil)
	r.SetPathValue("platform", platform)
	w := httptest.NewRecorder()
	h.previewTool(w, r, nil)
	return w
}

func TestPreviewExecutables(t *testing.T) {
	h := &Hosted{Server: &Server{}}
	dir := t.TempDir()
	if err := h.ConfigurePreviewTools(filepath.Join(dir, "not-installed")); err != nil || len(h.tools) != 0 {
		t.Fatal("missing optional tools", err)
	}
	files := map[string]string{
		"darwin-arm64": "orbipin-preview", "darwin-amd64": "orbipin-preview",
		"linux-arm64": "orbipin-preview", "linux-amd64": "orbipin-preview",
		"windows-arm64": "orbipin-preview.exe", "windows-amd64": "orbipin-preview.exe",
	}
	for platform, filename := range files {
		if err := os.Mkdir(filepath.Join(dir, platform), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, platform, filename), []byte(platform), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.ConfigurePreviewTools(dir); err != nil {
		t.Fatal(err)
	}
	w := previewRequest(h, "GET", "")
	var manifest struct {
		Platforms map[string]previewBinary `json:"platforms"`
	}
	if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" ||
		json.Unmarshal(w.Body.Bytes(), &manifest) != nil || len(manifest.Platforms) != len(files) ||
		strings.Contains(w.Body.String(), "nativePNG") || strings.Contains(w.Body.String(), dir) {
		t.Fatal("unexpected platform manifest", w.Body)
	}
	for platform, filename := range files {
		file := manifest.Platforms[platform]
		if file.Filename != filename || !file.PNG || file.Bytes != int64(len(platform)) || file.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(platform))) {
			t.Fatal("bad preview metadata", platform, file)
		}
		for _, method := range []string{"GET", "HEAD"} {
			w := previewRequest(h, method, platform)
			if w.Code != 200 || w.Header().Get("Content-Disposition") != `attachment; filename="`+filename+`"` ||
				w.Header().Get("Content-Type") != "application/octet-stream" || w.Header().Get("Content-Length") != fmt.Sprint(len(platform)) ||
				w.Header().Get("Cache-Control") != "private, no-store" || method == "GET" && w.Body.String() != platform || method == "HEAD" && w.Body.Len() != 0 {
				t.Fatal(method, platform, w.Code, w.Header())
			}
		}
	}
	for _, target := range []string{"linux-386", "../not-a-tool", "darwin-arm64.tar.gz"} {
		if w := previewRequest(h, "GET", target); w.Code != 404 {
			t.Fatal(target, w.Code)
		}
	}
}

func TestPreviewRejectsLinks(t *testing.T) {
	for _, component := range []string{"directory", "executable"} {
		t.Run(component, func(t *testing.T) {
			h := &Hosted{Server: &Server{}}
			dir := t.TempDir()
			const platform = "linux-amd64"
			folder := filepath.Join(dir, platform)
			file := filepath.Join(folder, "orbipin-preview")
			if err := os.Mkdir(folder, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("fixture"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := h.ConfigurePreviewTools(dir); err != nil {
				t.Fatal(err)
			}
			// A relative link inside the root could still point to the very
			// same inode. Both the catalog and downloads must reject it.
			name := file
			if component == "directory" {
				name = folder
			}
			if err := os.Rename(name, name+".old"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Base(name)+".old", name); err != nil {
				t.Fatal(err)
			}
			if w := previewRequest(h, "GET", platform); w.Code != 503 || strings.Contains(w.Body.String(), "fixture") {
				t.Fatal("served a link after startup")
			}
			if h.ConfigurePreviewTools(dir) == nil {
				t.Fatal("catalog accepted a link")
			}
		})
	}
}
