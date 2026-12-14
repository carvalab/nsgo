---
title: Running and debugging
description: Run an app anywhere with hot reload, and inspect its errors, updates, layout and speed.
group: Toolchain
order: 55
---

## Run

```sh
nsgo dev
```

`dev` builds and opens the app, and rebuilds and restarts it each time you save. Within a session, the window keeps its place and navigation stacks keep their pages; `core.DevKeep` keeps other state across restarts.

Run it elsewhere with `-target`, and pick a device with `-device`:

```sh
nsgo dev -target tui                # terminal cells; diagnostics in .nsgo/tui.log
nsgo dev -target web                # in the browser, at the address it prints, on -port (8080 by default)
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target ios                # on the connected iPhone, signed by Xcode
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator, over adb
nsgo dev -target miniprogram_wechat # in WeChat DevTools (also _qq, _alipay, _douyin)
```

`-h` lists every flag. `-host 127.0.0.1` keeps the dev server off the network.

For faster loops: an iOS simulator rebuild replaces only the executable, and `-target android -android-host` runs Go on your machine while the UI runs on the phone.

### Services

`dev.services` starts processes beside the app, such as a database and your server, waits until each is ready, and stops them when `dev` ends:

```yaml
dev:
  services:
    - name: db
      run: docker compose up db              # sh -c, or cmd /C on Windows, in the project's directory
      ready: docker compose exec -T db pg_isready -U app -d app  # a command line exiting 0, run as run is
    - name: server
      run: go run ./cmd/server
      ready: http://127.0.0.1:8080/healthz   # or an http(s) URL answering below 400, or a host:port accepting TCP
      watch: [api, server, cmd/server]       # restarts this service alone when their Go or YAML files change
  env:
    SERVER_URL: http://localhost:8080
```

- `ready` is told apart by its form: a command line has a space (run each second for up to 10 seconds, output dropped), a URL `://`, and a host:port neither.
- `watch` restarts a service when its files change.
- Saving `nsgo.yaml` with changed `dev.services` restarts them before the next build, and updated `dev.env` reaches the rebuilt app.
- `dev.env` is added to the app's environment on this machine, and built into dev builds for phones, the Android emulator and the web (loopback URLs use `adb reverse` on Android or the dev server host on Apple devices; mini programs get none; keep secrets out of `dev.env`).
- `-services=false` skips them.

## Go debugger

