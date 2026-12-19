# Bug Vault

Write, organize and share the bugs you find as a QA engineer. A fast, light, native desktop app
(Windows and Linux) built with [Wails v3](https://v3.wails.io) (Go) + Svelte 5 + TypeScript + Tailwind CSS v4.

> **Current version:** `v0.2.0`

## Features

- **Project vaults & linked sources**
  - Create single-project vaults with a 2-step setup: pick a template (`QA Standard`, `Playwright (TS)`, `Playwright (Python)`, or `Blank`), then optionally link scattered external source folders.
  - Switch between recent vaults quickly from the sidebar dropdown (`Ctrl+Shift+N` for a new vault).
  - Browse linked source directories read-only right inside the Explorer, with one-click **bulk copy** of all source paths.
- **In-app file tree**
  - Quick-add menu for supported file types (`.bugs.md`, `.md`, `.txt`, `.json`, `.yml`), folders, inline rename (`F2`), inline delete confirm (`Del`), arrow-key navigation, and iconized right-click context menus.
- **Bug Tracker (`*.bugs.md`)**
  - Obsidian Tasks-compatible markdown with enforced `severity` (`critical` / `high` / `medium` / `low`), `priority` (`p0`–`p3`), and automatic `created` / `completed` timestamps.
  - Inline markdown formatting in bug titles (`**bold**`, `*italic*`, `~~strike~~`, `` `code` ``), pill selectors in quick-add, hover quick-pickers on entries, **Telegram-style drag + checkbox multi-select** with `Copy selected`, and a `Tracker` / `Source` toggle.
- **Rich Markdown Editor (`*.md`)**
  - TipTap v3 rich editor with native markdown serialization, syntax-highlighted code blocks (`lowlight`), `Tab` / `Shift+Tab` indent inside code blocks, editable YAML frontmatter `Properties`, `Ctrl+V` screenshot pasting into `attachments/`, floating selection toolbar (appears after selection finishes), iconized context menu with `Format` / `Insert` submenus, and `Rich` / `Source` toggle.
  - Also supports plain text editing (`TextEditor`) and inline image preview (`ImageViewer`).
- **Playwright Test Dashboard (`*.spec.ts`, `*.test.ts`, `test_*.py`, `*_test.py`)**
  - Displays nested suites, test titles, descriptions/docstrings, tags, `test.step(...)` steps, and static skip/only states with search and filters (no raw code viewer).
- **Release Standards & Finish Project Gate**
  - Dedicated per-vault quality checklist (`.bugvault/standards.json`) with extendable standards and subtasks.
  - Parent standards stay locked until all subtasks are complete.
  - **Finish project** gate is enforced in both UI and Go: requires **0 open bugs across all `*.bugs.md` files** and **100% standards completion**.
- **Settings & Polish**
  - Resizable sidebar (`180px`–`480px`), UI scaling (`Ctrl++` / `Ctrl+-` / `Ctrl+0`, 80%–160%), configurable auto-save delay, and Settings modal (`Ctrl+,`).

## Shortcuts

| Shortcut | Action |
|---|---|
| `Ctrl+Shift+N` | New project vault |
| `Ctrl+S` | Save current file |
| `Ctrl+,` | Open settings |
| `Ctrl++` / `Ctrl+-` / `Ctrl+0` | Zoom in / out / reset |
| `↑` `↓` `←` `→` `Home` `End` | Navigate Explorer tree |
| `F2` / `Delete` | Rename / delete selected item |
| `Ctrl+B` / `Ctrl+I` / `` Ctrl+` `` | Format text (Markdown editor & Bug Tracker inputs) |

## Prerequisites

**Windows**
- [Go 1.27+](https://go.dev/dl)
- Node 24+ and [pnpm](https://pnpm.io)
- Wails CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- [NSIS](https://nsis.sourceforge.io) (only to build the installer): `winget install NSIS.NSIS`
- golangci-lint v2 (only for `check`): <https://golangci-lint.run/welcome/install/>
- WebView2 runtime (preinstalled on Windows 11)

**Linux**
- Same as above, plus: `sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`

Run `wails3 doctor` to verify your setup.

## Commands

```
wails3 dev            # run with hot reload
wails3 task check     # go vet, golangci-lint, svelte-check, eslint, prettier
wails3 task test      # go test + vitest (unit + component tests)
wails3 task bindings  # regenerate TS bindings from Go services
wails3 build          # release binary in bin/
wails3 package        # Windows installer (NSIS) in dist/
```

## Layout

See [AGENTS.md](AGENTS.md) for the folder map, layering rules and conventions.

## License

[MIT](LICENSE)
