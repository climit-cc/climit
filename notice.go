// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"time"

	"charm.land/lipgloss/v2"
	"github.com/climit-cc/climit/internal/ys"
)

// Notice displays an expiring message. Each new message restarts the fade.
type Notice struct {
	Text       string
	generation int
	stage      int
}

type NoticeTick int

func (n *Notice) Show(text string) Command {
	*n = Notice{Text: text, generation: n.generation + 1}
	return n.tick(time.Second)
}

func (n Notice) tick(delay time.Duration) Command {
	return After(delay, func(time.Time) any { return NoticeTick(n.generation) })
}

var advanceNotice = ys.Function("climit.feedback", "advance-notice")

func (n *Notice) Advance(tick NoticeTick) Command {
	stage := advanceNotice(n.Text, n.generation, int(tick), n.stage)
	if stage == nil {
		return nil
	}
	n.stage = ys.Int(stage)
	if n.stage == 4 {
		n.Text = ""
		return nil
	}
	return n.tick(time.Second / 3)
}

func (n Notice) View() string {
	style := lipgloss.NewStyle()
	switch n.stage {
	case 0:
		style = style.Bold(true).Foreground(lipgloss.Color("226"))
	case 1:
		style = style.Foreground(lipgloss.Color("226"))
	case 3:
		style = style.Foreground(lipgloss.Color("244"))
	}
	return style.Render(n.Text)
}
