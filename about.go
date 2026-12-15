// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"net/url"
	"strings"

	"github.com/climit-cc/climit/event"
)

const climitURL = "https://climit.cc/"

type aboutDialog struct {
	title, description string
	links              []aboutLink
	selected, scroll   int
}

type aboutLink struct{ label, url string }

func (w *Workspace) openAbout() {
	title := "About '" + w.Definition.Title + "':"
	description := strings.TrimSpace(w.Definition.About)
	if description == "" {
		description = "Edit input and compare command outputs in this CLImit workspace."
	}
	repository := strings.TrimSpace(w.RepositoryURL)
	if u, err := url.Parse(repository); err != nil || u.Hostname() == "" ||
		(u.Scheme != "https" && u.Scheme != "http") {
		repository = ""
	}
	if w.Host != nil && w.Host.About != nil {
		w.Host.About(title, description, repository)
		return
	}
	var links []aboutLink
	if repository != "" {
		links = append(links, aboutLink{"[Project repository]", repository})
	}
	links = append(links, aboutLink{"[Visit climit.cc]", climitURL}, aboutLink{label: "[Close]"})
	w.about = &aboutDialog{title: title, description: description, links: links, selected: -1}
}

type aboutLayout struct {
	rect        Rect
	description []string
}

func (l aboutLayout) visible() int { return max(0, l.rect.H-3) }

func (l aboutLayout) linkRow(index int) int { return len(l.description) + 2*index }

func (d *aboutDialog) layout(width, height int) aboutLayout {
	w := min(width, 66)
	lines := append([]string{""}, strings.Split(Wrap(d.description, max(1, w-2)), "\n")...)
	lines = append(lines, "")
	layout := aboutLayout{description: lines}
	h := min(height, 4+layout.linkRow(len(d.links)-2))
	layout.rect = Rect{(width - w) / 2, (height - h) / 2, w, h}
	return layout
}

func (d *aboutDialog) limitScroll(layout aboutLayout) {
	total := layout.linkRow(len(d.links)-2) + 1
	d.scroll = min(max(0, d.scroll), max(0, total-layout.visible()))
}

// closeColumn is measured from the dialog's inside left edge.
func (d *aboutDialog) closeColumn(layout aboutLayout) int {
	return max(0, layout.rect.W-2-DisplayWidth(d.links[len(d.links)-1].label))
}

func (w *Workspace) renderAbout() string {
	d := w.about
	layout := d.layout(w.Width, w.Height)
	d.limitScroll(layout)
	rows := append([]string(nil), layout.description...)
	closeIndex := len(d.links) - 1
	for i, link := range d.links[:closeIndex] {
		if i > 0 {
			rows = append(rows, "")
		}
		rows = append(rows, button(link.label, d.selected == i, w.hover == (Focus{"about", i})))
	}
	c := NewCanvas(w.Width, w.Height)
	body := strings.Join(rows[d.scroll:min(len(rows), d.scroll+layout.visible())], "\n")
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
				row := layout.linkRow(d.selected)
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
	linkRow := row + d.scroll - len(layout.description)
	if row >= 0 && row < layout.visible() && linkRow >= 0 && linkRow%2 == 0 {
		i := linkRow / 2
		if i < last && col < DisplayWidth(d.links[i].label) {
			return i
		}
	}
	return -1
}
