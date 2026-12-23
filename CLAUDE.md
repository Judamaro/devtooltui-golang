# devtooltui

Single Go binary with developer utilities (JSON, Base64, JWT, hashes…) in a
TUI (Bubble Tea v2) and a composable CLI. Module:
`github.com/Judamaro/devtooltui-golang`. Binary: `devtooltui`.

## Commands

```bash
make build          # CGO_ENABLED=0 → bin/devtooltui
make test           # go test -race ./...
make lint           # golangci-lint run && govulncheck ./...
make golden-update  # regenerates testdata/**/*.golden (UPDATE_GOLDEN=1)
make bench          # benchmarks (including the textarea spike)
make fuzz           # every Fuzz* target for FUZZTIME (30s; CI runs it too)
make docs           # docs/index.md and docs/tools/*.md (GitHub Pages)
make man            # man pages in man/ (GoReleaser ships them)
```

- Go ≥ 1.26 (required by the `charm.land/*` v2 modules). If `go` is not on the
  PATH: `/usr/local/go/bin`; the lint tools live in `~/go/bin`.
- Before calling anything done, `make test` and `make lint` must pass.
- In a single package, `go test ./internal/tui/ -update` also works.

## Layout

- `cmd/devtooltui`: startup; builds `cli.Deps` and delegates to `cli.Execute`.
- `cmd/gendocs`: the site (`docs/index.md`, `docs/tools/<id>.md`) from the
  Specs plus the goldens as examples, and the man pages from
  `cli.NewRoot`. `TestSiteUpToDate` fails when `docs/` is stale.
- `internal/cli`: cobra. One subcommand per `Spec` (flags generated from the
  options, `sort_keys` → `--sort-keys`; `mode` also as the first argument),
  plus `list`, `detect`, `plugin`, `update`, `version` and `completion`. Without arguments and on
  a TTY it opens the TUI. Tests: `testdata/script/*.txtar` (testscript) and
  exit-code tables in `cli_test.go`.
- `internal/config`: optional `config.toml` (`--config`, `$DEVTOOLTUI_CONFIG`
  or `<user config dir>/devtooltui/config.toml`). Problems are warnings
  (stderr in the CLI, statusbar in the TUI), never errors; `[tools.<id>]`
  values are validated against `Spec.Options` and only apply to flags not
  given on the command line. CLI tests leave `Deps.UserConfigDir` nil so
  they never read the developer's config.
- `internal/history`: `<user cache dir>/devtooltui/state.json` (0600, written
  atomically). `cmd/devtooltui` loads it before the TUI and saves
  `history.Merge(prev, tui.Run(...), cfg.History)` after it: last tool,
  options per tool and, only with `store_inputs = true`, inputs (also old
  ones are dropped when it is off). Loading validates against the registry.
- `internal/plugin`: external tools (`devtooltui-<name>` in the PATH,
  protocol in `docs/plugins.md`, ADR 0004). `plugin.Registry` builds the
  registry with them after the built-in tools (main and the CLI's
  testscript binary use it); `plugin.Tool` adapts each plugin tool and is
  the only Tool that does I/O; it implements Detector (declarative regex)
  and Exporter only when the plugin declares them. Specs are cached in
  `plugins.json` (by path, size and mtime). `[plugins] enabled` is read by
  `config.PluginsEnabled` before the registry exists (`cli.ConfigFlag`
  finds `--config`). Tests turn the test binary into a fake plugin with
  `FAKE_PLUGIN`; `plugins.txtar` uses a shell plugin;
  `examples/devtooltui-rot13` is the reference plugin (stdlib only).
- `internal/update`: `devtooltui update [--check]` (ADR 0006), the only
  built-in code that uses the network. Reads the latest tag from the
  `/releases/latest` redirect, detects how the binary was installed
  (`method.go`) and only replaces Release binaries; managed ones get the
  command to run. It depends on the asset names, `checksums.txt` and the
  workflow path (cosign identity) of `.goreleaser.yaml` and `release.yml`:
  renaming them breaks updates from versions already published. The CLI
  takes it as `Deps.Updater` (nil in tests: no network).
- `internal/detect`: 64 KB sample, 0.5 threshold and a tie below 0.1.
- `internal/clipboard`: atotto + OSC 52 (over SSH or without wl-clipboard/xclip).
- `internal/render`: colouring shared by the TUI and the CLI (Chroma, diff, regex).
- `internal/tool`: the contract (Spec, Option, Request, Result, InputError…).
- `internal/registry`: Spec validation, `Get`/`All`/`ByCategory`, fuzzy
  `Search` and `Detect` (20 ms and `recover` per detector).
- `internal/tools/all.go`: **explicit registration** of every tool. No magic
  `init()`.
