# CLImiT

Your **CLI made into Tui**.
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

//go:embed climit.yaml
var definition []byte

func interactive() error { return climit.Run(definition) }
```

For a command that accepts `--lines` and `--words`, this definition opens both
views and adds an optional `--unique` checkbox to each output's settings.

```yaml
climit: v0.2.0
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
Use `BindSessionPanel` to add application-specific controls.
A definition can name its per-output mapping with `settings.section`, list
its editable fields under `settings.controls`, and supply static choices
through `settings.choices`. Use `command.settings-flag` to pass the mapping
to the CLI. The `session` group configures the saved session file, migration,
and comments written into the saved document.
The Share and Web actions use `site.share-base-url` in the terminal.
The `command` shortcut previews the command for the active output.
Set `status-hint` to replace the navigation text at the right of the status
line, or set it to an empty string to hide it.
The optional `command` section describes value-taking flags, startup-only
flags, and whether command previews place the output format last.

The top-level `climit` key identifies the release that introduced the
definition format used by the file. Keep it at that version when editing the
file with a newer release of CLImiT.
This loader supports definition versions from `v0.2.0` inclusive to
`v0.3.0` exclusive and checks the marker before validating the rest of the
definition.
Existing unversioned definitions still use the legacy flat keys.

About in the task menu opens a dialog in both the terminal and browser.
Use an `about: |` block in `climit.yaml` for its full content.
HTTP and HTTPS URLs on their own lines, optionally preceded by `* `, become
clickable links.
When `about` is omitted, CLImiT supplies a default description, a link to
climit.cc, and a project link if `site.repository-url` is configured.

The input pane has Insert Tab (`[⟶]`), Undo, Redo, and Clear controls in its
upper-right corner.
Hold Undo or Redo to step through several edits.
Choose Auto, ASCII, or Unicode under Options → Input icons.
Auto uses `[↶] [↷] [×]` when the terminal confirms
coverage for all three glyphs and `[<] [>] [X]` otherwise.
The browser uses ASCII in auto mode.
The terminal saves the choice in `climit/input-icons` under the OS user config
directory. The browser remembers it in local storage for the site.
Shared sessions use the recipient's choice.
Applications can bind the `undo` and `redo` action names in `shortcuts`.
Consecutive typing within 500 ms forms one undo step.
Repeating the same character or line deletion groups edits within 750 ms, or
for as long as the terminal reports that the key is held.
Moving the cursor, pasting, and clearing the input end the current step.

## Website

The website source lives in `www/`.
Run `make serve` to preview the homepage and its text CLI demo.
`make site` builds the same site into `.cache/website/site` for deployment.
Run `make publish` to build and publish to `origin/gh-pages`.
In GitHub Pages settings, select **Deploy from a branch**, then select
`gh-pages` and `/(root)`.
The first publication includes `www/CNAME` for `climit.cc`.
Later publications preserve the domain configured on the Pages branch.

## Releasing CLImiT

Run `make release v=0.2.2` from a clean `main` with release credentials.
Use `a=1` to release from the current branch, or `d=1` to preview the
version and commit.
The target tests the tagged source, publishes the tag to `origin`, and
creates a GitHub release.
An existing local tag on the current branch is reused at its original commit.

Run `make release-check v=0.2.1` to check whether the public Go module proxy
can serve that version.
The check uses a fresh module cache and verifies the download against Go's
public checksum database.

## Running a complete example

[The text CLI](examples/text) uses an embedded definition for its terminal
and browser interfaces. Run it from this repository with Go 1.26 or later.
`make example-serve` builds and serves the browser example at
`http://127.0.0.1:8000/`.
`make clean` removes its saved terminal session, `.text.yaml`.

```sh
make example-run
printf 'hello there\n' | go run ./examples/text/cmd --upper
go test ./...
```

Open the `[≡]` menu for About, Options, Shortcuts, and text files.
Open loads a file into Input and enables Save for that file.
In the terminal, Open prefills the opened filename when one is available.
Type a path or use Browse Files, which starts in the current working directory.
Use the `open-filters` list in `climit.yaml` to prefill Filters in the Open
dialog, for example `open-filters: [.yaml, .yml, .ys, .json]`.
Browse files shows matching files and keeps directories available for navigation.
Use extensions such as `.yaml` or filename patterns such as `foo.*`.
An empty or omitted list allows all files.
Choose Clear filters to allow every file in the picker, or type a path directly
to open a file outside the filters.
The session remembers your filter selection.
Default filters resets the selection to the definition's defaults.
A file passed as a terminal startup argument works the same way.
Save to writes a copy of the focused input or output pane.
The browser offers Download where a save-location picker is unavailable.
Save appears in browsers that support writing back to the opened file.
Ctrl-S saves Input to its opened file, or exports the focused pane when a
file picker or download is needed.
Show CLI cmd copies the active output command with the opened filename.
Save any input edits first if the command should use them.

Use `profile.New(definition, profile.Services{})` for session storage,
editable options, settings transfers and sharing.
The terminal runs the current executable with the flags selected for each
pane. An optional runner can call the processor directly.
A host can also supply runtime settings choices, validation and effective defaults.
The browser UI calls `browser.RunProfile(p)`, while the worker calls
`browser.Worker(environment, process)` for CLI arguments or
`browser.PaneWorker(environment, process)` for a structured pane request.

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
node web/build-cli.mjs examples/text/web examples/text/climit.yaml
CLI_TUI_TESTS=examples/text/web TEST_SUBPATH=/text \
  .cache/web/node_modules/.bin/playwright test \
  --config=web/playwright.config.mjs --project=chromium
```
