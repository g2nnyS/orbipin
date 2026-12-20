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
	text := func(en, cn string) string {
		if language == "zh" {
			return cn
		}
		return en
	}
	var source, title, symbol, behavior string
	labels := make(map[string]string)
	var triggers []model.TriggerInput
	action := func(id, label string) {
		labels[id] = label
		triggers = append(triggers, model.TriggerInput{Kind: "action", Config: map[string]any{"actionId": id}})
	}
	switch id {
	case "focus":
		source, title, symbol = focus, text("Focus timer", "专注计时"), "timer"
		behavior = text("Starts a 25-minute countdown and ends the Live Activity when time is up.", "开始 25 分钟倒计时，到时结束实时活动。")
		action("stop", text("End the current session early", "提前结束本次专注"))
	case "counter":
		source, title, symbol = counter, text("Counter", "计数器"), "number"
		behavior = text("Keeps one count across your devices.", "在设备间同步计数。")
		action("increment", text("Add one", "计数加一"))
		action("reset", text("Clear the count", "清空计数"))
	case "checklist":
		source, title, symbol = checklist, text("Before you go", "出门清单"), "checklist"
		behavior = text("Shows “All set” when all three items are checked.", "三件物品都勾选后显示「齐了」。")
		action("toggle", text("Check or uncheck an item", "勾选或取消勾选"))
	default:
		return model.ProgramInput{}, false
	}
	source = "const zh = " + strconv.FormatBool(language == "zh") + ";\n\n" + source
	name := "starter-" + id
	permissions := model.DefaultPermissions()
	permissions.State = id != "focus"
	return model.ProgramInput{
		Name: &name, DisplayName: &title, Symbol: &symbol,
		Behaviors: &[]string{behavior}, Actions: &labels,
		Source: &source, Permissions: &permissions, Triggers: &triggers,
	}, true
}