- `internal/tools/<category>/<id>.go`: one tool per file.
- `internal/tui`: `app.go` (root model), `keys.go` (central keymap),
  `theme.go` (**all** styles), and the `sidebar/`, `workspace/`,
  `workspace/options/` (panel generated from `Spec.Options`), `statusbar/`,
  `palette/` and `frame/` (the section boxes) subpackages. Subpackages expose `Styles` and `KeyMap` structs that
  `theme.go` and `keys.go` fill in.
- `internal/testutil`: golden file helpers (`ReadInput`, `Golden`) and
  `RunCmds` for Bubble Tea commands.
- `testdata/<id>/*.in|*.golden`: per-tool fixtures. `testdata/tui/` keeps the
  views without ANSI.
- `docs/adr/`: architecture decisions.

## Tool contract

```go
type Tool interface {
    Spec() Spec
    Run(ctx context.Context, req Request) (Result, error)
}
type Detector interface { Detect(sample string) float64 } // optional, 0..1
type Exporter interface {                                 // optional: binary output
    Export(ctx context.Context, req Request) (data []byte, ext string, err error)
}
```

Rules (checked by `internal/registry/contract_test.go` over `tools.All()`):

1. **`Run` does no I/O** (no files, network, clipboard or clock unless that is
   its purpose), keeps no global state and honours `ctx`: with an already
   cancelled `ctx` it returns `ctx.Err()`. The plugin adapter is the one
   exception: it starts the plugin's process.
2. Reversible tools use the `mode` option (Select) with `encode`/`decode`;
   conversions between two formats name the target instead (`to-yaml`,
   `to-json`, `to-csv`). See ADR 0003.
3. Input errors are `*tool.InputError` with line and column (use
   `tool.Position`). Any other error is considered a bug.
4. Binary outputs are shown as Base64 or hex (`output` option).
5. Option `Default` values must match their `Kind` (Toggle→bool,
   Select→string ∈ Choices, Number→int in [Min, Max], String→string).
   `registry.New` validates it.
6. Options are read with `req.Opts.WithDefaults(spec)`.
7. `Export` follows the same rules as `Run` (no I/O, honours `ctx`). The CLI
   adds `--out FILE` to exporting tools; `Ctrl+S` suggests `output<ext>` and
   writes the export when the path has that extension, the text otherwise.

## Adding a tool

1. Create `internal/tools/<category>/<id>.go` with `Spec`, `Run` and, when it
   applies, `Detect`.
2. Register it in `internal/tools/all.go`.
3. From the first commit: table tests, `testdata/<id>/*.in` with their
   `.golden`, error cases with line and column and, if reversible, a
   round-trip fuzz.
4. `make docs` to add its page (the gendocs test checks it).

## Current tools

`json-format`, `xml-format`, `base64`, `url`, `jwt`, `timestamp`,
`number-base`, `json-yaml`, `hash`, `uuid`, `regex`, `diff` (the 12 of the
MVP) and, from phase 2, `html`, `gzip`, `password`, `lorem`, `case`,
`inspect`, `escape`, `jsonpath`, `qr`, `color` and, from phase 3, `cron`,
`xpath`, `csv-json`, `x509`, `markdown`, `json-class`, `sql-format` and,
since v1.4, `json-string` (registered in that order in
`internal/tools/all.go`; 30 tools, plus any plugins).

- `regex`: the pattern is the `pattern` option (like the CLI `--pattern`
  flag), not an input. `diff` and `jwt` (token + PEM) have two inputs.
- `diff` sets `Result.Lang` to `"diff"` (unified) or `"diff-side"` so the TUI
  knows how to colour it; by words it leaves `Lang` empty and colours `Diff`.
- `jsonpath` decodes with ordered objects (`jsonObject`, a `jp.Keyed`), so
  matches follow the document order; ojg gives no offsets, so no `Spans`.
  JSON errors reuse `formatters.JSONInputError`.
- `color` sets `Lang` to `"color"` and `Meta` `Hex`; `render.Swatch` draws the
  colour, the only style built outside `theme.go` (it is data, not theme).
- `cron` explains expressions with its own describer (robfig/cron only
  parses); a parse error is placed by replacing each field with `*` until
  it parses. `xpath` validates with `formatters.ValidateXML` (line and
  column) and re-indents matched elements with `xml-format`. `x509`
  fixtures come from `testdata/x509/gencert` (Ed25519, fixed seeds).
- `markdown`: `Run` passes the text through with `Lang: "markdown"`;
  `render.Result(…, width, …)` draws it with Glamour (`Styles.Markdown`).
  The workspace remembers the width it rendered at and `Rewrap` reruns it
  on resize; the CLI uses the terminal width (80 when unknown, 120 at most).
- `json-class` emits Go through `go/format` (a format error is a bug) and
  reuses `text.IdentWords`/`TitleWord` for names.
- `sql-format` has its own tokenizer; `merges` keeps a space wherever
  gluing two tokens would read as other tokens. Its fuzz targets check
  idempotence and that every token survives.
