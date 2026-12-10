// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"strings"

	"github.com/climit-cc/climit/internal/ys"
	"github.com/glojurelang/glojure/pkg/lang"
)

var renderPreview = ys.Function("climit.dialogs", "preview")
var previewWrap = lang.NewFnFunc2(func(text, width any) any { return Wrap(text.(string), ys.Int(width)) })

func (w *Workspace) Preview(title, body, prompt string, plain bool) string {
	dialog := lang.NewFnFunc2(func(title, text any) any {
		return Dialog(w.Width, w.Height, title.(string), text.(string))
	})
	result := renderPreview(title, body, prompt, plain, w.Width, w.Height, w.Scroll, previewWrap, dialog)
	w.Scroll = ys.Int(ys.Item(result, 1))
	return ys.Item(result, 0).(string)
}

var dismissPreview = ys.Function("climit.dialogs", "dismiss-preview?")
var displayColumns = lang.NewFnFunc1(func(text any) any { return DisplayWidth(text.(string)) })

func DismissPreview(content string, width, xpos, ypos int) bool {
	lines := strings.Split(content, "\n")
	for i := range lines {
		lines[i] = PlainText(lines[i])
	}
	return dismissPreview(ys.Strings(lines), width, xpos, ypos, displayColumns).(bool)
}

func ConfigErrorHeading(width int, message string) string {
	return Paragraph(
		"Invalid configuration\n\n"+message+
			"\n\nRe-edit the file or discard changes and keep the previous settings.", max(20, width-4))
}

func ConfigErrorView(width int, message string, discard bool) string {
	buttons := []string{"[Re-edit]", "[Discard]"}
	selected := 0
	if discard {
		selected = 1
	}
	buttons[selected] = ControlLabel(buttons[selected], false, true)
	return ConfigErrorHeading(width, message) + "\n\n" + strings.Join(buttons, "  ") +
		"\n\nTab: select  Enter: confirm  R: re-edit  D: discard"
}
