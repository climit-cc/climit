// Copyright 2026 The CLImit Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/climit-cc/climit/event"
)

// A Controller updates application state and provides its terminal content.
// Commands run outside the event loop. Their results return to Handle.
type Controller interface {
	Init() Command
	Handle(any) Command
	Screen() Screen
}

type Command = event.Command

type Screen struct {
	Content string
	Mouse   bool
}

type programModel struct{ Controller }

func (m programModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m, event.ToCommand(m.Handle(event.Decode(msg)))
}

func (m programModel) Init() tea.Cmd { return event.ToCommand(m.Controller.Init()) }

func (m programModel) View() tea.View {
	screen := m.Screen()
	view := tea.NewView(screen.Content)
	view.AltScreen = true
	if screen.Mouse {
		view.MouseMode = tea.MouseModeCellMotion
	}
	return view
}

func RunTerminal(controller Controller) error {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("TUI requires a controlling terminal: %w", err)
	}
	defer tty.Close()
	_, err = tea.NewProgram(programModel{controller}, tea.WithInput(tty), tea.WithOutput(tty)).Run()
	return err
}

// BrowserScreen runs on browser-provided streams and accepts external events.
type BrowserScreen struct{ program *tea.Program }

func (s *BrowserScreen) Run() error {
	_, err := s.program.Run()
	return err
}

func (s *BrowserScreen) Send(msg any) { s.program.Send(event.Native(msg)) }

func NewBrowserScreen(controller Controller, input io.Reader, output io.Writer, width, height int) *BrowserScreen {
	return &BrowserScreen{tea.NewProgram(programModel{controller}, tea.WithInput(input), tea.WithOutput(output),
		tea.WithoutSignalHandler(), tea.WithColorProfile(colorprofile.TrueColor),
		tea.WithEnvironment([]string{"TERM=xterm-256color", "COLORTERM=truecolor"}), tea.WithWindowSize(width, height))}
}

func Batch(commands ...Command) Command {
	native := make([]tea.Cmd, len(commands))
	for i, c := range commands {
		native[i] = event.ToCommand(c)
	}
	return event.FromCommand(tea.Batch(native...))
}

func After(delay time.Duration, eventAt func(time.Time) any) Command {
	return event.FromCommand(tea.Tick(delay, func(t time.Time) tea.Msg { return eventAt(t) }))
}

func RunProcess(process *exec.Cmd, done func(error) any) Command {
	return event.FromCommand(tea.ExecProcess(process, func(err error) tea.Msg { return done(err) }))
}
func Quit() any    { return tea.Quit() }
func Suspend() any { return tea.Suspend() }
func EditFile(path string, done func(error) any) Command {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vim"
	}
	return RunProcess(exec.Command("sh", "-c", editor+" \"$1\"", "editor", path), done)
}
