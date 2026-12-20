# Bug Vault

Write, organize and share the bugs you find as a QA engineer. A fast, light, native desktop app
(Windows and Linux) built with [Wails v3](https://v3.wails.io) (Go) + Svelte 5 + TypeScript + Tailwind CSS v4.

> **Current version:** `v0.8.1`

## Features

- **Project vaults, custom protocols & linked sources**
  - Create single-project vaults with a configurable protocol and template (`QA Standard`, `Playwright (TS)`, `Playwright (Python)`, or `Blank`).
  - New vaults start with **no protocol** (`None`) by default; a single read-only **`Example`** template is included to duplicate and customize.
  - Create, edit, duplicate, drag-to-reorder standards/subtasks, and delete your own custom protocols in **Settings → Protocols** (`Ctrl+,`).
  - Link scattered external **folders and individual files** into the Explorer (`@src/<id>`), with one-click **bulk copy** of all source paths.
  - Switch between recent vaults quickly from the sidebar dropdown (`Ctrl+Shift+N` for a new vault).
- **In-app file tree**
  - Quick-add menu for `.bugs.md`, `.cases.json` (Qase), `.md`, `.spec.ts`, `test_*.py`, `.jmx`, `.ts`, `.py`, `.txt`, `.json`, and `.yml`.
  - Inline rename (`F2`), inline delete confirm (`Del`), arrow-key navigation, iconized right-click context menus, resizable sidebar (`180px`–`480px`), resizable Sources panel, and sidebar toggle (`Ctrl+\`).
- **Bug Tracker (`*.bugs.md`)**
  - Obsidian Tasks-compatible markdown with enforced `severity` (`critical` / `high` / `medium` / `low`), `priority` (`p0`–`p3`), and automatic `created` / `completed` timestamps.
  - Inline markdown formatting in bug titles (`**bold**`, `*italic*`, `~~strike~~`, `` `code` ``), pill selectors in quick-add, hover quick-pickers on entries, **Telegram-style drag + checkbox multi-select** with `Copy selected`, and a `Tracker` / `Source` toggle.
- **Test Cases — Qase JSON (`*.cases.json` & Qase exports)**
  - Lossless Qase schema support (matches Qase export/import files directly, preserving `null` fields, Unicode/RTL text, custom fields, and params).
  - Expandable suite & case editor with `dir="auto"` RTL support, metadata selects (`priority`, `severity`, `type`, `behavior`, `automation`, `status`, `layer`, `is_flaky`), numbered steps (`action`, `expected_result`, `data`), **+ Suite / + Case / + Step**, **Copy JSON**, search/priority filter, and `Rich` / `Source` toggle.
- **Rich Markdown Editor (`*.md`)**
  - TipTap v3 rich editor with native markdown serialization, syntax-highlighted code blocks (`lowlight`), `Tab` / `Shift+Tab` indent inside code blocks, editable YAML frontmatter `Properties`, `Ctrl+V` screenshot pasting into `attachments/`.
  - Inline **Link** insert/edit popover (`Ctrl+K`) with URL scheme validation, floating selection toolbar, iconized context menu with `Format` / `Insert` submenus, and `Rich` / `Source` toggle.
  - Distraction-free full-height canvas (no redundant top header bar), plain text code editing with scroll-synced **line-number gutters** (`TextEditor` and Markdown Source mode), and inline image preview (`ImageViewer`).
- **Playwright & JMeter Test Dashboard (`*.spec.ts`, `*.test.ts`, `test_*.py`, `*_test.py`, `*.jmx`)**
  - Parses Playwright TS/JS, Playwright Python, and JMeter `.jmx` XML test plans (ThreadGroups, virtual users, ramp-up, loops, duration, HTTP samplers, enabled/disabled state) with zero external dependencies.
  - Also supports `.jtl` result logs as editable text with line numbers.
  - Built-in **`Rich` / `Source`** toggle: view sleek suites/samplers in Rich mode, or edit raw source with line numbers and auto-reparse on return.
- **Release Standards & Finish Project Gate**
  - Dedicated per-vault quality checklist (`.bugvault/standards.json`) with extendable standards and subtasks.
  - Parent standards stay locked until all subtasks are complete.
  - **Finish project** gate is enforced in both UI and Go according to the vault's protocol (`requireZeroOpenBugs` + 100% standards completion).
- **Settings & Polish**
  - Resizable panels, UI scaling (`Ctrl++` / `Ctrl+-` / `Ctrl+0`, 80%–160%), configurable auto-save delay, protocol manager, minimalist app icon, and Settings modal (`Ctrl+,`).

## Shortcuts

| Shortcut | Action |
|---|---|
| `Ctrl+Shift+N` | New project vault |
| `Ctrl+S` | Save current file |
| `Ctrl+,` | Open settings & protocol manager |
| `Ctrl+\` | Toggle sidebar |
| `Ctrl+K` | Insert or edit link (Markdown editor) |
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
- Same as above, plus: `sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev`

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

See [AGENTS.md](AGENTS.md) for the folder map, layering rules and conventions, and [docs/PLUGINS.md](docs/PLUGINS.md) to build plugins (like the bundled **Qase** plugin).

## License

[MIT](LICENSE)