Put [Delve](https://github.com/go-delve/delve/blob/master/Documentation/installation/README.md) on `PATH` as `dlv`, then:

```sh
nsgo dev -target native -debug
```

Attach your editor to the port Delve prints. In VS Code:

```json
{
  "name": "Attach to NSGo",
  "type": "go",
  "request": "attach",
  "mode": "remote",
  "debugAdapter": "dlv-dap",
  "host": "127.0.0.1",
  "port": 40000
}
```

In GoLand, use a **Go Remote** configuration. After each rebuild, attach again. Works on desktops.

## Component previews

Write `PreviewXxx` functions behind the `nsgopreview` build tag:

```go
//go:build nsgopreview

package components

import "github.com/nsgo-dev/nsgo/core"

func PreviewEmpty(cx *core.Scope) core.Node {
    return core.Text{Content: "No items"}
}
```

```sh
nsgo dev -preview ./components
nsgo dev -target web -preview ./components
```

Pick fixtures, a language, light or dark, a size and a direction. Saving keeps your choices. The tag keeps previews out of release builds.

## Errors

A failed build or a panic while rendering shows over the app, with buttons to copy it and build again. Command+R (Control+R elsewhere) rebuilds at any time.

`nsgo check` vets the app; `-target all` vets every platform from a Mac.

### Logs

`log.Print` output and NSGo's own diagnostics show in the terminal. `NSGO_LOG` picks the lowest level NSGo writes: `debug`, `info` (the default), `warn` or `error`. Errors are always written; `warn`, `info` and `debug` progressively include lower-severity details.

```sh
NSGO_LOG=debug nsgo dev
```

### Packaged Apple apps' logs

On Apple platforms, the Go logger writes to the unified log, and error-level diagnostics arrive as errors. In Console, filter by the bundle ID, or:

```sh
log show --last 10m --predicate 'subsystem == "dev.example.hello"'
```

Keep secrets out of logs: they are public.

### Linux web views

On Ubuntu 24.04 and later, AppArmor can stop WebKitGTK's sandbox, and web views show a placeholder. Use your distribution's bubblewrap profile, such as `bwrap-userns-restrict`, or have an administrator load one ([an example](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/test.yml)). For local development with trusted pages only, `WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1` turns the sandbox off.

## DevTools

```sh
nsgo dev -devtools
```

DevTools open in the browser, for any target, phones included:

- **Elements**: the view tree, with each view's component, source line, test selector, style and box. **Pick** finds a view by pressing it.
- **State**: your signals and their values, editable.
- **Profiler**: each update's time, and the lines that caused it.
- **Causal**: which writes ran which computations.
- **Recorder**: turns what you do into an `nsgotest` test.
- **Highlight updates** and **Layout**: as `-highlight` and `-layout` below.

DevTools need the token in the address `nsgo dev` prints, so others on your network cannot reach them.

### In-app debug panel

Package `devtools` embeds a plugin-style debug panel directly inside the running app, with no dev server required:

```sh
nsgo dev -panel              # inject the in-app panel without modifying app code
nsgo build -panel            # include the panel in a standalone test or beta package
```

Or enable it for every `nsgo dev` run in `nsgo.yaml`:

```yaml
dev:
  panel: true
```

To configure it or register custom plugins in Go, import `github.com/nsgo-dev/nsgo/devtools`:

```go
import _ "github.com/nsgo-dev/nsgo/devtools"
```

A floating dock pill appears at the bottom edge (hidden until opened when `devtools.WithVisibility(devtools.VisibilityHidden)` is passed to `devtools.Install`), and `Cmd+Option+Shift+D` (`Ctrl+Alt+Shift+D`) toggles the panel while `Cmd+Option+Shift+K` (`Ctrl+Alt+Shift+K`) opens its command palette. Built-in docks cover **Elements** (with **Pick** and box inspection), **State** (live signal editing), **Profiler** (commits and hot computations), **Causal** and **Logs** (capturing NSGo diagnostics and `devtools.Log`). Apps and libraries can register custom docks, hierarchical commands, toast messages and shared state with `devtools.Use` (using a scoped `*devtools.Context`).

Ordinary `nsgo build` release builds omit the panel UI and turn every `devtools` call into a no-op so debug tools never ship to end users by accident; pass `-panel` (or `-tags nsgodevtools`) when building standalone test packages.

## Updates

```sh
nsgo dev -highlight
```

`-highlight` outlines each view an update changes, so redraws that are too wide show up.

```sh
nsgo dev -trace
```

`-trace` prints each update: the views it changed, and the lines of your code that caused it.

```text
── commit 12: 40 items, commit 1.65 ms
   after app/market.go:473 ×4, app/market.go:487 ×4, app/market.go:384
   ran 118 bindings, 18 effects, 5 memos
```

Many writes from one line? Batch them with `cx.Batch`. `nsgo test -trace` prints the same in tests.

## Runtime profiles

Capture CPU, heap or an execution trace from the running app:

```sh
nsgo dev -target android -profile cpu -profile-duration 10s
go tool pprof -top .nsgo/profiles/cpu.pprof
```

`-profile heap` and `-profile trace` work the same way; open the files with `go tool pprof` or `go tool trace`.

## Layout

```sh
nsgo dev -layout
nsgo dev -layout=bounds,grid=4
```

`-layout` outlines every view's border, padding and margin, and `grid` draws a grid. A readout shows the window's size, and its ruler measures between two points. `Cmd+Option+Shift+L` (`Ctrl+Alt+Shift+L`) toggles it.

## Speed

```sh
nsgo dev -fps
nsgo dev -release -fps
```

`-fps` shows frame and update times. Measure with `-release`, which builds as `nsgo build` does.

For startup time, subtract `core.ProcessStart()` from when your first frame shows. On the web, `web.LoadTimings()` breaks down the loader's fetch, response, compile and `main` start milestones from the page's time origin.

## Languages and appearance

```sh
nsgo dev -lang zh-Hans
nsgo dev -lang en-XA   # accented and longer, to find untranslated and cut text
nsgo dev -lang ar-XB   # right to left
```

See [Localization](localization.md).

## Agents

```sh
nsgo dev -automation
nsgo dev -target android -automation
nsgo dev -target web -automation
```

`-automation` lets an AI agent use the running app as a person does: list windows, read what shows, press, type, scroll, drag and take screenshots. Agents connect over MCP with `nsgo mcp`:

```sh
claude mcp add nsgo -- nsgo mcp
```

Views are named with [test selectors](testing.md#a-test). Only tools on this machine with the token in `.nsgo/automation.yaml` can connect.

While `-automation` runs, the app makes every view, so a `find` reaches any row of a long list, below a scroll view's fold too. A plain `nsgo dev` run makes only the views near the fold.

### Record a test

An agent can turn what it did into a test: `record` on the first screen, take the steps, then `export` to a `_test.go` file. `nsgo test` replays it without the agent:

```go
func TestRecorded(t *testing.T) {
	app := nsgotest.StartApp(t, App, nsgotest.Size(1280, 800), nsgotest.PendingAlerts())
	app.Press("id:add")
	app.Type("id:name", "Ada")
	app.WaitFor(`text:"Hello, Ada"`, 5*time.Second)
}
```

When recording, choose a selector that checks the result. A `find` for `id:name` returns the field's text live, but the exported lookup checks only that the field exists. Here `wait` for `text:"Hello, Ada"` checks the whole greeting. To check that a dialog closed, use `wait` for its selector with `gone: true`. For results outside the view tree, add a Go assertion to the exported test.

### App-defined MCP tools

`automation.Register` gives agents a tool of your app's:

```go
import (
    "context"
    "encoding/json"

    "github.com/nsgo-dev/nsgo/automation"
    "github.com/nsgo-dev/nsgo/core"
)

func registerSceneTool(cx *core.Scope, sceneID *core.Signal[string]) error {
    return automation.Register(cx, automation.Tool{
        Name:        "current_scene",
        Description: "Read the ID of the active scene",
        InputSchema: json.RawMessage(`{"type":"object"}`),
        Handler: func(_ context.Context, _ json.RawMessage) (any, error) {
            return map[string]string{"id": sceneID.Get()}, nil
        },
    })
}
```

For a result that comes later, use `Start` and call `reply` once:

```go
Start: func(ctx context.Context, _ json.RawMessage, reply func(any, error)) {
    cx.Post(func() {
        if ctx.Err() == nil {
            reply(map[string]string{"id": sceneID.Get()}, nil)
        }
    })
},
```

Tools exist only in `dev -automation` and tests. In tests, call them with `automation.Call`. When a process runs multiple engines, `nsgo dev -automation` merges tools from every live graph; a name registered by more than one graph is omitted from the list and rejected as ambiguous on call.

### App-defined MCP resources

`automation.RegisterResource` publishes read-only text or binary content (such as agent instructions or live state) for `nsgo mcp`'s `resources/list` and `resources/read`:

```go
func registerSceneResource(cx *core.Scope, sceneID *core.Signal[string]) error {
    return automation.RegisterResource(cx, automation.Resource{
        URI:         "app://scene",
        Name:        "scene",
        Description: "Current active scene ID",
        MIMEType:    "text/plain",
        Read: func(context.Context) (automation.ResourceContent, error) {
            return automation.ResourceContent{Text: sceneID.Get()}, nil
        },
    })
}
```

Set `Blob` instead of `Text` on `automation.ResourceContent` for binary data. `Read` runs on the owning scope's graph goroutine, and the resource is removed when that scope cleans up. Resources exist only in `dev -automation` and tests; in tests, read them with `automation.ReadResource`. Across multiple engines in one process, resources from every live graph are merged; a URI registered by more than one graph is omitted from the list and rejected as ambiguous on read.

## Flags of every build

Every build, packaged ones included, takes these flags:

| Flag | Effect |
| --- | --- |
| `--nsgo-fps` | Shows the performance monitor |
| `--nsgo-lang=zh-Hans` | Starts in a language |
| `--nsgo-appearance=dark` | Starts `light`, `dark` or `system` |
| `--nsgo-os=ios` | Runs a web build as another platform, to preview its layout |

```sh
./Hello --nsgo-fps                                   # Windows and Linux
open Hello.app --args --nsgo-fps                     # macOS
xcrun simctl launch booted dev.example.hello --nsgo-fps
adb shell am start -n dev.example.hello/dev.oneo.nsgo.NsgoActivity --ez nsgo-fps true --es nsgo-lang de
```

On the web, put them in the query: `?nsgo-fps&nsgo-lang=de`.

Pass `nsgo.PerformanceMonitor()` to `nsgo.Run` to show the performance monitor from Go code on targets that support `--nsgo-fps`, such as sandboxed iOS apps that cannot pass launch flags to themselves.
