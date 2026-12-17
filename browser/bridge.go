//go:build js && wasm

// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"syscall/js"

	"github.com/climit-cc/climit"
	"github.com/climit-cc/climit/event"
	"github.com/climit-cc/climit/profile"
)

type terminalOutput struct{ host js.Value }

func (o terminalOutput) Write(data []byte) (int, error) {
	o.host.Call("write", string(data))
	return len(data), nil
}

// Browser promises complete asynchronously, keeping the Go event loop runnable.
func await(p js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	ch := make(chan result, 1)
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any { ch <- result{value: a[0]}; return nil })
	fail := js.FuncOf(func(_ js.Value, a []js.Value) any { ch <- result{err: fmt.Errorf("%s", a[0].String())}; return nil })
	p.Call("then", ok, fail)
	r := <-ch
	ok.Release()
	fail.Release()
	return r.value, r.err
}

// RunProfile opens a session supplied by a share link or browser storage.
func RunProfile(p *profile.Profile) {
	Run(p.Definition, func(text string, loaded func(string)) ([]byte, error) {
		if !strings.HasPrefix(text, "https://") && !strings.HasPrefix(text, "http://") {
			return []byte(text), nil
		}
		data, err := p.UnshareSession(text)
		if err == nil {
			loaded(text)
		}
		return data, err
	}, func(h *Host) climit.Controller {
		// The workspace displays a storage error and keeps the session editable.
		a, _ := p.Open(p.NewInput(), profile.Options{Browser: h})
		return a.Workspace
	})
}

