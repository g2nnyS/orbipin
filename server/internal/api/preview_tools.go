package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// These executables contain no installation-specific credentials or user data.
type previewBinary struct {
	Filename string `json:"filename"`
	SHA256   string `json:"sha256"`
	Bytes    int64  `json:"bytes"`
	PNG      bool   `json:"png"`
	root     string
	platform string
	info     os.FileInfo
}

type previewTools map[string]previewBinary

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
	for _, platform := range []string{"darwin-arm64", "darwin-amd64", "linux-arm64", "linux-amd64", "windows-arm64", "windows-amd64"} {
		file := previewBinary{root: root, platform: platform, Filename: "orbipin-preview", PNG: true}
		if strings.HasPrefix(platform, "windows-") {
			file.Filename += ".exe"
		}
		f, info, err := file.open()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, err = io.CopyN(hash, f, info.Size())
		f.Close()
		if err != nil {
			return err
		}
		file.info, file.Bytes, file.SHA256 = info, info.Size(), hex.EncodeToString(hash.Sum(nil))
		catalog[platform] = file
	}
	h.tools = catalog
	return nil
}

// Recheck both path components on every open, including after startup.
// os.Root also prevents a concurrent link swap from escaping the tool root.
func (b previewBinary) open() (*os.File, os.FileInfo, error) {
	root, err := os.OpenRoot(b.root)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	dir, err := root.Lstat(b.platform)
	if err != nil {
		return nil, nil, err
	}
	if !dir.IsDir() || dir.Mode().Perm()&0022 != 0 {
		return nil, nil, fmt.Errorf("invalid preview directory for %s", b.platform)
	}
	path := filepath.Join(b.platform, b.Filename)
	info, err := root.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 40<<20 || info.Mode().Perm()&0022 != 0 {
		return nil, nil, fmt.Errorf("invalid preview executable for %s", b.platform)
	}
	if b.info != nil && (!os.SameFile(b.info, info) || b.Bytes != info.Size() || !b.info.ModTime().Equal(info.ModTime())) {
		return nil, nil, fmt.Errorf("changed preview executable for %s", b.platform)
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, nil, err
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, nil, fmt.Errorf("replaced preview executable for %s", b.platform)
	}
	return f, info, nil
}

func (s *Server) previewTool(w http.ResponseWriter, r *http.Request, _ *authInfo) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	platform := r.PathValue("platform")
	if platform == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]previewTools{"platforms": s.tools})
		return
	}
	file, ok := s.tools[platform]
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, _, err := file.open()
	if err != nil {
		http.Error(w, "preview tool unavailable", http.StatusServiceUnavailable)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file.Filename+`"`)
	w.Header().Set("Content-Length", fmt.Sprint(file.Bytes))
	if r.Method != http.MethodHead {
		_, _ = io.CopyN(w, f, file.Bytes)
	}
}
