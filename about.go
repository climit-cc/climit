// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"net/url"
	"strings"

	"github.com/climit-cc/climit/event"
)

const climitURL = "https://climit.cc/"

type aboutDialog struct {
	title            string
	body             []aboutLine
	links            []aboutLink
	selected, scroll int
}

type aboutLink struct{ label, url string }
type aboutLine struct {
	text string
	link int
}

func (w *Workspace) openAbout() {
	description := strings.TrimSpace(w.Definition.About)
	title, repository := "", ""
	if description == "" {
		title = "About '" + w.Definition.Title + "':"
		description = "Edit input and compare command outputs in this CLImiT workspace."
		repository = aboutURL(strings.TrimSpace(w.RepositoryURL))
	}
	if w.Host != nil && w.Host.About != nil {
		w.Host.About(title, description, repository)
		return
	}
	d := &aboutDialog{title: title, selected: -1}
	for _, text := range strings.Split(description, "\n") {
		if title == "" {
			target := strings.TrimPrefix(strings.TrimSpace(text), "* ")
			if target = aboutURL(target); target != "" {
				d.addLink(text, target)
				continue
			}
		}
		d.body = append(d.body, aboutLine{text: text, link: -1})
	}
	if title != "" {
		d.body = append(d.body, aboutLine{link: -1})
		if repository != "" {
			d.addLink("[Project repository]", repository)
			d.body = append(d.body, aboutLine{link: -1})
		}
		d.addLink("[Visit climit.cc]", climitURL)
	}
	d.links = append(d.links, aboutLink{label: "[Close]"})
	w.about = d
}

func aboutURL(text string) string {
	u, err := url.Parse(text)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") ||
		u.Hostname() == "" || len(strings.Fields(text)) != 1 {
		return ""
	}
	return text
}

func (d *aboutDialog) addLink(label, target string) {
	d.body = append(d.body, aboutLine{text: label, link: len(d.links)})
	d.links = append(d.links, aboutLink{label, target})
}

type aboutLayout struct {
	rect     Rect
	rows     []aboutLine
	linkRows []int
}

func (l aboutLayout) visible() int { return max(0, l.rect.H-3) }

func (d *aboutDialog) layout(width, height int) aboutLayout {
	w := min(width, 66)
	var layout aboutLayout
	for _, line := range d.body {
		wrapped := ""
		if line.link >= 0 {
			layout.linkRows = append(layout.linkRows, len(layout.rows))
			wrapped = WrapOutput(line.text, max(1, w-2))
		} else {
			wrapped = Wrap(line.text, max(1, w-2))
		}
		for _, text := range strings.Split(wrapped, "\n") {
			layout.rows = append(layout.rows, aboutLine{text: text, link: line.link})
		}
	}
	h := min(height, 3+len(layout.rows))
	layout.rect = Rect{(width - w) / 2, (height - h) / 2, w, h}
	return layout
}

func (d *aboutDialog) limitScroll(layout aboutLayout) {
	d.scroll = min(max(0, d.scroll), max(0, len(layout.rows)-layout.visible()))
}

// closeColumn is measured from the dialog's inside left edge.
func (d *aboutDialog) closeColumn(layout aboutLayout) int {
	return max(0, layout.rect.W-2-DisplayWidth(d.links[len(d.links)-1].label))
}

func (w *Workspace) renderAbout() string {
	d := w.about
	layout := d.layout(w.Width, w.Height)
	d.limitScroll(layout)
	var rows []string
	closeIndex := len(d.links) - 1
	for _, row := range layout.rows[d.scroll:min(len(layout.rows), d.scroll+layout.visible())] {
		text := row.text
		if row.link >= 0 {
			text = button(text, d.selected == row.link, w.hover == (Focus{"about", row.link}))
		}
		rows = append(rows, text)
	}
	c := NewCanvas(w.Width, w.Height)
	body := strings.Join(rows, "\n")
	closeColumn := d.closeColumn(layout)
	title := Clip(d.title, max(0, closeColumn-1), "")
	heading := Title(title) + strings.Repeat(" ", closeColumn-DisplayWidth(title)) +
		button(d.links[closeIndex].label, d.selected == closeIndex,
			w.hover == (Focus{"about", closeIndex}))
	c.Frame(layout.rect, heading, body, true, false)
	return c.String()
}

func (w *Workspace) activateAbout(index int) Command {
	link := w.about.links[index]
	w.about = nil
	w.hover = Focus{}
	if link.url != "" {
		return w.OpenURL(link.url, OpenBrowser)
	}
	return nil
}

func (w *Workspace) handleAbout(msg any) (Command, bool) {
	d := w.about
	switch v := msg.(type) {
	case event.Key:
		w.hover = Focus{}
		layout := d.layout(w.Width, w.Height)
		switch v.String() {
		case "esc", "ctrl+c":
			w.about = nil
		case "tab", "shift+tab":
			count := len(d.links)
			if v.String() == "tab" {
				d.selected = (d.selected + 1) % count
			} else if d.selected <= 0 {
				d.selected = count - 1
			} else {
				d.selected--
			}
			if d.selected < count-1 {
				row := layout.linkRows[d.selected]
				d.scroll = min(row, max(d.scroll, row-layout.visible()+1))
			}
		case "up":
			d.scroll--
		case "down":
			d.scroll++
		case "pgup":
			d.scroll -= layout.visible()
		case "pgdown":
			d.scroll += layout.visible()
		case "enter", "space":
			if d.selected >= 0 {
				return w.activateAbout(d.selected), true
			}
		}
		d.limitScroll(layout)
	case event.Pointer:
		w.hover = Focus{}
		if !w.Settings.Mouse {
			return nil, true
		}
		layout := d.layout(w.Width, w.Height)
		d.limitScroll(layout)
		r := layout.rect
		switch v.Kind {
		case event.Wheel:
			if v.Button == event.WheelUp {
				d.scroll--
			} else if v.Button == event.WheelDown {
				d.scroll++
			}
			d.limitScroll(layout)
		case event.Press, event.Motion:
			if !r.Contains(v.X, v.Y) {
				if v.Kind == event.Press && v.Button == event.Left {
					w.about = nil
				}
				return nil, true
			}
			if i := d.hit(layout, v.X, v.Y); i >= 0 {
				if v.Kind == event.Press && v.Button == event.Left {
					return w.activateAbout(i), true
				}
				if v.Kind == event.Motion && v.Button == event.NoButton {
					w.hover = Focus{"about", i}
				}
			}
		}
	case event.Paste, BrowserAction:
	default:
		return nil, false
	}
	return nil, true
}

func (d *aboutDialog) hit(layout aboutLayout, x, y int) int {
	r := layout.rect
	col := x - r.X - 1
	if col < 0 || col >= r.W-2 {
		return -1
	}
	last := len(d.links) - 1
	if y == r.Y+1 && col >= d.closeColumn(layout) {
		return last
	}
	row := y - r.Y - 2
	if row >= 0 && row < layout.visible() && row+d.scroll < len(layout.rows) {
		line := layout.rows[row+d.scroll]
		if col < DisplayWidth(line.text) {
			return line.link
		}
	}
	return -1
}