- `regex` has two engines behind `matchSet` (byte offsets for both):
  `re2` and `regexp2` with a 1 s `MatchTimeout`, which becomes an
  InputError on `pattern`.
- Fuzz targets that find failures leave cases in
  `internal/tools/<cat>/testdata/fuzz/`: commit them as regressions.
- `json-string` reuses `escape`'s JSON helpers (`escapeC`, `unescape`):
  encode validates and (by default) compacts, then quotes; decode unwraps
  strings that hold JSON up to 10 levels (Meta `Levels`) and indents. An
  error in the decoded JSON is reported at 1:1 with its position inside the
  decoded text in the message.
- `gzip` decompresses at most `GzipMaxOutput` (64 MB). `escape` encodes the
  inside of the literal (shell: a whole quoted word) and decodes with or
  without the quotes; an encoded value always decodes back as it is.
- Clock and randomness: the tools that need them (`jwt`, `timestamp`, `uuid`,
  `password`, `lorem`) have optional `Now func() time.Time` and
  `Rand io.Reader` fields; when nil they use `time.Now` and `crypto/rand`.
  Tests always pin them. Reading them does not count as forbidden I/O in
  `Run`. `lorem` only seeds a ChaCha8 from `Rand` (`//nolint:gosec`).
- `converters.Relative` ("in 3 h", "2 d ago") is shared.
- `timestamp` embeds `time/tzdata`: IANA zones do not depend on the system.
  Detectors must not touch `time.Local` (loading it took over 20 ms on the
  Windows CI runner).

## TUI

- TEA rules (ADR 0005): `Update` does no I/O (effects are `tea.Cmd`s that
  answer typed messages), `View` does not mutate, sections implement
  `component` (`component.go`: pointer `Update(msg) tea.Cmd`, `View`,
  `SetSize`) and report to parents with messages (`sidebar.SelectedMsg`,
  `options.ChangedMsg{ToolID}`), and overlays (help, palette, prompt)
  implement `overlay` (`overlay.go`) in the `App.overlays` stack, whose
  top gets keys, clicks and leftover messages.
- Every section is a `frame.Box` (square border, title in the top edge,
  heavy accent border when focused): Tools (the sidebar, 26 columns), the tool
  (`Name · Description` with the options), each input and Output. Sizes
  passed to the sidebar, textareas and viewports are the box interiors
  (2 columns and 2 rows less); `workspace.resize` keeps the box heights in
  `headH`, `inH` and `outH`. Only the statusbar is outside the boxes.
- Mouse (`tui.Options.Mouse`, config `mouse`, on by default →
  `tea.MouseModeCellMotion`): `mouse.go` routes `tea.MouseClickMsg` (left
  button) and `tea.MouseWheelMsg` to the box under the pointer. Hit tests
  reuse the drawing code so a click lands on what is on screen:
  `sidebar.rows()`/`At`, `options.layout`/`Click`, `workspace.Click`/`Wheel`
  (box heights from `resize`), `field.clickAt` (walks the textarea cursor:
  it has no mouse support; `field.fit` sizes the line numbers, which the
  textarea alone would fix at one digit) and the geometry the palette and the prompt keep
  from their last `Overlay`. An open overlay gets the wheel in its `Update`.
  Tests click on text found in the rendered view.
- Tab focus: sidebar → options → input → output (panels that do not apply
  are skipped).
- The palette and the sidebar filter match with `internal/tui/match` (exact
  name, exact keyword, prefix, then fuzzy within one word).
- The focused option's choices, range and `Option.Help` show in the bottom
  edge of its box (`options.Hint`, `frame.BoxFooter`).
- Options: ↑/↓ changes option, ←/→ changes value, space flips a Toggle.
  Number and String are `textinput`; an out-of-range Number is flagged and
  not applied.
- Async runs: every input change bumps `seq` and schedules a run after the
  debounce (`tui.Options.Debounce`, 120 ms). Starting a run cancels the
  previous `ctx`; a `workspace.ResultMsg` with another `seq` or cancelled is
  dropped. Messages carry `ToolID` and the App routes them. Options, F5, a
  large paste and ctrl+l run without debounce.
- Two inputs sit side by side from 120 terminal columns; below that they
  stack. Tab walks sidebar → options → input A → input B → output.
- Colouring (in the run goroutine, never in `Run`): `Highlighted` with Chroma
  (`theme.go`, 16 ANSI colours), `Matches` with matches in reverse video above
  the list, `DiffView` by prefix/marker. Above 64 KB nothing is coloured
  (`render.MaxBytes`, see `BenchmarkHighlight`).
- The last row is `internal/tui/statusbar`: status on the left, help on the
  right. On error the previous output is dimmed; an `InputError` also puts
  an excerpt (line, underlined culprit, caret) at the top of the output.
