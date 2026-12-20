// Command orbipin-check runs a disposable preview or validates a JSON snapshot.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/orbipin/orbipin/server/internal/core"
	"github.com/orbipin/orbipin/server/internal/model"
	"github.com/orbipin/orbipin/server/internal/store"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintf(os.Stderr, "orbipin-check: %s\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("orbipin-check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	fixture := flags.String("fixture", "", "local JSON for now, event, state and mock HTTP responses")
	manifest := flags.String("manifest", "", "program manifest (no network beyond mock responses)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: orbipin-check [--fixture FILE] [--manifest FILE] program.js|view.json|-")
		fmt.Fprintln(stderr, "Read a local module or JSON, or use - for stdin. Writes a surfaces JSON object to stdout.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return errors.New("expected one input path")
	}
	var p core.Preview
	if *fixture != "" {
		raw, err := readInput(*fixture, nil, 2<<20)
		if err != nil {
			return err
		}
		if err := object(raw, &p); err != nil {
			return fmt.Errorf("fixture: %w", err)
		}
	}
	now := model.NowMs()
	if p.Now != "" {
		ms, err := model.ParseTime(p.Now)
		if err != nil {
			return errors.New("fixture.now must be an RFC 3339 timestamp")
		}
		now = ms
	}
	name := flags.Arg(0)
	raw, err := readInput(name, stdin, 8<<20)
	if err != nil {
		return err
	}
	var surfaces []model.Surface
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".json" || ((name == "-" || ext == "") && (raw[0] == '{' || raw[0] == '[')) {
		if *manifest != "" {
			return errors.New("--manifest is only for JavaScript")
		}
		surfaces, err = checkJSON(raw, now)
	} else {
		source := string(raw)
		program := model.ProgramInput{Source: &source}
		if *manifest != "" {
			data, err := readInput(*manifest, nil, 128<<10)
			if err != nil {
				return err
			}
			var spec struct {
				Name        *string               `json:"name"`
				SourceFile  string                `json:"sourceFile"`
				Permissions *model.Permissions    `json:"permissions"`
				Triggers    *[]model.TriggerInput `json:"triggers"`
			}
			if err := object(data, &spec); err != nil {
				return fmt.Errorf("manifest: %w", err)
			}
			program.Name, program.Permissions, program.Triggers = spec.Name, spec.Permissions, spec.Triggers
		}
		surfaces, err = p.Run(ctx, program, now, stderr)
	}
	if err != nil {
		return err
	}
	if len(surfaces) == 0 {
		fmt.Fprintln(stderr, "orbipin-check: no surfaces published")
	}
	out := json.NewEncoder(stdout)
	out.SetEscapeHTML(false)
	return out.Encode(map[string]any{"surfaces": surfaces})
}

func readInput(name string, stdin io.Reader, limit int64) ([]byte, error) {
	if name != "-" {
		file, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		stdin = file
	}
	if stdin == nil {
		return nil, errors.New("use stdin only for the program or JSON document")
	}
	b, err := io.ReadAll(io.LimitReader(stdin, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s exceeds %d bytes", name, limit)
	}
	b = bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))
	if len(b) == 0 || !utf8.Valid(b) {
		return nil, fmt.Errorf("%s must contain UTF-8 text", name)
	}
	return b, nil
}

func object(raw []byte, dst any) error {
	if len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) {
		return errors.New("expected a single JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}

func checkJSON(raw []byte, now int64) ([]model.Surface, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, err
	}
	var items []json.RawMessage
	switch {
	case top["surfaces"] != nil:
		if err := json.Unmarshal(top["surfaces"], &items); err != nil || items == nil {
			return nil, errors.New("surfaces must be an array")
		}
	case top["view"] != nil:
		items = []json.RawMessage{raw}
	default:
		title := "Preview"
		one, err := json.Marshal(model.SurfaceInput{View: raw, Title: &title})
		if err != nil {
			return nil, err
		}
		items = []json.RawMessage{one}
	}
	if len(items) > store.MaxSurfaces {
		return nil, store.ErrSurfaceLimit
	}
	out := make([]model.Surface, 0, len(items))
	seen := map[string]bool{}
	for i, item := range items {
		sf, err := core.PreviewSurface(item, now)
		if err != nil {
			return nil, fmt.Errorf("surfaces[%d]: %w", i, err)
		}
		if seen[sf.ID] {
			return nil, fmt.Errorf("surfaces[%d]: duplicate ID", i)
		}
		seen[sf.ID] = true
		out = append(out, sf)
	}
	return out, nil
}
