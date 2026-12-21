<div align="center">

# Bug Vault

**A fast, local-first desktop workspace for QA engineers.**  
Write bugs, run Qase test cases, inspect automation suites, and ship cleaner releases — all in plain files inside your own folders.

![Version](https://img.shields.io/badge/version-v0.12.1-7aa2f7?style=flat-square)
![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux-565f89?style=flat-square)
![Stack](https://img.shields.io/badge/built%20with-Wails%20v3%20%C2%B7%20Go%20%C2%B7%20Svelte%205-9ece6a?style=flat-square)
![License](https://img.shields.io/badge/license-AGPL--3.0-bb9af7?style=flat-square)

</div>

---

## Features

### Bug Tracking (`*.bugs.md`)
- Plain Markdown (Obsidian Tasks-compatible) with `severity` (`critical`–`low`), `priority` (`p0`–`p3`), and automatic created/completed timestamps.
- Auto-growing quick-add composer (dockable top or bottom), inline editing, drag-to-reorder, range drag-select, and bulk **Complete / Delete / Copy / Export**.
- Image attachments on both new and existing bugs (paste with `Ctrl+V` or attach via paperclip).
- **Export open / selected** to a single self-contained `.md` file with embedded Base64 images for easy sharing.
- Persistent **Copied** and **Exported** badges, plus **Sort by** (`Manual`, `Severity`, `Priority`, `Newest`, `Oldest`) and status/date filters.

### Test Cases & Runner (`*.cases.json`)
- Lossless **Qase JSON** editor with nested suites, metadata, steps, and `Preview` / `Rich` / `Source` views (opens in **Preview** by default).
- Side-by-side **Test Runner** with step-level statuses, actual-behavior notes, screenshot pasting/attachments, and one-click bug logging to a linked `.bugs.md` file (with safe in-place updates).
- **Retest & Run History**: status filtering, **Rerun failed** (archives the pass and resets only failed/blocked/invalid cases), **New run** archiving in `.bugvault/qase-runs.json`, and an **Execution / Run History** tab per case.
- **Qase Plugin**: pull suites/cases, smart diff-sync (create/update/delete only what changed), and push run results with uploaded attachments.

### Vaults, Files & Live Sync
- Single-project vaults with quick switching, linked external folders/files (**Sources**), collapsible **Sources** panel, **Expand all / Collapse all**, **Open in Explorer**, and right-click context menus everywhere.
- Instant `fsnotify` live reload when files or directories change externally.
- Quick-add templates for `.bugs.md`, `.cases.json`, `.md`, `.spec.ts`, `test_*.py`, `.jmx`, `.ts`, `.py`, `.txt`, `.json`, and `.yml`.

### Editor, Automation & Standards
- **Rich Markdown (`*.md`)**: TipTap v3, syntax-highlighted code blocks, YAML frontmatter properties, link popover (`Ctrl+K`), screenshot pasting, and `Rich` / `Source` toggle with line numbers.
- **Test Dashboards**: Zero-dependency parsers for Playwright (`.spec.ts`, `.test.ts`, `test_*.py`) and JMeter (`.jmx`), plus `.jtl` log editing.
- **Release Standards & Finish Gate**: Per-vault checklists (`.bugvault/standards.json`) with subtasks, custom reusable **Protocols**, and configurable `requireZeroOpenBugs` sign-off gates.
- **RTL & Customization**: Full RTL support with **Vazirmatn** (configurable font in Settings), UI scaling (`80%`–`160%`), plugin system, and built-in app logs.

---

## Keyboard Shortcuts

Shortcuts work across both Latin and non-Latin (e.g. Persian) keyboard layouts.

| Scope | Shortcut | Action |
|---|---|---|
| **Global** | `Ctrl+Shift+N` | New project vault |
| | `Ctrl+S` | Save current file |
| | `Ctrl+,` | Open Settings |
| | `Ctrl+\` | Toggle sidebar |
| | `Ctrl++` / `Ctrl+-` / `Ctrl+0` | Zoom in / out / reset |
| **Explorer** | `↑` `↓` `←` `→` `Home` `End` | Navigate tree |
| | `F2` / `Delete` | Rename / delete selected item |
| **Test Runner** | `P` / `F` / `B` / `S` / `I` | Mark Passed / Failed / Blocked / Skipped / Invalid |
| | `/` | Focus actual-behavior note box |
| | `Esc` | Unfocus note box (or close runner) |
| | `Ctrl+Enter` | Sync note & advance to next case |
| | `←` / `→` | Previous / next case |
| **Editors** | `Ctrl+B` / `Ctrl+I` / `` Ctrl+` `` | Format text |
| | `Ctrl+K` | Insert or edit link (Markdown) |

---

## Development

<details>
<summary><b>Prerequisites</b></summary>

- [Go 1.27+](https://go.dev/dl), Node 24+, and [pnpm](https://pnpm.io)
- Wails CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- **Windows installer:** [NSIS](https://nsis.sourceforge.io) (`winget install NSIS.NSIS`) and WebView2 runtime
- **Linux:** `sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev`
- **Linting:** [golangci-lint v2](https://golangci-lint.run/welcome/install/)

Run `wails3 doctor` to verify your environment.

</details>

```bash
wails3 dev            # Run with hot reload
wails3 task check     # go vet, golangci-lint, svelte-check, eslint, prettier
wails3 task test      # Go + Vitest suites
wails3 task bindings  # Regenerate TS bindings from Go services
wails3 build          # Release binary in bin/
wails3 package        # Windows NSIS installer in dist/
```

---

## Docs & License

- **Architecture & Conventions:** [AGENTS.md](AGENTS.md)
- **Plugin Development:** [docs/PLUGINS.md](docs/PLUGINS.md)
- **License:** [AGPL-3.0-or-later](LICENSE) — Copyright (c) 2026 Mohammadreza Heydari
