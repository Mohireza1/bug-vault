# Building Plugins for Bug Vault

Bug Vault uses a lightweight **first-party plugin registry** built directly into Go + Svelte 5. There is no runtime interpreter or dynamic `.so` loader — plugins stay fast, type-safe, zero-bloat, and strictly follow the layering rules in [AGENTS.md](../AGENTS.md).

The **Qase** plugin (`id: "qase"`) is the reference implementation.

---

## How it works

```
internal/core/plugins/plugins.go      plugin registry + plugins.json state (pure Go, no Wails)
internal/core/<plugin>/               your plugin's pure logic & HTTP client + tests
internal/services/plugin_service.go   exposes List() and SetEnabled(id, bool)
internal/services/<plugin>_service.go thin Wails service gated by plugins.IsEnabled(...)
frontend/src/lib/ipc/index.ts         re-exports generated bindings
frontend/src/lib/state/plugins.svelte.ts reactive enabled/disabled store
frontend/src/lib/components/SettingsModal.svelte   generic Plugins tab + optional Configure UI
```

Enabled/disabled state is persisted atomically in **`<AppData>/BugVault/plugins.json`**. Secrets/tokens must **always** be stored outside any vault (e.g., `<AppData>/BugVault/<plugin>.json` with `0600` permissions), never inside a project folder where they could be committed to git.

---

## Step-by-step: add a new plugin

Suppose you are adding a **`linear`** plugin (`id: "linear"`).

### 1. Register the plugin descriptor

Edit `internal/core/plugins/plugins.go`:

```go
const (
    IDQase   = "qase"
    IDLinear = "linear"
)
```

Add an entry inside `Registry()`:

```go
{
    ID:           IDLinear,
    Name:         "Linear",
    Description:  "Create Linear issues from tracked *.bugs.md entries.",
    Version:      "1.0.0",
    Author:       "Bug Vault",
    Category:     "issue-tracking",
    Capabilities: []string{"create-issues"},
    BuiltIn:      true,
    Configurable: true, // set false if the plugin needs no settings panel
},
```

| Field | Purpose |
|---|---|
| `ID` | Stable lowercase slug used in `plugins.json` and `pluginsStore.isEnabled(id)`. |
| `Category` | Short badge shown on the plugin card (e.g. `test-management`, `issue-tracking`, `notifications`). |
| `Capabilities` | Declarative capability tags for future discovery/filtering. |
| `BuiltIn` | `true` for first-party plugins compiled into the app. |
| `Configurable` | Shows a **Configure** button on the card when the plugin is enabled. |

### 2. Implement pure plugin logic

Create `internal/core/<plugin>/`:

- **Do not import Wails** in `internal/core/` — keep it fast to compile and easy to test with `httptest.Server`.
- Prefer the Go standard library (`net/http`, `encoding/json`) over adding new dependencies.
- Store credentials in `<dataDir>/<plugin>.json` using atomic temp-file writes (`0600`).
- Return a **masked** config view (`ConfigView{HasToken, MaskedToken, ...}`) to the frontend so raw API tokens are never sent back to the webview.
- Add `*_test.go` unit tests covering auth errors, parsing, and config round-trips.

See [internal/core/qase/config.go](../internal/core/qase/config.go) and [internal/core/qase/client.go](../internal/core/qase/client.go).

### 3. Add a thin Wails service

Create `internal/services/<plugin>_service.go`:

- Gate **every** remote/mutating action on `plugins.IsEnabled(s.dataDir, plugins.IDLinear)` and return `*apperr.Error` (`apperr.KindInvalid`) if disabled:

```go
if !plugins.IsEnabled(s.dataDir, plugins.IDLinear) {
    return nil, apperr.New(apperr.KindInvalid, "Linear plugin is disabled (enable it in Settings → Plugins)")
}
```

- When writing into the active vault, reject `@src/` virtual paths (`rejectSourceVirtualPath`) and write through `vault.WriteFile` so `.bugvault/` protection and symlink checks stay enforced.
- Register the service in `main.go`:

```go
application.NewService(services.NewLinearService(dataDir)),
```

### 4. Regenerate bindings and export in IPC

Run:

```powershell
wails3 generate bindings -f '-tags production' -clean=true -ts -i
```

Re-export the service and its types from `frontend/src/lib/ipc/index.ts`. **Never** import `frontend/bindings/` directly from Svelte components.

### 5. Wire the UI

- **Settings → Plugins** (`frontend/src/lib/components/SettingsModal.svelte`):
  - Your plugin card, version badge, category badge, and **On/Off** switch appear **automatically** from `pluginsStore.plugins`.
  - If `configurable: true`, render your configuration form when `configuringPluginId === "linear"`.
- **Feature entry points** (toolbar buttons, context menu actions, panels):
  - Always gate plugin UI behind:

```svelte
{#if pluginsStore.isEnabled("linear")}
  ...
{/if}
```

- Follow the UI conventions in `AGENTS.md`: Svelte 5 runes only, Tailwind theme tokens (no raw hex), compact icon-first buttons, `dir="auto"` for user-authored text (Persian/RTL support).

---

## Integrating with the Test Runner plugin (`id: "test-runner"`)

The built-in **Test Runner** plugin manages **isolated, switchable test runs** per `*.cases.json` file in **`<vaultPath>/.bugvault/test-runs.json`**, completely decoupled from Qase or any other provider.

Each run record (`runner.RunRecord` in `internal/core/runner/runs.go`) has:

| Field | Purpose |
|---|---|
| `id`, `name`, `createdAt` | Unique run identifier, display name, and creation timestamp. |
| `scopeCaseIds?` | Optional allowlist of case IDs (used by retest runs so results never spill from other runs). |
| `resultsJson?` | JSON-encoded `QaseRunMap` holding this run's independent statuses, steps, notes, and attachments. |
| `externalRefs?` | Map of `pluginId -> { runId?, url?, pushedAt? }` where any plugin records its own sync state. |

To make a new plugin compatible with the Test Runner:

1. Read the active run's `results` and `name` via `RunnerService.GetRunsState(relPath)` (or `runner.LoadFileRuns` in Go).
2. Push those results to your remote service.
3. Stamp `externalRefs["<your-plugin-id>"] = { runId, url, pushedAt }` on that specific run and save back via `RunnerService.SaveRunsState` (or `runner.SaveFileRuns`).

Legacy `.bugvault/qase-runs.json` files are migrated transparently on first read when `test-runs.json` has no entry for a file.

### 6. Test & verify

```powershell
go test ./...
cd frontend
pnpm.cmd run format:check
pnpm.cmd run check
pnpm.cmd run lint
pnpm.cmd run test
```

Add:
- Go unit tests in `internal/core/<plugin>/*_test.go` using `httptest.Server`.
- A test in `frontend/src/lib/components/SettingsModal.test.ts` if you add a settings form or toggle behavior.

---

## Reference checklist

- [ ] Descriptor added to `internal/core/plugins/plugins.go`
- [ ] Pure logic + `httptest` tests in `internal/core/<plugin>/`
- [ ] Secrets stored in `<AppData>/BugVault/<plugin>.json` (never inside vaults)
- [ ] Raw token never returned to frontend (use masked `ConfigView`)
- [ ] Service methods check `plugins.IsEnabled(...)` and map errors with `apperr`
- [ ] Registered in `main.go` and bindings regenerated
- [ ] Exported through `frontend/src/lib/ipc/index.ts`
- [ ] UI entry points gated on `pluginsStore.isEnabled("<id>")`
- [ ] `go test ./...`, `svelte-check`, `eslint`, and `vitest` all pass