// Run binds browser services and starts the application program.
func Run(def climit.Definition, decode func(string, func(string)) ([]byte, error), newController func(*Host) climit.Controller) {
	prefix := def.Site.Bridge
	host := js.Global().Get(prefix + "Browser")
	toolbar, err := json.Marshal(append([]climit.ToolbarAction{}, def.Toolbar...))
	if err != nil {
		panic(err)
	}
	host.Call("toolbar", string(toolbar))
	if newController == nil {
		newController = func(host *Host) climit.Controller {
			workspace := def.NewApplication(host.Run)
			workspace.SetHost(host)
			return workspace
		}
	}
	var runID atomic.Int64
	reader, writer := io.Pipe()
	editAt := func(kind, text string, readonly bool, line int, validate func(string) error) (string, bool, error) {
		check := js.FuncOf(func(_ js.Value, a []js.Value) any {
			if err := validate(a[0].String()); err != nil {
				return err.Error()
			}
			return ""
		})
		defer check.Release()
		v, err := await(host.Call("edit", kind, text, readonly, check, line))
		if err != nil {
			return "", false, err
		}
		return v.Get("text").String(), v.Get("apply").Bool(), nil
	}
	services := &Host{
		Size: func() (int, int) { size := host.Call("size"); return size.Get("width").Int(), size.Get("height").Int() },
		InputArea: func(x, y, width, height int, focused bool) {
			host.Call("inputArea", x, y, width, height, focused)
		},
		RepositoryLink: func(enabled bool) {
			if host.Get("repositoryLinkEnabled").Type() == js.TypeFunction {
				host.Call("repositoryLinkEnabled", enabled)
			}
		},
		About: func(title, description, repository string) {
			host.Call("about", title, description, repository)
		},
		ShareLoaded:      func(link string) { host.Call("shareLoaded", link) },
		ShareBase:        func() string { return host.Call("shareBase").String() },
		PhoneOrientation: func() string { return host.Call("phoneOrientation").String() },
		Load: func() ([]byte, error) {
			v := host.Call("load")
			if v.IsNull() {
				return nil, os.ErrNotExist
			}
			if decode == nil {
				return []byte(v.String()), nil
			}
			return decode(v.String(), func(link string) { host.Call("shareLoaded", link) })
		},
		Save: func(data []byte) error {
			err := host.Call("save", string(data)).String()
			if err != "" {
				return fmt.Errorf("%s", err)
			}
			return nil
		},
		Run: func(ctx context.Context, slot int, input string, args []string) (string, error) {
			return runBrowser(ctx, host, slot, input, args, nil, int(runID.Add(1)))
		},
		RunPane: func(ctx context.Context, slot int, request climit.PaneRequest) (string, error) {
			return runBrowser(ctx, host, slot, request.Input, request.Args, &request, int(runID.Add(1)))
		},
		Edit: func(kind, text string, readonly bool, validate func(string) error) (string, bool, error) {
			return editAt(kind, text, readonly, 0, validate)
		},
		EditAt: editAt,
		File: func(section string, writing bool) ([]byte, bool, error) {
			v, err := await(host.Call("file", section, writing))
			if err != nil {
				return nil, false, err
			}
			return []byte(v.Get("text").String()), v.Get("apply").Bool(), nil
		},
		Download: func(name, text string) error { host.Call("download", name, text); return nil },
		Copy:     func(text string) error { _, err := await(host.Call("copy", text)); return err },
	}
	if host.Get("textMenu").Type() == js.TypeFunction {
		services.TextMenu = func(column int, visible, dirty, inputFocused bool, items []string) {
			value, _ := json.Marshal(items)
			host.Call("textMenu", column, visible, dirty, inputFocused, string(value))
		}
		if host.Get("taskMenu").Type() == js.TypeFunction {
			services.TaskMenu = func(column int, visible, dirty, inputFocused bool, items []climit.TaskMenuItem) {
				value, _ := json.Marshal(items)
				host.Call("taskMenu", column, visible, dirty, inputFocused, string(value))
			}
		}
		services.OpenTextMenu = func() { host.Call("openTextMenu") }
		services.OpenFocusedText = func() { host.Call("openFocusedText") }
		services.SaveFocusedText = func() { host.Call("saveFocusedText") }
		services.WriteText = func(action, name, text string) (bool, error) {
			result, err := await(host.Call("writeText", action, name, text))
			if err != nil {
				return false, err
			}
			return result.Bool(), nil
		}
	}
	if host.Get("hover").Type() == js.TypeFunction {
		services.Hover = func(clickable bool) { host.Call("hover", clickable) }
	}
	if host.Get("loadInputIcons").Type() == js.TypeFunction {
		services.LoadInputIcons = func() string { return host.Call("loadInputIcons").String() }
	}
	if host.Get("saveInputIcons").Type() == js.TypeFunction {
		services.SaveInputIcons = func(value string) error {
			if err := host.Call("saveInputIcons", value).String(); err != "" {
				return fmt.Errorf("%s", err)
			}
			return nil
		}
	}
	var program *climit.BrowserScreen
	start := func() {
		width, height := services.Size()
		program = climit.NewBrowserScreen(newController(services), reader, terminalOutput{host}, width, height)
		currentProgram, currentReader, currentWriter := program, reader, writer
		go func() {
			err := currentProgram.Run()
			currentReader.Close()
			currentWriter.Close()
			if err != nil {
				host.Call("status", err.Error())
			}
			host.Call("stopped")
		}()
	}
	bind := func(name string, fn func([]js.Value)) {
		js.Global().Set(prefix+name, js.FuncOf(func(_ js.Value, a []js.Value) any { fn(a); return nil }))
	}
	type inputChunk struct {
		writer *io.PipeWriter
		text   string
	}
	inputQueue := make(chan inputChunk, 1024)
	go func() {
		for chunk := range inputQueue {
			_, _ = io.WriteString(chunk.writer, chunk.text)
		}
	}()
	bind("Input", func(a []js.Value) { inputQueue <- inputChunk{writer, a[0].String()} })
	bind("Resize", func(a []js.Value) {
		msg := event.Size{Width: a[0].Int(), Height: a[1].Int()}
		p := program
		go p.Send(msg)
	})
	bind("Action", func(a []js.Value) {
		msg := Action{a[0].String(), a[1].String()}
		p := program
		go p.Send(msg)
	})
	bind("Resume", func(a []js.Value) { reader, writer = io.Pipe(); start(); host.Call("ready") })
	start()
	host.Call("ready")
	select {}
}

// RunDefinition starts the browser UI from the same embedded YAML as RunTerminal.
// The worker entry point supplies the CLI's in-process implementation.
func RunDefinition(data []byte) error {
	d, err := climit.DecodeDefinition(data)
	if err != nil {
		return err
	}
	Run(d, nil, nil)
	return nil
}

func runBrowser(ctx context.Context, host js.Value, slot int, input string, args []string, request *climit.PaneRequest, id int) (string, error) {
	data, _ := json.Marshal(args)
	done := make(chan struct{})
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var payload any
	if request != nil {
		encoded, err := json.Marshal(request)
		if err != nil {
			return "", err
		}
		payload = string(encoded)
	}
	promise := host.Call("run", slot, input, string(data), id, payload)
	go func() {
		select {
		case <-ctx.Done():
			host.Call("cancelRun", slot, id)
		case <-done:
		}
	}()
	v, err := await(promise)
	close(done)
	if err != nil {
		return "", err
	}
	if e := v.Get("error").String(); e != "" {
		return v.Get("text").String(), fmt.Errorf("%s", e)
	}
	return v.Get("text").String(), nil
}
