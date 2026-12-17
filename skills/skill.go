package skills

import (
	_ "embed"
	"strings"
)

//go:embed SKILL.md
var Template string

// Render substitutes the server URL into the embedded SKILL.md.
func Render(baseURL string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	api := baseURL + "/api/v1"
	out := strings.ReplaceAll(Template, "{{ORBIPIN_URL}}", baseURL)
	out = strings.ReplaceAll(out, "{{ORBIPIN_API}}", api)
	return out
}
