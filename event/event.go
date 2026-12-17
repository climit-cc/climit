// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

// Package event describes input to a terminal or browser controller.
package event

import (
	tea "charm.land/bubbletea/v2"
	"github.com/yaml/bubbles/v2/cursor"
)

type Command func() any

type Key tea.KeyPressMsg

func (k Key) String() string { return tea.KeyPressMsg(k).String() }

type (
	Paste   struct{ Content string }
	Size    struct{ Width, Height int }
	Resume  struct{}
	Blur    struct{}
	Pointer struct {
		X, Y   int
		Button tea.MouseButton
		Kind   PointerKind
		Mod    tea.KeyMod
	}
)
type PointerKind int

const (
	Press PointerKind = iota
	Release
	Motion
	Wheel
)

const (
	NoButton  = tea.MouseNone
	Left      = tea.MouseLeft
	WheelDown = tea.MouseWheelDown
	WheelUp   = tea.MouseWheelUp
)

func IsBlink(msg any) bool   { _, ok := msg.(cursor.BlinkMsg); return ok }
func IsQuit(msg any) bool    { _, ok := msg.(tea.QuitMsg); return ok }
func IsSuspend(msg any) bool { _, ok := msg.(tea.SuspendMsg); return ok }

// Decode translates terminal input while preserving application messages.
func Decode(msg any) any {
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		return Key(v)
	case tea.PasteMsg:
		return Paste{v.Content}
	case tea.WindowSizeMsg:
		return Size{v.Width, v.Height}
	case tea.ResumeMsg:
		return Resume{}
	case tea.BlurMsg:
		return Blur{}
	case tea.MouseMsg:
		m := v.Mouse()
		kind := Press
		switch v.(type) {
		case tea.MouseReleaseMsg:
			kind = Release
		case tea.MouseMotionMsg:
			kind = Motion
		case tea.MouseWheelMsg:
			kind = Wheel
		}
		return Pointer{m.X, m.Y, m.Button, kind, m.Mod}
	default:
		return msg
	}
}

// Native preserves the original key and mouse information for terminal widgets.
func Native(msg any) tea.Msg {
	switch v := msg.(type) {
	case Key:
		return tea.KeyPressMsg(v)
	case Paste:
		return tea.PasteMsg{Content: v.Content}
	case Size:
		return tea.WindowSizeMsg{Width: v.Width, Height: v.Height}
	case Pointer:
		m := tea.Mouse{X: v.X, Y: v.Y, Mod: v.Mod, Button: v.Button}
		switch v.Kind {
		case Release:
			return tea.MouseReleaseMsg(m)
		case Motion:
			return tea.MouseMotionMsg(m)
		case Wheel:
			return tea.MouseWheelMsg(m)
		default:
			return tea.MouseClickMsg(m)
		}
	default:
		return msg
	}
}

func FromCommand(cmd tea.Cmd) Command {
	if cmd == nil {
		return nil
	}
	return func() any { return cmd() }
}

func ToCommand(cmd Command) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg { return cmd() }
}

const (
	KeyBackspace = tea.KeyBackspace
	KeyUp        = tea.KeyUp
	KeyDown      = tea.KeyDown
	KeyHome      = tea.KeyHome
	KeyEnd       = tea.KeyEnd
	KeyEnter     = tea.KeyEnter
	KeyEscape    = tea.KeyEscape
	KeyF1        = tea.KeyF1
	KeyF2        = tea.KeyF2
	KeyF3        = tea.KeyF3
	KeyF5        = tea.KeyF5
	KeyF6        = tea.KeyF6
	KeyF7        = tea.KeyF7
	KeyPgDown    = tea.KeyPgDown
	KeyPgUp      = tea.KeyPgUp
	KeySpace     = tea.KeySpace
	KeyTab       = tea.KeyTab
	ModAlt       = tea.ModAlt
	ModCtrl      = tea.ModCtrl
	ModShift     = tea.ModShift
)
