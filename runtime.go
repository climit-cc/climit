// Copyright 2026 The CLImiT Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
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

type programModel struct {
	Controller
	pointer *terminalPointer
	glyphs  *inputGlyphProbe
}

type terminalPointer struct {
	hovered     func() bool
	hand, reset string
	pending     string
	shown, used bool
}

func (p *terminalPointer) update(msg tea.Msg) tea.Cmd {
	// Let Bubble Tea write one shape change before queuing another.
	if raw, ok := msg.(tea.RawMsg); ok && raw.Msg == p.pending {
		p.pending = ""
	}
	hovered := p.hovered()
	if p.pending != "" || hovered == p.shown {
		return nil
	}
	p.shown, p.used = hovered, true
	p.pending = p.reset
	if hovered {
		p.pending = p.hand
	}
	return tea.Raw(p.pending)
}

func (m programModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.glyphs != nil && m.glyphs.handle(msg) {
		return m, nil
	}
	cmd := event.ToCommand(m.Handle(event.Decode(msg)))
	if m.pointer != nil {
		cmd = tea.Batch(cmd, m.pointer.update(msg))
	}
	return m, tea.Batch(cmd, m.glyphs.query())
}

func (m programModel) Init() tea.Cmd {
	return tea.Batch(event.ToCommand(m.Controller.Init()), m.glyphs.query())
}

func (m programModel) View() tea.View {
	screen := m.Screen()
	view := tea.NewView(screen.Content)
	view.AltScreen = true
	if screen.Mouse {
		view.MouseMode = tea.MouseModeCellMotion
		if m.pointer != nil {
			view.MouseMode = tea.MouseModeAllMotion
			view.ReportFocus = true
		}
	}
	return view
}

func RunTerminal(controller Controller) error {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("TUI requires a controlling terminal: %w", err)
	}
	defer tty.Close()
	model := programModel{Controller: controller}
	if input, ok := controller.(interface {
		loadTerminalInputIcons()
		probeInputGlyphs() bool
		useDetectedInputGlyphs()
	}); ok {
		input.loadTerminalInputIcons()
		model.glyphs = &inputGlyphProbe{enable: input.useDetectedInputGlyphs, auto: input.probeInputGlyphs}
	}
	if hover, ok := controller.(interface{ pointerHovered() bool }); ok {
		hand, reset := "pointer", ""
		if os.Getenv("XTERM_VERSION") != "" {
			hand, reset = "hand2", "xterm"
		}
		model.pointer = &terminalPointer{
			hovered: hover.pointerHovered,
			hand:    ansi.SetPointerShape(hand),
			reset:   ansi.SetPointerShape(reset),
		}
		defer func() {
			if model.pointer.used {
				_, _ = io.WriteString(tty, model.pointer.reset)
			}
		}()
	}
	_, err = tea.NewProgram(model, tea.WithInput(tty), tea.WithOutput(tty)).Run()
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
	return &BrowserScreen{tea.NewProgram(programModel{Controller: controller}, tea.WithInput(input), tea.WithOutput(output),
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
	return editFileAtLine(path, 0, done)
}

func editFileAtLine(path string, line int, done func(error) any) Command {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vim"
	}
	return RunProcess(editorProcess(editor, path, line), done)
}

func editorProcess(editor, path string, line int) *exec.Cmd {
	editor = strings.TrimSpace(editor)
	if line > 0 && editor != "" {
		end := strings.IndexAny(editor, " \t\r\n")
		if quote := editor[0]; quote == '\'' || quote == '"' {
			if i := strings.IndexByte(editor[1:], quote); i >= 0 {
				end = i + 2
			}
		}
		if end < 0 {
			end = len(editor)
		}
		program := strings.Trim(editor[:end], "'\"")
		switch filepath.Base(program) {
		case "vi", "vim", "vim.basic", "vim.tiny", "gvim", "nvim":
			script := editor[:end] + ` "$2"` + editor[end:] + ` "$1"`
			return exec.Command("sh", "-c", script, "editor", path, "+"+strconv.Itoa(line))
		}
	}
	return exec.Command("sh", "-c", editor+` "$1"`, "editor", path)
}
