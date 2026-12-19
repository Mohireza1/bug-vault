# Bug Vault

Write, organize and share the bugs you find as a QA engineer. A fast, light, native desktop app
(Windows and Linux): an Obsidian-style vault of markdown bug notes with screenshots, a Playwright
test dashboard, and git backup.

> **Status:** foundation only. The app is an empty shell; features are built on top of it next.

Built with [Wails v3](https://v3.wails.io) (Go) + Svelte 5 + TypeScript + Tailwind CSS v4.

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
wails3 task test      # go test + vitest
wails3 task bindings  # regenerate TS bindings from Go services
wails3 build          # release binary in bin/
wails3 package        # Windows installer (NSIS) in dist/
```

## Layout

See [AGENTS.md](AGENTS.md) for the folder map, layering rules and conventions.

## License

[MIT](LICENSE)
