// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import "strings"

func (w *Workspace) Preview(title, body, prompt string, plain bool) string {
	if strings.HasPrefix(body, "http") && strings.Contains(body, "#session=v1.") {
		lines := strings.Split(Wrap(body, max(10, w.Width-4)), "\n")
		height := max(1, w.Height-4)
		w.Scroll = min(max(0, w.Scroll), max(0, len(lines)-height))
		return title + "\n\n" + strings.Join(lines[w.Scroll:min(len(lines), w.Scroll+height)], "\n") + "\nUp/Down: scroll  Esc: close"
	}

	if !plain {
		body = Wrap(body, max(10, w.Width-8))
	}
	if prompt != "" {
		body = prompt + "\n\n" + body
	}
	return Dialog(w.Width, w.Height, title, body)
}

func DismissPreview(content string, width, xpos, ypos int) bool {
	lines := strings.Split(content, "\n")
	left, right, top, bottom := width, 0, len(lines), -1
	for y, rendered := range lines {
		line := PlainText(rendered)
		if strings.TrimSpace(line) == "" {
			continue
		}
		x := DisplayWidth(line) - DisplayWidth(strings.TrimLeft(line, " "))
		left = min(left, x)
		right = max(right, DisplayWidth(strings.TrimRight(line, " ")))
		top = min(top, y)
		bottom = max(bottom, y)
	}
	if xpos < left || xpos >= right || ypos < top || ypos > bottom {
		return true
	}
	if ypos >= 0 && ypos < len(lines) {
		line := PlainText(lines[ypos])
		if index := strings.LastIndex(line, "[Close]"); index >= 0 {
			x := DisplayWidth(line[:index])
			if xpos >= x && xpos < x+7 {
				return true
			}
		}
	}
	return false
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
