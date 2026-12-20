package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// No draft, script, or preview output is sent to the API. These immutable
// archives contain only local tools, never an installation-specific Skill.
type previewArchive struct {
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
	Native bool   `json:"nativePNG"`
	path   string
}

type previewTools map[string]previewArchive

// ConfigurePreviewTools runs before serving. An installation can omit tools.
// Select only known platforms, and never resolve a path from a request.
func (h *Hosted) ConfigurePreviewTools(dir string) error {
	root, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, os.ErrNotExist) {
		h.tools = previewTools{}
		return nil
	}
	if err != nil {
		return err
	}
	catalog := previewTools{}
	for _, target := range []string{"darwin-arm64", "darwin-amd64", "linux-arm64", "linux-amd64"} {
		path := filepath.Join(root, target+".tar.gz")
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 40<<20 || info.Mode().Perm()&0022 != 0 {
			return fmt.Errorf("invalid preview archive for %s", target)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, err = io.Copy(hash, f)
		f.Close()
		if err != nil {
			return err
		}
		catalog[target] = previewArchive{SHA256: hex.EncodeToString(hash.Sum(nil)), Bytes: info.Size(), Native: strings.HasPrefix(target, "darwin-"), path: path}
	}
	h.tools = catalog
	return nil
}

func (s *Server) previewTool(w http.ResponseWriter, r *http.Request, _ *authInfo) {
	platform := r.PathValue("platform")
	if platform == "" {
		s.writeJSON(w, 200, map[string]any{"platforms": s.tools})
		return
	}
	file, ok := s.tools[platform]
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(file.path)
	if err != nil {
		http.Error(w, "preview tool unavailable", http.StatusServiceUnavailable)
		return
	}
	defer f.Close()
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="orbipin-preview-`+platform+`.tar.gz"`)
	w.Header().Set("Content-Length", fmt.Sprint(file.Bytes))
	if r.Method != http.MethodHead {
		_, _ = io.CopyN(w, f, file.Bytes)
	}
}
