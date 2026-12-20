package skills

import (
	_ "embed"
	"strings"
)

//go:embed SKILL.md
var Template string

func Render(baseURL string) string {
	return render(baseURL, "Use the agent token provided by the user as `ORBIPIN_TOKEN`.")
}

// RenderPrivate is served only after validating the individual Agent link.
func RenderPrivate(baseURL, token string) string {
	return render(baseURL, "For this private installation, use `"+token+"` as `ORBIPIN_TOKEN`.")
}

func render(baseURL, credentials string) string {
	baseURL = strings.TrimRight(baseURL, "/")
	return strings.NewReplacer(
		"{{ORBIPIN_URL}}", baseURL,
		"{{ORBIPIN_API}}", baseURL+"/api/v1",
		"{{ORBIPIN_AUTH}}", credentials,
	).Replace(Template)
}
