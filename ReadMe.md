# CLImit

CLImit stands for **CLI Made Into Tui**.
[Project homepage](https://climit.cc)

Add an input editor and live output panes to an existing Go command.
Embed a YAML definition and call `climit.Run` from the CLI's interactive entry
point. Each pane feeds the input to the same executable on stdin and passes the
selected format's arguments to it.

```go
import (
	_ "embed"

	"github.com/climit-cc/climit"
)

//go:embed definition.yaml
var definition []byte

func interactive() error { return climit.Run(definition) }
```

For a command that accepts `--lines` and `--words`, this definition opens both
views and adds an optional `--unique` checkbox to each output's settings.

```yaml
title: count
layout: columns
layouts: [Columns, Rows]
split: {min: 0.2, default: 0.5, max: 0.8}
mouse: true
live: true
layover: true
max-outputs: 2
outputs: [lines, words]
formats:
- {id: lines, label: Lines, flag: --lines}
- {id: words, label: Words, flag: --words}
options: [--unique]
header:
- {action: help, label: Help}
shortcuts: {help: ctrl+h, layout: ctrl+n, quit: ctrl+q}
help: |
  Edit the input to update both counts.
  Use each output's Options button to count unique values.
```

For a CLI that also accepts `--order ascending` or `--order descending`,
declare a selector in the same definition.

```yaml
panels:
  output:
  - field: order
    label: Order
    choices: [default, ascending, descending]
    args: [--order, '{value}']
```

The first choice inherits the CLI default and emits no arguments.
Each subsequent choice substitutes its value into the argument list.
For a free-text argument, set `kind: text` and omit `choices`.
The entered text fills one argument even when it contains spaces.
Each output keeps its own selection.

For a CLI that accepts explicit enable and disable flags, set
`toggle-args: {on: ['--{name}'], off: ['--no-{name}']}` and list bare option
names under `options`.
The checkbox cycles through inherited, enabled and disabled.
An inherited setting emits no flag.
Applications with a settings-transfer dialog can use `group` to associate a
field with a copy category.

The format's optional `args` list passes additional arguments verbatim.
The executable must handle those arguments in its ordinary processing mode.
For in-process processing, pass a `Runner` to `climit.New` and use
`climit.RunTerminal` with the resulting workspace.

## Browser and application integrations

A workspace implements `Controller` for both terminal and browser.
The `browser` package connects the same controller to browser input, clipboard,
editing, storage and a Wasm processing worker.
For a flag-driven CLI, the browser UI entry point calls
`browser.RunDefinition(definition)` and the worker entry point calls
`browser.Worker(environment, process)`, where `process` takes the input and
the same argument list as the terminal CLI.
The static site builder in `web/build.mjs` packages the application-provided
Go entry points and guide with the shared terminal and editor.

Applications with an existing session format use `NewSessionApplication`
with a `SessionAdapter` to read and write their documents.
The adapter exposes each output's format, explicit fields and cached text.
Terminal startup, browser restore, settings edits and copy operations use those
same values.
Named header actions and shortcuts use the same bindings.
Panel definitions order and label application-provided controls.
The library handles layout, focus, rendering, hit testing, text editing,
cancellation and the settings-transfer dialog.

The shared controller also opens editors, schedules live runs, restores cached
outputs, imports share links, and applies settings transfers.
Applications supply their session codec and pane arguments through `Bindings`.
Use `BindSessionPanel` to add application-specific controls and `BindPlugins`
to supply a linked plugin registry and its validation rules.
The optional `command` section describes value-taking flags, startup-only
flags, and whether command previews place the output format last.

## Running a complete example

[The text CLI](examples/text) uses an embedded definition for its terminal
and browser interfaces. Run it from this repository with Go 1.26 or later.

```sh
make example-text
./text --tui
printf 'hello there\n' | ./text --upper
go test ./...
```

Use `profile.New(definition, profile.Services{})` for session storage,
editable options, settings transfers and sharing.
The terminal runs the current executable with the flags selected for each
pane. An optional runner can call the processor directly.
A host can also supply plugin discovery, validation and effective defaults.
The browser UI calls `browser.RunProfile(p)`, while the worker calls
`browser.Worker(environment, process)`.

In the example definition, the Method selector maps each choice to a boolean
CLI flag. Changing from Words to Lines clears the previous flag.
The Prefix control maps a text value to one argument, including spaces.
The `group` on each control determines which settings are copied together.

To run the Chromium interaction suite independently, use Node with npm and Go
from the repository root.

```sh
mkdir -p .cache/web
cp web/package*.json .cache/web/
npm ci --prefix .cache/web
.cache/web/node_modules/.bin/playwright install chromium
node web/build-cli.mjs examples/text/web examples/text/definition.yaml
CLI_TUI_TESTS=examples/text/web TEST_SUBPATH=/text \
  .cache/web/node_modules/.bin/playwright test \
  --config=web/playwright.config.mjs --project=chromium
```

## Developing the TUI in YAMLScript

Edit the sources under `src/climit/`.
The modules cover these parts of CLImit.

| Module | Behavior |
| --- | --- |
| `view.ys` | Workspace rendering, menu and header hit testing, scrollbars |
| `dialogs.ys` | Modal key handling and scrollable previews |
| `transfer.ys` | Copying, validating and merging settings |
| `definition.ys` | Application definition validation |
| `lifecycle.ys` | Startup overrides, output edits, reordering and resuming runs |
| `layout.ys` | Pane geometry and grid selection |
| `panes.ys` | Output operations and focus order |
| `forms.ys` | Control rows, hit testing and transfer navigation |
| `panels.ys` | Global and output control labels and menu choices |
| `settings.ys` | Defaults, field visibility, plugin choices and field editing |
| `commands.ys` | Arguments, field validation and shell command previews |
| `session.ys` | Session text, layout migration and output header validation |
| `input.ys` | Keyboard actions, pointer hit testing and shortcut help |
| `feedback.ys` | Clipboard feedback and expiring notices |

Run `make generate` after editing a source and commit the generated Go
loader with it.
To regenerate one module, use a target such as `make generate-commands`.
Intermediate Clojure files stay under `.cache/ys-generate/`.
Run `make generate-check` to verify that the pinned tools reproduce the
loaders, then `make test` to exercise them through the Go API.
Consumers build the checked-in Go packages with their usual Go toolchain.
