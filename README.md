<div align="center">

<img src="build/appicon.png" alt="Bug Vault" width="84" />

# Bug Vault

**Local-first desktop workspace for QA engineers.**  
Plain files. Native speed. Zero cloud lock-in.

[![Release](https://img.shields.io/badge/release-v0.13.10-7da2f7?style=flat-square)](https://github.com/Mohireza1/bug-vault/releases)
![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux-2e2e33?style=flat-square)
![Stack](https://img.shields.io/badge/Wails%20v3%20%C2%B7%20Go%20%C2%B7%20Svelte%205-7ee7a8?style=flat-square)
[![License](https://img.shields.io/badge/license-AGPL--3.0-f5c97a?style=flat-square)](LICENSE)

[Download Latest Release](https://github.com/Mohireza1/bug-vault/releases/latest) · [Plugin Guide](docs/PLUGINS.md) · [Architecture](AGENTS.md)

</div>

---

## Why Bug Vault?

Most QA tools trap your bug reports, test cases, and release notes in slow web tabs.  
Bug Vault keeps every project as a **plain folder on disk**—open it in Git, VS Code, or Obsidian anytime—while giving you a fast native UI built specifically for QA workflows.

## What's Inside

| Area | Files | Highlights |
|---|---|---|
| **Bug Tracker** | `*.bugs.md` | Severity (`critical`–`low`), priority (`p0`–`p3`), drag-reorder, bulk actions, pasted screenshots, and self-contained Base64 Markdown export |
| **Test Cases** | `*.cases.json` | Lossless Qase-compatible JSON editor (`Run` / `Cases` / `JSON`), nested suites, step editor, and explicit two-way bug ↔ case linking |
| **Notes & Specs** | `*.md` | TipTap v3 rich editor, YAML frontmatter, syntax-highlighted code blocks, link popover, pasted images, and `Rich` / `Source` toggle |
| **Automation** | `.spec.ts`, `test_*.py`, `.jmx` | Zero-dependency Playwright & JMeter dashboards with `Rich` / `Source` view |
| **Release Gate** | `.bugvault/standards.json` | Per-vault checklists with subtasks, reusable custom **Protocols**, and a Finish Project sign-off gate |
| **Workspace** | Vaults & Sources | Multi-vault switcher, linked external folders/files (**Sources**), live `fsnotify` reload, RTL/Vazirmatn support, proportional font sizing (`11–18px`), UI zoom (`80–200%`), and remappable hotkeys |

## First-Party Plugins

Toggle any plugin in **Settings → Plugins**—every plugin is decoupled and optional.

| Plugin | What it adds |
|---|---|
| **Test Runner** *(on by default)* | Side-by-side step-by-step runner, isolated switchable runs (`.bugvault/test-runs.json`), retest failed, per-case history, and one-click bug logging |
| **Qase** | Pull suites/cases from Qase, diff-sync only changed items, and push run results with uploaded attachments |
| **Git Sync** | Back up a single vault or a shared parent folder of vaults, one-click Sync, Clone/Restore on a new machine, and scoped HTTPS PAT or SSH auth |
| **QA Stats & Badges** | Local-only gamification (`stats.json`): 15 ranks, 29 badges, 8-chapter Story Campaign, 3 Daily Quests, pixel sprites, and shareable Release Wrapped cards |

Want to build a plugin? See [docs/PLUGINS.md](docs/PLUGINS.md).

---

## Install

Grab the prebuilt **Windows installer** or **Linux binary** from [GitHub Releases](https://github.com/Mohireza1/bug-vault/releases/latest).

<details>
<summary><b>Build from source</b></summary>

**Prerequisites:** [Go 1.27+](https://go.dev/dl), Node 24+, [pnpm](https://pnpm.io), and `wails3` (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).  
**Linux:** `sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev`  
**Windows installer:** [NSIS](https://nsis.sourceforge.io) + WebView2 runtime.

```bash
wails3 dev            # Hot-reload dev mode
wails3 task check     # go vet, golangci-lint, svelte-check, eslint, prettier
wails3 task test      # Go + Vitest suites
wails3 task bindings  # Regenerate TS bindings
wails3 build          # Release binary -> bin/
wails3 package        # Windows NSIS installer -> dist/
```

</details>

<details>
<summary><b>Default keyboard shortcuts</b> (remappable in Settings · layout-independent)</summary>

| Scope | Shortcut | Action |
|---|---|---|
| **Global** | `Ctrl+Shift+N` / `Ctrl+S` / `Ctrl+,` / `Ctrl+\` | New vault / Save / Settings / Toggle sidebar |
| | `Ctrl++` / `Ctrl+-` / `Ctrl+0` | Zoom in / out / reset |
| **Explorer** | `↑` `↓` `←` `→` `F2` `Delete` | Navigate, rename, delete |
| **Runner** | `P` `F` `B` `S` `I` · `/` · `Ctrl+Enter` · `←`/`→` | Set status · focus note · next case · navigate |
| **Editors** | `Ctrl+B` / `Ctrl+I` / `` Ctrl+` `` / `Ctrl+K` | Bold / Italic / Code / Link |

</details>

---

**License:** [AGPL-3.0-or-later](LICENSE) · Copyright © 2026 Mohammadreza Heydari
