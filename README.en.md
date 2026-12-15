<div align="center">
  <img src="resources/icon.png" width="128" alt="mise GUI icon">
  <h1>mise GUI</h1>
  <p><a href="README.md">简体中文</a> | English</p>
</div>

A pure-Go desktop manager for [mise](https://mise.en.dev), built with [MyGo](https://github.com/egoist/mygo) (`mygo/ui` Native UI). No WebView, no frontend build chain, zero cgo (`CGO_ENABLED=0`), native GPU rendering, fast startup and low memory usage.

> Unofficial project, not affiliated with mise or MyGo. Every operation ultimately runs through your local `mise` CLI; the GUI never rewrites mise's data files directly.

## Download & Install (macOS arm64)

Recommended: install via Homebrew (own tap):

```bash
brew install --cask guaqun/tap/mise-gui
```

Or download the latest `mise-gui-*-arm64.dmg` from [Releases](https://github.com/guaqun/mise-gui/releases), open it, and drag `mise GUI.app` into Applications.

The app is not signed or notarized by Apple, so a browser download carries the quarantine flag and the first launch may report the app as "damaged" or from an unidentified developer. After dragging it into Applications, run this once in a terminal:

```bash
sudo xattr -dr com.apple.quarantine "/Applications/mise GUI.app"
```

Then open it normally. Prerequisite: [mise](https://mise.en.dev) is installed on your machine (`brew install mise` or the official installer) and available on your `PATH` or in a common location.

No prebuilt packages for Windows / Linux yet — they are untested on real hardware, please build from source and test yourself.

## Screenshots

These screenshots use sample workspace data.

![Tools & Versions](docs/screenshots/tools.png)

![Python Environment](docs/screenshots/python.png)

![Config mise.toml](docs/screenshots/config.png)

![Environment Variables](docs/screenshots/env.png)

![Health Check](docs/screenshots/doctor.png)

![Settings](docs/screenshots/settings.png)

## Platform Support

| Platform | Status |
|---|---|
| macOS (arm64) | ✅ Daily driver, verified on real hardware |
| Windows | ⚠️ Path/config-directory compatibility is handled in code (System proxy mode falls back to env vars), but **untested on real hardware — please test yourself**; issues with logs are welcome |
| Linux | ⚠️ Same as above (System proxy mode falls back to env vars), untested |

## Features

- **Tools and versions** — Sort by name, search versions, or filter for active, updatable or missing tools. Click a tool name to copy installation paths or choose a project or global version. Preview the command and scope before installing. Batch upgrades and uninstalls only affect selected tools in the current results. Filtering out a tool deselects it.
- **Project directory & mise.toml config**: switch working directory via picker, recent-directory dropdown, or drag & drop from Finder; list of loaded config files (global vs project); built-in TOML editor with syntax highlighting, unsaved-changes prompts, external-modification conflict detection, symlink-safe atomic saves, and `Cmd+S` to save and refresh.
- **Environment variables** — Compare values with the system environment, filter by source, search and copy values. Long PATH lists expand on a search match. Sensitive values are hidden again when you leave the page.
- **Health check (mise doctor)**: version, shell activation and shims status, core directory copy buttons, grouped/collapsible warnings, one-click `mise trust` for untrusted configs, full report copy.
- **Python environments (uv / .venv)**: clean separation of concerns (mise manages Python & uv versions; uv manages per-project `.venv` and dependencies with `--no-managed-python --no-python-downloads`, never downloading standalone Python or installing into system Python):
  - **Workspace details**: detects `uv` / `pyproject` / `requirements` / `venv-only` projects, `.venv` health (broken interpreter highlighted + one-click rebuild), dependency conflict checks (`uv pip check`), `uv.lock` staleness detection, searchable package list (editable packages tagged), lazy `.venv` size calculation, symlink-safe `.venv` deletion, and one-click project-local `python.uv_venv_auto` (`--local`) activation in mise.
  - **Project scan overview**: configurable scan roots with cancellable incremental scanning (max depth 4, skips `.git`/`node_modules`/`.venv` internals and symlinks, capped at 500), sorted by Broken > Missing > Healthy; click any row to inspect.
- **Settings**:
  - mise itself: current version and install method detection (Homebrew / official installer), update check, upgrade via the matching method (`brew upgrade mise` / `mise self-update`).
  - **Network proxy**: Follow System (live macOS `scutil --proxy`), Manual (HTTP/HTTPS/SOCKS5 + `NO_PROXY`, passwords redacted in UI/logs and `state.json` saved with `0600`), or Direct (strips proxy env vars); shared across both `mise` and `uv` subprocesses, with one-click connection test.
  - Go tool install location (GOBIN strategy): standalone `~/go/bin` (recommended — upgrading Go doesn't reinstall your tools) vs following the Go version, with a clear recommendation; migration scan for existing tools, existing files skipped by default, overwrite only with separate confirmation.
  - Theme: follow system / light / dark.
- **Efficiency**: `Cmd+K` command palette (pinyin keywords supported), `Cmd+1..5` / `Cmd+,` page switching, streaming long-running commands with cancel, elapsed time and completion notifications, single instance (relaunching or clicking a notification focuses the existing window), window geometry and last-page memory, command log.

## Requirements

- **Go** `1.27.4+` (to build from source)
- **mise** installed and on your `PATH` or in a common location (`/opt/homebrew/bin/mise`, `~/.local/bin/mise`)
- (Optional) MyGo CLI for hot-reload development and packaging:
  ```bash
  go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13
  ```

## Run & Package

```bash
go run .          # run directly
mygo dev          # hot-reload development
mygo build        # package native installers (macOS .app/.dmg etc.) into build/
```

Build a single executable only (trimmed release build):

```bash
CGO_ENABLED=0 go build -trimpath -tags mygo_noinspector \
  -ldflags "-s -w -X github.com/egoist/mygo.production=1" \
  -o ./build/mise-gui .
```

## Shortcuts

| Shortcut | Action |
|---|---|
| `Cmd + K` | Command palette |
| `Cmd + 1..5` | Switch Tools / Config / Env / Health Check / Python Environments |
| `Cmd + ,` | Open Settings |
| `Cmd + F` | Focus search box |
| `Cmd + R` | Refresh current directory |
| `Cmd + S` | Save on the config page |
| `Alt + Cmd + I` / `F12` | Built-in UI Inspector (dev builds) |

On Windows/Linux, `Cmd` maps to `Ctrl` (unverified on real hardware).

## Development & Testing

```bash
go test ./...
go vet ./...
```

The project uses MyGo's `ui.NewTester` for headless UI interaction tests. To debug mise command issues, click "日志" (Log) in the top-right to filter failed commands and copy their output, or run `MISE_VERBOSE=1 go run .`.

## Project Structure

```text
miseGUI/
├── main.go                 # entry, single instance, notification clicks, window reuse
├── mygo.json               # MyGo packaging config
├── resources/icon.png      # app icon
└── internal/
    ├── mise/               # mise CLI wrapper layer
    │   ├── client.go       # command execution, PATH/shims resolution, streaming output
    │   ├── tools.go        # ls/outdated/install/use/upgrade/uninstall
    │   ├── config.go       # config read/write, atomic save, symlink handling
    │   ├── env.go          # env parsing
    │   ├── doctor.go       # doctor structured parsing and warning grouping
    │   ├── settings.go     # go.set_gobin, Go tool migration scan
    │   └── self_update.go  # mise version check and upgrade
    └── app/                # MyGo Native UI layer
        ├── app.go          # main layout, sidebar, command palette
        ├── state.go        # reactive Signal/Memo state and async task scheduling
        ├── persist.go      # working directory / recent dirs / window geometry / theme persistence
        ├── styles.go       # styles and light/dark color schemes
        ├── tools_view.go   # Tools & Versions page
        ├── config_view.go  # config editor page
        ├── env_view.go     # Environment Variables page
        ├── doctor_view.go  # Health Check page
        └── settings_view.go# Settings page
```

## License

MIT