- In tests, `testutil.RunCmds` runs the `tea.Cmd`s and delivers the messages
  (dropping those that take over 30 ms, like the cursor blink). Test Apps use
  `Options{Debounce: 0}`.
- `Workspace.Outdated` (error, pending or running) blocks copy, save and
  output → input: `App.outdated` gives the reason to flash. The save prompt
  stays open until `savedMsg`; an existing file needs a second Enter
  (`PromptDoneMsg.Confirmed`). `ctrl+z` swaps back what the last clear or
  replace overwrote (one step per tool).
- `App.paste` routes a terminal paste to the focused text field or, from any
  other panel, to the first input. Choosing a tool in the palette focuses its
  input. While `Workspace.Waiting` (no input and no result), the statusbar shows `Status.Ready` instead
  of a green result.
- Statusbar hints: `App.hints` lists them for the focused panel, most useful
  first, in shorter and shorter versions; `statusbar.View` draws the longest
  that fits beside the whole status. The `?` help flows
  `KeyMap.helpGroups()` in columns and scrolls when it does not fit: a new
  global action must be in a group too.
- `F5` runs (`Live: false` tools and large input mode).
- Overlays (`Ctrl+P` palette, `Ctrl+S` prompt, `?` help) live in
  `internal/tui/palette` and are drawn with `palette.Place` (lipgloss
  compositor). While open they receive every key.
- `[keys]` overrides go through `KeyMap.Apply` (`keys.go`): action names are
  `KeyMap.actions()`; every override applies first and conflicts are then
  reverted to the default with a warning. A new global action must be added
  to `actions()` and to the README list.
- Shortcuts that must not fire while typing (`q`, `/`, `?`) are checked with
  `App.capturesText()` (input, text option or sidebar filter). `ctrl+l` clears
  the input and leaves large mode.
- TUI behaviour tests use a base64-only registry (`newApp`) so they do not
  depend on the order of `tools.All()`.

## Release

- `.goreleaser.yaml` (GoReleaser v2): linux/darwin/windows × amd64/arm64
  binaries, `checksums.txt` signed with cosign keyless
  (`checksums.txt.sigstore.json`, needs `id-token: write`), an SPDX SBOM per
  archive (Syft), `.deb/.rpm/.apk`, a cask in `Judamaro/homebrew-tap`
  (`HOMEBREW_TAP_GITHUB_TOKEN`) and a Scoop manifest in
  `Judamaro/scoop-bucket` (`SCOOP_BUCKET_GITHUB_TOKEN`, falling back to the
  tap's token). The CI snapshot skips publishing and signing. A `before`
  hook writes `man/` (gendocs) and `completions/`; archives, packages and
  the cask install them.
- CI also runs `make fuzz` (30 s per target), a non-blocking benchstat job
  against the previous commit, and `.github/workflows/fuzz.yml` fuzzes every
  target for 5 minutes each night.
- `.github/workflows/release.yml` publishes when a `v*` tag is pushed; CI runs
  `goreleaser check` and a snapshot. `make release-dry` runs the snapshot
  locally.
- `docs/demo.gif` is generated by the manual `Demo` workflow from
  `docs/demo.tape`.
- Create tags, publish or create repositories only with explicit confirmation.

## Conventions

- Small commits in Conventional Commits format (`feat(tools): …`,
  `test(tui): …`, `docs: …`). Everything is in English: code comments, UI
  text, tool output, CLI help, tests and docs.
- Do not change the `internal/tool` contract or the folder layout without
  proposing it first.
- Since v1.0.0 the CLI, exit codes, `--json`, config keys and the tool
  contract are stable under SemVer (ADR 0003): changing them is a breaking
  change; adding to them is not.
- Work by phases (see the roadmap): a phase does not start until the previous
  gate is approved.
- Themes: `ThemeFor(dark)` builds both from `paletteFor` (16 ANSI colours,
  normal shades on light). `theme = "auto"` sends `tea.RequestBackgroundColor`
  in `Init` and switches on `tea.BackgroundColorMsg`; `setTheme` restyles the
  sidebar and every workspace and reruns them (their output was coloured
  with the old theme). The CLI never queries the terminal: only
  `theme = "light"` changes its colours.
- TUI: no colours or inline styles outside `theme.go`. Dimensions are
  recomputed on `tea.WindowSizeMsg`. `q` only quits outside text fields.
- Large inputs (ADR 0002, `workspace.DefaultLimits`): above 32 KB or 5,000
  lines the input moves to a read-only viewport; line numbers are hidden above
  16 KB. The `textarea` truncates at 10,000 lines and renders in O(size), so it
  never receives more than that.
- Weak algorithms (MD5, SHA-1) carry `//nolint:gosec` with a reason.
- Config environment variable: `DEVTOOLTUI_CONFIG`.
