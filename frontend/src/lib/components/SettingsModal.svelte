<script lang="ts">
  import { onDestroy, tick } from "svelte";
  import { flip } from "svelte/animate";
  import { findVerticalDropIndex, moveItem } from "../editor/reorder";
  import {
    AppService,
    call,
    type AppInfo,
    type StandardItem,
    type VaultProtocol,
    errorMessage,
  } from "../ipc";
  import {
    AUTOSAVE_OPTIONS,
    DEFAULT_BUG_BATCH_GAP_MINUTES,
    FONT_OPTIONS,
    MAX_BUG_BATCH_GAP_MINUTES,
    MAX_FONT_SIZE,
    MAX_SCALE,
    MAX_SIDEBAR_WIDTH,
    MIN_BUG_BATCH_GAP_MINUTES,
    MIN_FONT_SIZE,
    MIN_SCALE,
    MIN_SIDEBAR_WIDTH,
    uiStore,
  } from "../state/ui.svelte";
  import { vaultStore } from "../state/vault.svelte";
  import { pluginsStore } from "../state/plugins.svelte";
  import { PLUGIN_UI_REGISTRY } from "../plugins/registry";
  import {
    KEYBINDING_DEFS,
    eventToCombo,
    formatComboParts,
    keybindingsStore,
    type KeybindingId,
  } from "../state/keybindings.svelte";

  interface Props {
    info: AppInfo | null;
  }

  let { info }: Props = $props();

  interface DraftSubtask {
    _key: number;
    id: string;
    title: string;
  }

  interface DraftStandard {
    _key: number;
    id: string;
    title: string;
    subtasks: DraftSubtask[];
  }

  let draftKeySeq = 1;
  function nextKey(): number {
    return draftKeySeq++;
  }

  let activeTab = $state<
    "general" | "animations" | "keybindings" | "protocols" | "plugins" | "logs"
  >("general");
  let animPreviewKey = $state(0);
  let recordingBindingId = $state<KeybindingId | null>(null);
  let bindingConflict = $state<string | null>(null);

  const TAB_META = {
    general: { title: "General", subtitle: "Appearance & editor" },
    animations: { title: "Animations", subtitle: "Motion & interactive transitions" },
    keybindings: {
      title: "Keybindings",
      subtitle: "Click any shortcut to rebind it (works on non-Latin layouts)",
    },
    protocols: { title: "Protocols", subtitle: "Reusable release standards and sign-off rules" },
    plugins: { title: "Plugins", subtitle: "Optional integrations & extras" },
    logs: { title: "Logs", subtitle: "App diagnostics" },
  } as const;

  const globalBindings = KEYBINDING_DEFS.filter((d) => d.scope === "global");
  const runnerBindings = KEYBINDING_DEFS.filter((d) => d.scope === "runner");

  function stopRecording(): void {
    recordingBindingId = null;
    bindingConflict = null;
  }

  function startRecording(id: KeybindingId): void {
    if (recordingBindingId === id) {
      stopRecording();
      return;
    }
    recordingBindingId = id;
    bindingConflict = null;
  }
  let configuringPluginId = $state<string | null>(null);
  let editing = $state(false);
  let draftId = $state("");
  let draftName = $state("");
  let draftDescription = $state("");
  let draftAskSources = $state(false);
  let draftRequireZero = $state(true);
  let draftStandards = $state<DraftStandard[]>([]);
  let protoError = $state<string | null>(null);
  let savingProto = $state(false);

  // Logs viewer state
  interface ParsedLogEntry {
    raw: string;
    time: string;
    level: string;
    msg: string;
    extra: string;
  }
  let logPath = $state("");
  let logLines = $state<string[]>([]);
  let logLevelFilter = $state<"ALL" | "INFO" | "WARN" | "ERROR">("ALL");
  let logQuery = $state("");
  let logLoading = $state(false);
  let logError = $state<string | null>(null);
  let logCopied = $state(false);
  let logSeq = 0;
  let logCopiedTimer: ReturnType<typeof setTimeout> | null = null;

  onDestroy(() => {
    if (logCopiedTimer) clearTimeout(logCopiedTimer);
  });

  const parsedLogs = $derived.by<ParsedLogEntry[]>(() =>
    [...logLines].reverse().map((line) => {
      try {
        const obj = JSON.parse(line) as Record<string, unknown>;
        const time = typeof obj.time === "string" ? obj.time.slice(11, 19) : "";
        const level = typeof obj.level === "string" ? obj.level.toUpperCase() : "INFO";
        const msg = typeof obj.msg === "string" ? obj.msg : line;
        const extras: string[] = [];
        for (const [k, v] of Object.entries(obj)) {
          if (k === "time" || k === "level" || k === "msg") continue;
          extras.push(`${k}=${typeof v === "string" ? v : JSON.stringify(v)}`);
        }
        return { raw: line, time, level, msg, extra: extras.join(" ") };
      } catch {
        return { raw: line, time: "", level: "INFO", msg: line, extra: "" };
      }
    }),
  );

  const filteredLogs = $derived(
    parsedLogs.filter((entry) => {
      if (logLevelFilter !== "ALL" && entry.level !== logLevelFilter) return false;
      const q = logQuery.trim().toLowerCase();
      if (!q) return true;
      return entry.raw.toLowerCase().includes(q);
    }),
  );

  async function loadLogs(): Promise<void> {
    const seq = ++logSeq;
    logLoading = true;
    logError = null;
    try {
      const snap = await call(AppService.GetLogs(300));
      if (seq !== logSeq) return;
      logPath = snap.path;
      logLines = snap.lines ?? [];
    } catch (e) {
      if (seq !== logSeq) return;
      logError = errorMessage(e);
    } finally {
      if (seq === logSeq) logLoading = false;
    }
  }

  async function copyLogs(): Promise<void> {
    logError = null;
    try {
      await navigator.clipboard.writeText(logLines.join("\n"));
      logCopied = true;
      if (logCopiedTimer) clearTimeout(logCopiedTimer);
      logCopiedTimer = setTimeout(() => (logCopied = false), 1400);
    } catch {
      logError = "Could not copy logs.";
    }
  }

  async function clearLogs(): Promise<void> {
    logError = null;
    try {
      await call(AppService.ClearLogs());
      logLines = [];
    } catch (e) {
      logError = errorMessage(e);
    }
  }

  async function openLogsFolder(): Promise<void> {
    logError = null;
    try {
      await call(AppService.OpenLogsFolder());
    } catch (e) {
      logError = errorMessage(e);
    }
  }

  function logLevelClass(level: string): string {
    if (level === "ERROR") return "bg-danger/20 text-danger";
    if (level === "WARN") return "bg-h3/20 text-h3";
    return "bg-accent/15 text-accent";
  }

  let activePluginSettingsForm = $derived(
    configuringPluginId ? (PLUGIN_UI_REGISTRY[configuringPluginId]?.settingsForm ?? null) : null,
  );

  // Pointer-driven live drag-and-drop state for reordering standards and subtasks
  let dragStdKey = $state<number | null>(null);
  let dragSub = $state<{ stdKey: number; subKey: number } | null>(null);
  let dragOriginStandards: DraftStandard[] | null = null;
  let dragPointer = $state<{ x: number; y: number } | null>(null);
  let dragGrabOffset = $state({ x: 20, y: 14 });
  let dragCardWidth = $state(340);
  let dragPreviewLabel = $state("");

  let dialogEl = $state<HTMLElement | null>(null);
  let previousFocus: HTMLElement | null = null;

  $effect(() => {
    if (uiStore.settingsOpen) {
      previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      stopRecording();
      activeTab = "general";
      configuringPluginId = null;
      logError = null;
      logQuery = "";
      logLevelFilter = "ALL";
      pluginsStore.error = null;
      editing = false;
      protoError = null;
      queueMicrotask(() => {
        dialogEl?.querySelector<HTMLElement>("button, input")?.focus();
      });
    } else {
      resetDragState(true);
      stopRecording();
      if (previousFocus) {
        const target = previousFocus;
        previousFocus = null;
        queueMicrotask(() => target.focus());
      }
    }
  });

  function close(): void {
    resetDragState(true);
    stopRecording();
    uiStore.settingsOpen = false;
  }

  function toDraftStandards(items: StandardItem[] | null): DraftStandard[] {
    return (items ?? []).map((s) => ({
      _key: nextKey(),
      id: s.id,
      title: s.title,
      subtasks: (s.subtasks ?? []).map((st) => ({ _key: nextKey(), id: st.id, title: st.title })),
    }));
  }

  function startNewProtocol(): void {
    draftId = "";
    draftName = "";
    draftDescription = "";
    draftAskSources = false;
    draftRequireZero = true;
    draftStandards = [{ _key: nextKey(), id: "", title: "", subtasks: [] }];
    protoError = null;
    editing = true;
  }

  function startEditProtocol(p: VaultProtocol): void {
    draftId = p.id;
    draftName = p.name;
    draftDescription = p.description;
    draftAskSources = p.askSources;
    draftRequireZero = p.requireZeroOpenBugs;
    draftStandards = toDraftStandards(p.standards);
    protoError = null;
    editing = true;
  }

  function startDuplicateProtocol(p: VaultProtocol): void {
    draftId = "";
    draftName = `${p.name} Copy`;
    draftDescription = p.description;
    draftAskSources = p.askSources;
    draftRequireZero = p.requireZeroOpenBugs;
    draftStandards = toDraftStandards(p.standards);
    protoError = null;
    editing = true;
  }

  async function addStandard(): Promise<void> {
    const key = nextKey();
    draftStandards = [...draftStandards, { _key: key, id: "", title: "", subtasks: [] }];
    await tick();
    const el = document.querySelector<HTMLElement>(`[data-proto-std-key="${key}"]`);
    el?.scrollIntoView({ behavior: "smooth", block: "nearest" });
    el?.querySelector<HTMLInputElement>("input[type='text'], input:not([type])")?.focus();
  }

  function removeStandard(index: number): void {
    draftStandards = draftStandards.filter((_, i) => i !== index);
  }

  function updateStandardTitle(index: number, value: string): void {
    const item = draftStandards[index];
    if (item) item.title = value;
  }

  async function addSubtask(stdIndex: number): Promise<void> {
    const item = draftStandards[stdIndex];
    if (item) {
      const key = nextKey();
      item.subtasks = [...item.subtasks, { _key: key, id: "", title: "" }];
      await tick();
      const el = document.querySelector<HTMLElement>(`[data-proto-sub-key="${key}"]`);
      el?.scrollIntoView({ behavior: "smooth", block: "nearest" });
      el?.querySelector<HTMLInputElement>("input[type='text'], input:not([type])")?.focus();
    }
  }

  function resetDragState(revert = false): void {
    if (revert && dragOriginStandards) {
      draftStandards = dragOriginStandards;
    }
    dragStdKey = null;
    dragSub = null;
    dragOriginStandards = null;
    dragPointer = null;
    dragPreviewLabel = "";
  }

  function startStdDrag(e: PointerEvent, std: DraftStandard): void {
    if (e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    const card = (e.currentTarget as HTMLElement | null)?.closest<HTMLElement>(
      "[data-proto-std-key]",
    );
    const rect = card?.getBoundingClientRect();
    const scale = uiStore.scale || 1;
    if (rect) {
      dragGrabOffset = {
        x: Math.min(rect.width / scale - 20, Math.max(10, (e.clientX - rect.left) / scale)),
        y: Math.min(rect.height / scale - 10, Math.max(8, (e.clientY - rect.top) / scale)),
      };
      dragCardWidth = Math.min(520, Math.max(220, rect.width / scale));
    } else {
      dragGrabOffset = { x: 20, y: 14 };
      dragCardWidth = 340;
    }
    dragOriginStandards = draftStandards.map((s) => ({
      ...s,
      subtasks: s.subtasks.map((st) => ({ ...st })),
    }));
    dragSub = null;
    dragStdKey = std._key;
    dragPointer = { x: e.clientX, y: e.clientY };
    dragPreviewLabel = std.title.trim() || "Untitled standard";
  }

  function startSubDrag(e: PointerEvent, std: DraftStandard, sub: DraftSubtask): void {
    if (e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    const row = (e.currentTarget as HTMLElement | null)?.closest<HTMLElement>(
      "[data-proto-sub-key]",
    );
    const rect = row?.getBoundingClientRect();
    const scale = uiStore.scale || 1;
    if (rect) {
      dragGrabOffset = {
        x: Math.min(rect.width / scale - 20, Math.max(10, (e.clientX - rect.left) / scale)),
        y: Math.min(rect.height / scale - 8, Math.max(6, (e.clientY - rect.top) / scale)),
      };
      dragCardWidth = Math.min(480, Math.max(200, rect.width / scale));
    } else {
      dragGrabOffset = { x: 18, y: 12 };
      dragCardWidth = 300;
    }
    dragOriginStandards = draftStandards.map((s) => ({
      ...s,
      subtasks: s.subtasks.map((st) => ({ ...st })),
    }));
    dragStdKey = null;
    dragSub = { stdKey: std._key, subKey: sub._key };
    dragPointer = { x: e.clientX, y: e.clientY };
    dragPreviewLabel = sub.title.trim() || "Untitled subtask";
  }

  function handleProtoPointerMove(e: PointerEvent): void {
    if (dragStdKey === null && !dragSub) return;
    if ((e.buttons & 1) === 0) {
      resetDragState(false);
      return;
    }
    dragPointer = { x: e.clientX, y: e.clientY };
    if (!dialogEl) return;
    if (dragStdKey !== null) {
      const els = Array.from(dialogEl.querySelectorAll<HTMLElement>("[data-proto-std-key]"));
      const curIdx = els.findIndex((el) => Number(el.dataset.protoStdKey) === dragStdKey);
      if (curIdx === -1) return;
      const targetIdx = findVerticalDropIndex(els, e.clientY, curIdx);
      if (targetIdx !== -1 && targetIdx !== curIdx) {
        draftStandards = moveItem(draftStandards, curIdx, targetIdx);
      }
      return;
    }
    if (dragSub) {
      const parent = dialogEl.querySelector<HTMLElement>(
        `[data-proto-std-key="${dragSub.stdKey}"]`,
      );
      if (!parent) return;
      const els = Array.from(parent.querySelectorAll<HTMLElement>("[data-proto-sub-key]"));
      const curIdx = els.findIndex((el) => Number(el.dataset.protoSubKey) === dragSub!.subKey);
      if (curIdx === -1) return;
      const targetIdx = findVerticalDropIndex(els, e.clientY, curIdx);
      if (targetIdx !== -1 && targetIdx !== curIdx) {
        const stdIdx = draftStandards.findIndex((s) => s._key === dragSub!.stdKey);
        if (stdIdx !== -1) {
          const item = draftStandards[stdIdx]!;
          item.subtasks = moveItem(item.subtasks, curIdx, targetIdx);
        }
      }
    }
  }

  function removeSubtask(stdIndex: number, subIndex: number): void {
    const item = draftStandards[stdIndex];
    if (item) {
      item.subtasks = item.subtasks.filter((_, i) => i !== subIndex);
    }
  }

  function updateSubtaskTitle(stdIndex: number, subIndex: number, value: string): void {
    const sub = draftStandards[stdIndex]?.subtasks[subIndex];
    if (sub) sub.title = value;
  }

  async function saveDraft(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const trimmedName = draftName.trim();
    if (!trimmedName) {
      protoError = "Protocol name is required.";
      return;
    }

    const standards: StandardItem[] = draftStandards
      .map((s) => ({
        id: s.id,
        title: s.title.trim(),
        done: false,
        subtasks: s.subtasks
          .map((st) => ({ id: st.id, title: st.title.trim(), done: false }))
          .filter((st) => st.title.length > 0),
      }))
      .filter((s) => s.title.length > 0);

    savingProto = true;
    protoError = null;
    const ok = await vaultStore.saveProtocol({
      id: draftId,
      name: trimmedName,
      description: draftDescription.trim(),
      builtIn: false,
      askSources: draftAskSources,
      requireZeroOpenBugs: draftRequireZero,
      standards,
    });
    savingProto = false;

    if (!ok) {
      protoError = vaultStore.error ?? "Could not save protocol.";
      return;
    }
    resetDragState();
    editing = false;
  }

  async function removeProtocol(id: string): Promise<void> {
    protoError = null;
    const ok = await vaultStore.deleteProtocol(id);
    if (!ok) {
      protoError = vaultStore.error ?? "Could not delete protocol.";
    }
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (!uiStore.settingsOpen) return;
    if (recordingBindingId) {
      e.preventDefault();
      e.stopPropagation();
      if (e.key === "Escape") {
        stopRecording();
        return;
      }
      const combo = eventToCombo(e);
      if (!combo) return;
      const conflict = keybindingsStore.findConflict(recordingBindingId, combo);
      if (conflict) {
        bindingConflict = `Already used by "${conflict.label}" in this scope.`;
        return;
      }
      keybindingsStore.set(recordingBindingId, combo);
      stopRecording();
      return;
    }
    if (e.key === "Escape") {
      e.preventDefault();
      if (dragStdKey !== null || dragSub) {
        resetDragState(true);
      } else if (configuringPluginId) {
        configuringPluginId = null;
      } else if (editing) {
        resetDragState();
        editing = false;
        protoError = null;
      } else {
        close();
      }
      return;
    }
    if (e.key === "Tab" && dialogEl) {
      const focusables = Array.from(
        dialogEl.querySelectorAll<HTMLElement>(
          'button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])',
        ),
      );
      if (focusables.length === 0) return;
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const inside = dialogEl.contains(document.activeElement);
      if (!inside) {
        e.preventDefault();
        (e.shiftKey ? last : first)?.focus();
      } else if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last?.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first?.focus();
      }
    }
  }
</script>

<svelte:window
  onkeydown={handleKeydown}
  onpointermove={handleProtoPointerMove}
  onpointerup={() => resetDragState(false)}
  onpointercancel={() => resetDragState(true)}
  onblur={() => resetDragState(true)}
/>

{#if uiStore.settingsOpen}
  <div
    class="bv-anim-backdrop fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="settings-title"
  >
    <div
      bind:this={dialogEl}
      data-recording-keybinding={recordingBindingId ? "true" : undefined}
      class="bv-anim-modal @container h-[min(620px,100%)] w-full max-w-3xl overflow-hidden rounded-xl border border-border bg-sidebar shadow-2xl"
    >
      <div class="flex h-full min-h-0 w-full @max-[560px]:flex-col">
        <!-- Left Navigation Rail (collapses to horizontal strip on narrow/zoomed windows) -->
        <nav
          class="flex w-44 shrink-0 flex-col border-r border-border bg-bg/50 p-3 @max-[560px]:w-full @max-[560px]:border-r-0 @max-[560px]:border-b @max-[560px]:p-2"
          aria-label="Settings sections"
        >
          <div
            class="mb-3 px-2.5 pt-0.5 text-[13px] font-semibold tracking-tight text-text @max-[560px]:hidden"
          >
            Settings
          </div>

          <div
            class="space-y-0.5 @max-[560px]:flex @max-[560px]:gap-1 @max-[560px]:space-y-0 @max-[560px]:overflow-x-auto"
            role="tablist"
            aria-orientation="vertical"
          >
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "general"}
              onclick={() => {
                activeTab = "general";
                stopRecording();
                resetDragState();
                editing = false;
                protoError = null;
              }}
              class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-[12.5px] font-medium transition-colors @max-[560px]:w-auto @max-[560px]:shrink-0 @max-[560px]:whitespace-nowrap {activeTab ===
              'general'
                ? 'bg-surface text-text'
                : 'text-muted hover:bg-hover/70 hover:text-text'}"
            >
              <svg
                class="h-3.5 w-3.5 shrink-0 {activeTab === 'general'
                  ? 'text-accent'
                  : 'text-subtle'}"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <circle cx="12" cy="12" r="3" />
                <path
                  d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.26.604.852.997 1.51 1H21a2 2 0 1 1 0 4h-.09c-.658.003-1.25.396-1.51 1Z"
                />
              </svg>
              General
            </button>

            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "animations"}
              onclick={() => {
                activeTab = "animations";
                stopRecording();
                resetDragState();
                editing = false;
                protoError = null;
              }}
              class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-[12.5px] font-medium transition-colors @max-[560px]:w-auto @max-[560px]:shrink-0 @max-[560px]:whitespace-nowrap {activeTab ===
              'animations'
                ? 'bg-surface text-text'
                : 'text-muted hover:bg-hover/70 hover:text-text'}"
            >
              <svg
                class="h-3.5 w-3.5 shrink-0 {activeTab === 'animations'
                  ? 'text-accent'
                  : 'text-subtle'}"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path
                  d="M12 3l1.9 5.8a2 2 0 0 0 1.3 1.3L21 12l-5.8 1.9a2 2 0 0 0-1.3 1.3L12 21l-1.9-5.8a2 2 0 0 0-1.3-1.3L3 12l5.8-1.9a2 2 0 0 0 1.3-1.3Z"
                />
              </svg>
              Animations
            </button>

            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "keybindings"}
              onclick={() => {
                activeTab = "keybindings";
                stopRecording();
                resetDragState();
                editing = false;
                protoError = null;
              }}
              class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-[12.5px] font-medium transition-colors @max-[560px]:w-auto @max-[560px]:shrink-0 @max-[560px]:whitespace-nowrap {activeTab ===
              'keybindings'
                ? 'bg-surface text-text'
                : 'text-muted hover:bg-hover/70 hover:text-text'}"
            >
              <svg
                class="h-3.5 w-3.5 shrink-0 {activeTab === 'keybindings'
                  ? 'text-accent'
                  : 'text-subtle'}"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <rect x="2" y="4" width="20" height="16" rx="2" />
                <path
                  d="M6 8h.01M10 8h.01M14 8h.01M18 8h.01M8 12h.01M12 12h.01M16 12h.01M7 16h10"
                />
              </svg>
              Keybindings
            </button>

            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "protocols"}
              onclick={() => {
                activeTab = "protocols";
                stopRecording();
                protoError = null;
              }}
              class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-[12.5px] font-medium transition-colors @max-[560px]:w-auto @max-[560px]:shrink-0 @max-[560px]:whitespace-nowrap {activeTab ===
              'protocols'
                ? 'bg-surface text-text'
                : 'text-muted hover:bg-hover/70 hover:text-text'}"
            >
              <svg
                class="h-3.5 w-3.5 shrink-0 {activeTab === 'protocols'
                  ? 'text-accent'
                  : 'text-subtle'}"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="m9 11 3 3L22 4" />
                <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
              </svg>
              Protocols
            </button>

            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "plugins"}
              onclick={() => {
                activeTab = "plugins";
                stopRecording();
                configuringPluginId = null;
                resetDragState();
                editing = false;
                void pluginsStore.load();
              }}
              class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-[12.5px] font-medium transition-colors @max-[560px]:w-auto @max-[560px]:shrink-0 @max-[560px]:whitespace-nowrap {activeTab ===
              'plugins'
                ? 'bg-surface text-text'
                : 'text-muted hover:bg-hover/70 hover:text-text'}"
            >
              <svg
                class="h-3.5 w-3.5 shrink-0 {activeTab === 'plugins'
                  ? 'text-accent'
                  : 'text-subtle'}"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M12 22v-5" />
                <path d="M9 8V2" />
                <path d="M15 8V2" />
                <path d="M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z" />
              </svg>
              Plugins
            </button>

            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "logs"}
              onclick={() => {
                activeTab = "logs";
                stopRecording();
                configuringPluginId = null;
                resetDragState();
                editing = false;
                void loadLogs();
              }}
              class="flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-[12.5px] font-medium transition-colors @max-[560px]:w-auto @max-[560px]:shrink-0 @max-[560px]:whitespace-nowrap {activeTab ===
              'logs'
                ? 'bg-surface text-text'
                : 'text-muted hover:bg-hover/70 hover:text-text'}"
            >
              <svg
                class="h-3.5 w-3.5 shrink-0 {activeTab === 'logs' ? 'text-accent' : 'text-subtle'}"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M4 17l6-6-6-6" />
                <path d="M12 19h8" />
              </svg>
              Logs
            </button>
          </div>

          <div class="mt-auto border-t border-border/70 px-2.5 pt-3 @max-[560px]:hidden">
            <button
              type="button"
              onclick={() => uiStore.openTutorial()}
              class="mb-2 flex w-full items-center gap-2 rounded-md py-1 text-[11.5px] text-muted transition-colors hover:text-text"
            >
              <svg
                class="h-3.5 w-3.5 shrink-0 text-subtle"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <circle cx="12" cy="12" r="9" />
                <path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3M12 17h.01" />
              </svg>
              Tutorial
            </button>
            <div class="font-mono text-[10.5px] text-subtle" data-selectable>
              {info ? `v${info.version} · ${info.os}` : "Bug Vault"}
            </div>
          </div>
        </nav>

        <!-- Right Content Area -->
        <div class="flex min-h-0 min-w-0 flex-1 flex-col">
          <div class="flex shrink-0 items-start justify-between border-b border-border px-6 py-4">
            <div class="min-w-0">
              <h2 id="settings-title" class="text-[15px] font-semibold text-text">
                {TAB_META[activeTab].title}
              </h2>
              <p class="mt-0.5 text-[12px] text-subtle">{TAB_META[activeTab].subtitle}</p>
            </div>
            <button
              type="button"
              onclick={close}
              class="rounded-md p-1 text-subtle transition-colors hover:bg-hover hover:text-text"
              aria-label="Close"
            >
              <svg
                class="h-4 w-4"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                aria-hidden="true"
              >
                <path d="M18 6 6 18M6 6l12 12" />
              </svg>
            </button>
          </div>

          <div class="flex min-h-0 flex-1 flex-col overflow-y-auto px-6 py-5">
            {#if activeTab === "general"}
              <div
                class="shrink-0 divide-y divide-border/70 overflow-hidden rounded-lg border border-border bg-bg/40"
              >
                <!-- UI scale -->
                <div
                  class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                >
                  <div class="min-w-0">
                    <span
                      id="setting-scale-label"
                      class="block text-[12.5px] font-medium text-text"
                    >
                      UI scale
                    </span>
                    <span class="text-[11.5px] text-subtle">
                      Adjust interface zoom across the app
                    </span>
                  </div>
                  <div class="flex shrink-0 items-center gap-2">
                    <div
                      role="group"
                      aria-labelledby="setting-scale-label"
                      class="inline-flex items-center rounded-md border border-border/80 bg-bg/60"
                    >
                      <button
                        type="button"
                        onclick={() => uiStore.zoomOut()}
                        disabled={uiStore.scale <= MIN_SCALE}
                        title="Zoom out"
                        aria-label="Zoom out"
                        class="flex h-7 w-7 items-center justify-center rounded-l-md text-muted transition-colors hover:bg-hover hover:text-text disabled:cursor-not-allowed disabled:opacity-35"
                      >
                        −
                      </button>
                      <span
                        class="min-w-[3.25rem] border-x border-border/80 px-2 text-center font-mono text-[11.5px] text-text tabular-nums"
                      >
                        {uiStore.percent}%
                      </span>
                      <button
                        type="button"
                        onclick={() => uiStore.zoomIn()}
                        disabled={uiStore.scale >= MAX_SCALE}
                        title="Zoom in"
                        aria-label="Zoom in"
                        class="flex h-7 w-7 items-center justify-center rounded-r-md text-muted transition-colors hover:bg-hover hover:text-text disabled:cursor-not-allowed disabled:opacity-35"
                      >
                        +
                      </button>
                    </div>
                    <button
                      type="button"
                      onclick={() => uiStore.resetZoom()}
                      class="rounded border border-border/80 px-1.5 py-0.5 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
                    >
                      Reset
                    </button>
                  </div>
                </div>

                <!-- Sidebar width -->
                <div
                  class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                >
                  <div class="min-w-0">
                    <label for="setting-sidebar" class="block text-[12.5px] font-medium text-text">
                      Sidebar width
                    </label>
                    <span class="text-[11.5px] text-subtle">Default Explorer pane width</span>
                  </div>
                  <div class="flex shrink-0 items-center gap-2.5">
                    <input
                      id="setting-sidebar"
                      type="range"
                      min={MIN_SIDEBAR_WIDTH}
                      max={MAX_SIDEBAR_WIDTH}
                      step="10"
                      value={uiStore.sidebarWidth}
                      oninput={(e) =>
                        uiStore.setSidebarWidth(
                          Number((e.currentTarget as HTMLInputElement).value),
                        )}
                      class="w-28 accent-accent"
                    />
                    <span class="w-10 text-right font-mono text-[11.5px] text-text tabular-nums">
                      {uiStore.sidebarWidth}px
                    </span>
                    <button
                      type="button"
                      onclick={() => uiStore.resetSidebarWidth()}
                      class="rounded border border-border/80 px-1.5 py-0.5 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
                    >
                      Reset
                    </button>
                  </div>
                </div>

                <!-- Font -->
                <div
                  class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                >
                  <div class="min-w-0">
                    <span class="block text-[12.5px] font-medium text-text">Interface font</span>
                    <span class="text-[11.5px] text-subtle">
                      Vazirmatn recommended for RTL / Persian
                    </span>
                  </div>
                  <div
                    class="flex shrink-0 items-center rounded-md border border-border bg-bg p-0.5"
                    role="group"
                    aria-label="UI font"
                  >
                    {#each FONT_OPTIONS as opt (opt.id)}
                      <button
                        type="button"
                        onclick={() => uiStore.setFont(opt.id)}
                        aria-pressed={uiStore.font === opt.id}
                        style="font-family: {opt.css}"
                        class="h-7 rounded px-2.5 text-[11.5px] transition-colors {uiStore.font ===
                        opt.id
                          ? 'bg-surface font-medium text-text'
                          : 'text-subtle hover:text-text'}"
                      >
                        {opt.label}
                      </button>
                    {/each}
                  </div>
                </div>

                <!-- Font size (proportional across all typography) -->
                <div
                  class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                >
                  <div class="min-w-0">
                    <label
                      for="setting-font-size"
                      class="block text-[12.5px] font-medium text-text"
                    >
                      Font size
                    </label>
                    <span class="text-[11.5px] text-subtle">
                      Scales all text proportionally across the app
                    </span>
                  </div>
                  <div class="flex shrink-0 items-center gap-2.5">
                    <input
                      id="setting-font-size"
                      type="range"
                      min={MIN_FONT_SIZE}
                      max={MAX_FONT_SIZE}
                      step="1"
                      value={uiStore.fontSize}
                      oninput={(e) =>
                        uiStore.setFontSize(Number((e.currentTarget as HTMLInputElement).value))}
                      class="w-28 accent-accent"
                    />
                    <span class="w-10 text-right font-mono text-[11.5px] text-text tabular-nums">
                      {uiStore.fontSize}px
                    </span>
                    <button
                      type="button"
                      onclick={() => uiStore.resetFontSize()}
                      class="rounded border border-border/80 px-1.5 py-0.5 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
                    >
                      Reset
                    </button>
                  </div>
                </div>

                <!-- Auto-save delay -->
                <div
                  class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                >
                  <div class="min-w-0">
                    <span class="block text-[12.5px] font-medium text-text">Auto-save delay</span>
                    <span class="text-[11.5px] text-subtle">
                      Time after typing before writing to disk
                    </span>
                  </div>
                  <div
                    class="flex shrink-0 items-center rounded-md border border-border bg-bg p-0.5"
                    role="group"
                    aria-label="Auto-save delay"
                  >
                    {#each AUTOSAVE_OPTIONS as ms (ms)}
                      <button
                        type="button"
                        onclick={() => uiStore.setAutosaveMs(ms)}
                        aria-pressed={uiStore.autosaveMs === ms}
                        class="h-7 rounded px-2.5 font-mono text-[11.5px] transition-colors {uiStore.autosaveMs ===
                        ms
                          ? 'bg-surface font-medium text-text'
                          : 'text-subtle hover:text-text'}"
                      >
                        {ms / 1000}s
                      </button>
                    {/each}
                  </div>
                </div>

                <!-- Bug batch separator -->
                <div
                  class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                >
                  <div class="min-w-0">
                    <span class="block text-[12.5px] font-medium text-text">
                      Bug batch separator
                    </span>
                    <span class="text-[11.5px] text-subtle">
                      Subtly group bugs when there is a time gap between submissions
                    </span>
                  </div>
                  <div class="flex shrink-0 items-center gap-2.5">
                    {#if uiStore.bugBatchSeparatorEnabled}
                      <div class="flex items-center gap-1.5">
                        <input
                          id="setting-bug-batch-gap"
                          type="number"
                          min={MIN_BUG_BATCH_GAP_MINUTES}
                          max={MAX_BUG_BATCH_GAP_MINUTES}
                          step="1"
                          value={uiStore.bugBatchGapMinutes}
                          onchange={(e) => {
                            const raw = Number((e.currentTarget as HTMLInputElement).value);
                            if (Number.isFinite(raw)) uiStore.setBugBatchGapMinutes(raw);
                            (e.currentTarget as HTMLInputElement).value = String(
                              uiStore.bugBatchGapMinutes,
                            );
                          }}
                          aria-label="Bug batch time gap in minutes"
                          class="h-7 w-16 rounded-md border border-border bg-bg px-2 text-right font-mono text-[11.5px] text-text tabular-nums focus:border-accent focus:outline-none"
                        />
                        <span class="text-[11px] text-subtle">min</span>
                        {#if uiStore.bugBatchGapMinutes !== DEFAULT_BUG_BATCH_GAP_MINUTES}
                          <button
                            type="button"
                            onclick={() => uiStore.resetBugBatchGapMinutes()}
                            class="rounded border border-border/80 px-1.5 py-0.5 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
                          >
                            Reset
                          </button>
                        {/if}
                      </div>
                    {/if}
                    <button
                      type="button"
                      role="switch"
                      aria-checked={uiStore.bugBatchSeparatorEnabled}
                      aria-label="Toggle bug batch separator"
                      onclick={() =>
                        uiStore.setBugBatchSeparatorEnabled(!uiStore.bugBatchSeparatorEnabled)}
                      class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors {uiStore.bugBatchSeparatorEnabled
                        ? 'border-accent bg-accent'
                        : 'border-border bg-bg'}"
                    >
                      <span
                        class="inline-block h-3.5 w-3.5 rounded-full bg-text transition-transform {uiStore.bugBatchSeparatorEnabled
                          ? 'translate-x-4 bg-bg'
                          : 'translate-x-0.5 bg-subtle'}"
                      ></span>
                    </button>
                  </div>
                </div>

                <!-- Markdown formatting bar -->
                <div
                  class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                >
                  <div class="min-w-0">
                    <span class="block text-[12.5px] font-medium text-text">
                      Markdown formatting bar
                    </span>
                    <span class="text-[11.5px] text-subtle">
                      Show a compact formatting toolbar above the Markdown editor
                    </span>
                  </div>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={uiStore.mdToolbarVisible}
                    aria-label="Toggle Markdown formatting bar"
                    onclick={() => uiStore.toggleMdToolbar()}
                    class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors {uiStore.mdToolbarVisible
                      ? 'border-accent bg-accent'
                      : 'border-border bg-bg'}"
                  >
                    <span
                      class="inline-block h-3.5 w-3.5 rounded-full transition-transform {uiStore.mdToolbarVisible
                        ? 'translate-x-4 bg-bg'
                        : 'translate-x-0.5 bg-subtle'}"
                    ></span>
                  </button>
                </div>

                <!-- Markdown document outline -->
                <div
                  class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                >
                  <div class="min-w-0">
                    <span class="block text-[12.5px] font-medium text-text">
                      Markdown document outline
                    </span>
                    <span class="text-[11.5px] text-subtle">
                      Show a collapsible heading jump list beside long Markdown notes
                    </span>
                  </div>
                  <button
                    type="button"
                    role="switch"
                    aria-checked={uiStore.mdOutlineVisible}
                    aria-label="Toggle Markdown document outline"
                    onclick={() => uiStore.toggleMdOutline()}
                    class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors {uiStore.mdOutlineVisible
                      ? 'border-accent bg-accent'
                      : 'border-border bg-bg'}"
                  >
                    <span
                      class="inline-block h-3.5 w-3.5 rounded-full transition-transform {uiStore.mdOutlineVisible
                        ? 'translate-x-4 bg-bg'
                        : 'translate-x-0.5 bg-subtle'}"
                    ></span>
                  </button>
                </div>
              </div>
            {:else if activeTab === "animations"}
              <div class="bv-anim-tab space-y-4">
                <!-- Master switch -->
                <div class="shrink-0 overflow-hidden rounded-lg border border-border bg-bg/40">
                  <div
                    class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3.5"
                  >
                    <div class="min-w-0">
                      <span class="block text-[13px] font-semibold text-text">
                        Enable animations
                      </span>
                      <span class="text-[11.5px] text-subtle">
                        Turn all UI transitions, pops, slides, and drag animations on or off
                      </span>
                    </div>
                    <div class="flex items-center gap-2">
                      <button
                        type="button"
                        onclick={() => uiStore.resetAnimations()}
                        class="rounded border border-border bg-surface px-2 py-1 text-[11px] text-muted hover:bg-hover hover:text-text"
                      >
                        Reset
                      </button>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={uiStore.animationsEnabled}
                        aria-label="Toggle all animations"
                        onclick={() => uiStore.setAnimationsEnabled(!uiStore.animationsEnabled)}
                        class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors {uiStore.animationsEnabled
                          ? 'border-accent bg-accent'
                          : 'border-border bg-bg'}"
                      >
                        <span
                          class="inline-block h-3.5 w-3.5 rounded-full transition-transform {uiStore.animationsEnabled
                            ? 'translate-x-4 bg-bg'
                            : 'translate-x-0.5 bg-subtle'}"
                        ></span>
                      </button>
                    </div>
                  </div>
                </div>

                <!-- Per-category toggles -->
                <div
                  class="shrink-0 divide-y divide-border/70 overflow-hidden rounded-lg border border-border bg-bg/40 transition-opacity {uiStore.animationsEnabled
                    ? ''
                    : 'pointer-events-none opacity-45'}"
                >
                  {#each [{ id: "lists" as const, label: "Lists & reordering", desc: "Smooth FLIP reordering and card enter animations in Bugs, Tasks, and Standards", checked: uiStore.animLists }, { id: "modals" as const, label: "Modals & overlays", desc: "Fade backdrops and gently lift dialogs and popups when opening", checked: uiStore.animModals }, { id: "menus" as const, label: "Menus, bars & drawers", desc: "Pop-in context menus, slash menu, Find bar, floating bars, and outline drawer", checked: uiStore.animMenus }, { id: "tabs" as const, label: "Tabs & view transitions", desc: "Subtle cross-fade and settle when switching Settings tabs or views", checked: uiStore.animTabs }, { id: "micro" as const, label: "Micro-interactions", desc: "Tactile button press feedback, checkbox pop, and progress shimmer", checked: uiStore.animMicro }] as cat (cat.id)}
                    <div
                      class="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                    >
                      <div class="min-w-0">
                        <span class="block text-[12.5px] font-medium text-text">{cat.label}</span>
                        <span class="text-[11.5px] text-subtle">{cat.desc}</span>
                      </div>
                      <button
                        type="button"
                        role="switch"
                        aria-checked={cat.checked}
                        aria-label="Toggle {cat.label}"
                        disabled={!uiStore.animationsEnabled}
                        onclick={() => uiStore.setAnimCategory(cat.id, !cat.checked)}
                        class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors {cat.checked
                          ? 'border-accent bg-accent'
                          : 'border-border bg-bg'}"
                      >
                        <span
                          class="inline-block h-3.5 w-3.5 rounded-full transition-transform {cat.checked
                            ? 'translate-x-4 bg-bg'
                            : 'translate-x-0.5 bg-subtle'}"
                        ></span>
                      </button>
                    </div>
                  {/each}
                </div>

                <!-- Live preview -->
                <div class="shrink-0 overflow-hidden rounded-lg border border-border bg-bg/40 p-4">
                  <div class="mb-3 flex items-center justify-between gap-2">
                    <div>
                      <span class="block text-[12.5px] font-medium text-text">Preview</span>
                      <span class="text-[11px] text-subtle">
                        Replay to feel how your current settings look
                      </span>
                    </div>
                    <button
                      type="button"
                      onclick={() => (animPreviewKey += 1)}
                      class="rounded border border-border bg-surface px-2.5 py-1 text-[11.5px] font-medium text-text hover:bg-hover"
                    >
                      Replay
                    </button>
                  </div>
                  {#key animPreviewKey}
                    <div class="grid grid-cols-3 gap-2">
                      <div
                        class="bv-anim-item rounded border border-border/80 bg-sidebar/70 p-2 text-[11px] text-muted"
                      >
                        List card
                      </div>
                      <div
                        class="bv-anim-menu rounded border border-border/80 bg-surface p-2 text-[11px] text-muted shadow"
                      >
                        Menu pop
                      </div>
                      <div
                        class="bv-anim-slide-up rounded border border-accent/40 bg-accent/10 p-2 text-[11px] text-accent"
                      >
                        Toast / bar
                      </div>
                    </div>
                  {/key}
                </div>
              </div>
            {:else if activeTab === "keybindings"}
              <div class="space-y-5">
                {#if bindingConflict}
                  <div
                    class="rounded-md border border-danger/40 bg-danger/10 px-3 py-2 text-[12px] text-danger"
                    role="alert"
                  >
                    {bindingConflict}
                  </div>
                {/if}

                <div class="flex items-center justify-between">
                  <span class="text-[11.5px] font-semibold tracking-wider text-subtle uppercase">
                    Global
                  </span>
                  <button
                    type="button"
                    disabled={!keybindingsStore.hasAnyModified()}
                    onclick={() => {
                      stopRecording();
                      keybindingsStore.resetAll();
                    }}
                    class="h-6 rounded border border-border bg-surface px-2 text-[11px] text-muted transition-colors hover:bg-hover hover:text-text disabled:opacity-40"
                  >
                    Reset all
                  </button>
                </div>

                <div
                  class="divide-y divide-border/70 overflow-hidden rounded-lg border border-border bg-bg/40"
                >
                  {#each globalBindings as def (def.id)}
                    {@const isRecording = recordingBindingId === def.id}
                    {@const modified = keybindingsStore.isModified(def.id)}
                    <div class="flex items-center justify-between gap-4 px-4 py-2.5">
                      <div class="min-w-0">
                        <div class="text-[12.5px] font-medium text-text">{def.label}</div>
                        <div class="text-[11px] text-subtle">{def.description}</div>
                      </div>
                      <div class="flex shrink-0 items-center gap-1.5">
                        {#if modified && !isRecording}
                          <button
                            type="button"
                            onclick={() => {
                              stopRecording();
                              keybindingsStore.reset(def.id);
                            }}
                            class="rounded px-1.5 py-0.5 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
                            title="Reset to default"
                          >
                            Reset
                          </button>
                        {/if}
                        <button
                          type="button"
                          onclick={() => startRecording(def.id)}
                          class="inline-flex min-w-[92px] items-center justify-center gap-1 rounded-md border px-2 py-1 text-[11.5px] transition-colors {isRecording
                            ? 'border-accent bg-accent/15 font-medium text-accent'
                            : 'border-border bg-sidebar hover:border-subtle'}"
                          title={isRecording
                            ? "Press keys… (Esc to cancel)"
                            : "Click to change shortcut"}
                        >
                          {#if isRecording}
                            Press keys…
                          {:else}
                            {#each formatComboParts(keybindingsStore.get(def.id)) as part, i (i)}
                              <kbd
                                class="rounded border border-border/80 bg-surface px-1.5 py-0.5 font-mono text-[10.5px] text-text"
                              >
                                {part}
                              </kbd>
                            {/each}
                          {/if}
                        </button>
                      </div>
                    </div>
                  {/each}
                </div>

                <div class="text-[11.5px] font-semibold tracking-wider text-subtle uppercase">
                  Test Runner
                </div>

                <div
                  class="divide-y divide-border/70 overflow-hidden rounded-lg border border-border bg-bg/40"
                >
                  {#each runnerBindings as def (def.id)}
                    {@const isRecording = recordingBindingId === def.id}
                    {@const modified = keybindingsStore.isModified(def.id)}
                    <div class="flex items-center justify-between gap-4 px-4 py-2.5">
                      <div class="min-w-0">
                        <div class="text-[12.5px] font-medium text-text">{def.label}</div>
                        <div class="text-[11px] text-subtle">{def.description}</div>
                      </div>
                      <div class="flex shrink-0 items-center gap-1.5">
                        {#if modified && !isRecording}
                          <button
                            type="button"
                            onclick={() => {
                              stopRecording();
                              keybindingsStore.reset(def.id);
                            }}
                            class="rounded px-1.5 py-0.5 text-[10.5px] text-subtle hover:bg-hover hover:text-text"
                            title="Reset to default"
                          >
                            Reset
                          </button>
                        {/if}
                        <button
                          type="button"
                          onclick={() => startRecording(def.id)}
                          class="inline-flex min-w-[92px] items-center justify-center gap-1 rounded-md border px-2 py-1 text-[11.5px] transition-colors {isRecording
                            ? 'border-accent bg-accent/15 font-medium text-accent'
                            : 'border-border bg-sidebar hover:border-subtle'}"
                          title={isRecording
                            ? "Press keys… (Esc to cancel)"
                            : "Click to change shortcut"}
                        >
                          {#if isRecording}
                            Press keys…
                          {:else}
                            {#each formatComboParts(keybindingsStore.get(def.id)) as part, i (i)}
                              <kbd
                                class="rounded border border-border/80 bg-surface px-1.5 py-0.5 font-mono text-[10.5px] text-text"
                              >
                                {part}
                              </kbd>
                            {/each}
                          {/if}
                        </button>
                      </div>
                    </div>
                  {/each}
                </div>
              </div>
            {:else if activeTab === "logs"}
              <div class="flex min-h-0 flex-1 flex-col gap-2.5">
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex items-center gap-1.5">
                    <div
                      class="flex items-center rounded border border-border bg-bg p-0.5 text-[10.5px]"
                      role="group"
                      aria-label="Filter logs by level"
                    >
                      {#each ["ALL", "INFO", "WARN", "ERROR"] as lvl (lvl)}
                        <button
                          type="button"
                          onclick={() =>
                            (logLevelFilter = lvl as "ALL" | "INFO" | "WARN" | "ERROR")}
                          aria-pressed={logLevelFilter === lvl}
                          class="rounded-sm px-1.5 py-0.5 font-mono transition-colors {logLevelFilter ===
                          lvl
                            ? 'bg-surface text-text'
                            : 'text-subtle hover:text-text'}"
                        >
                          {lvl}
                        </button>
                      {/each}
                    </div>
                    <input
                      bind:value={logQuery}
                      placeholder="Search logs…"
                      aria-label="Search logs"
                      class="h-6 w-36 rounded border border-border bg-bg px-2 text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                    />
                  </div>

                  <div class="flex items-center gap-1">
                    <button
                      type="button"
                      onclick={() => void loadLogs()}
                      class="h-6 rounded border border-border bg-surface px-2 text-[11px] text-muted hover:bg-hover hover:text-text"
                    >
                      Refresh
                    </button>
                    <button
                      type="button"
                      onclick={() => void copyLogs()}
                      disabled={logLines.length === 0}
                      class="h-6 rounded border border-border bg-surface px-2 text-[11px] hover:bg-hover disabled:opacity-40 {logCopied
                        ? 'text-h2'
                        : 'text-muted hover:text-text'}"
                    >
                      {logCopied ? "Copied" : "Copy"}
                    </button>
                    <button
                      type="button"
                      onclick={() => void openLogsFolder()}
                      class="h-6 rounded border border-border bg-surface px-2 text-[11px] text-muted hover:bg-hover hover:text-text"
                    >
                      Folder
                    </button>
                    <button
                      type="button"
                      onclick={() => void clearLogs()}
                      disabled={logLines.length === 0}
                      class="h-6 rounded border border-border bg-surface px-2 text-[11px] text-danger hover:bg-danger/10 disabled:opacity-40"
                    >
                      Clear
                    </button>
                  </div>
                </div>

                {#if logError}
                  <p
                    class="rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[11.5px] text-danger"
                  >
                    {logError}
                  </p>
                {/if}

                <div
                  data-selectable
                  class="min-h-[96px] flex-1 space-y-1 overflow-y-auto rounded border border-border bg-bg p-2 font-mono text-[11px]"
                >
                  {#if logLoading}
                    <p class="py-8 text-center text-subtle">Loading logs…</p>
                  {:else if filteredLogs.length === 0}
                    <p class="py-8 text-center text-subtle">No log entries.</p>
                  {:else}
                    {#each filteredLogs as entry, i (i)}
                      <div class="flex items-start gap-2 rounded px-1.5 py-1 hover:bg-sidebar/70">
                        {#if entry.time}
                          <span class="shrink-0 text-subtle tabular-nums">{entry.time}</span>
                        {/if}
                        <span
                          class="py-0.2 shrink-0 rounded px-1 text-[9.5px] font-semibold {logLevelClass(
                            entry.level,
                          )}"
                        >
                          {entry.level}
                        </span>
                        <div class="min-w-0 flex-1 break-words">
                          <span class="text-text">{entry.msg}</span>
                          {#if entry.extra}
                            <span class="ml-2 text-muted">{entry.extra}</span>
                          {/if}
                        </div>
                      </div>
                    {/each}
                  {/if}
                </div>

                {#if logPath}
                  <p class="truncate font-mono text-[10px] text-subtle" data-selectable>
                    {logPath}
                  </p>
                {/if}
              </div>
            {:else if activeTab === "plugins"}
              {#if activePluginSettingsForm}
                {@const SettingsForm = activePluginSettingsForm}
                <SettingsForm onBack={() => (configuringPluginId = null)} />
              {:else}
                <div class="space-y-2">
                  {#if pluginsStore.plugins.length === 0}
                    <p
                      class="rounded border border-dashed border-border py-6 text-center text-[12px] text-subtle"
                    >
                      No plugins registered.
                    </p>
                  {:else}
                    {#each pluginsStore.plugins as plugin (plugin.id)}
                      <div
                        class="flex items-start justify-between gap-3 rounded-md border border-border bg-bg/50 px-3 py-2.5"
                      >
                        <div class="min-w-0 flex-1">
                          <div class="flex flex-wrap items-center gap-1.5">
                            <span class="text-[13px] font-medium text-text">{plugin.name}</span>
                            <span
                              class="rounded bg-surface px-1.5 py-0.5 font-mono text-[10px] text-subtle"
                            >
                              v{plugin.version}
                            </span>
                            <span class="rounded bg-surface px-1.5 py-0.5 text-[10px] text-muted">
                              {plugin.category}
                            </span>
                          </div>
                          <p class="mt-0.5 text-[11.5px] text-subtle">{plugin.description}</p>
                        </div>
                        <div class="flex shrink-0 items-center gap-2">
                          {#if plugin.configurable && plugin.enabled && PLUGIN_UI_REGISTRY[plugin.id]?.settingsForm}
                            <button
                              type="button"
                              onclick={() => (configuringPluginId = plugin.id)}
                              title="Configure {plugin.name}"
                              aria-label="Configure {plugin.name}"
                              class="flex h-7 w-7 items-center justify-center rounded border border-border bg-surface text-muted hover:bg-hover hover:text-text"
                            >
                              <svg
                                class="h-3.5 w-3.5"
                                viewBox="0 0 24 24"
                                fill="none"
                                stroke="currentColor"
                                stroke-width="1.75"
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                aria-hidden="true"
                              >
                                <circle cx="12" cy="12" r="3" />
                                <path
                                  d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1Z"
                                />
                              </svg>
                            </button>
                          {/if}
                          <button
                            type="button"
                            role="switch"
                            aria-checked={plugin.enabled}
                            aria-label="Toggle {plugin.name} plugin"
                            title={plugin.enabled ? "Disable plugin" : "Enable plugin"}
                            onclick={() => void pluginsStore.setEnabled(plugin.id, !plugin.enabled)}
                            class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors {plugin.enabled
                              ? 'border-h2/50 bg-h2/25'
                              : 'border-border bg-bg'}"
                          >
                            <span
                              class="inline-block h-3.5 w-3.5 rounded-full transition-transform {plugin.enabled
                                ? 'translate-x-4 bg-h2'
                                : 'translate-x-0.5 bg-subtle'}"
                            ></span>
                          </button>
                        </div>
                      </div>
                    {/each}
                  {/if}
                  {#if pluginsStore.error}
                    <p
                      class="rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
                    >
                      {pluginsStore.error}
                    </p>
                  {/if}
                </div>
              {/if}
            {:else if !editing}
              <div class="min-h-0 flex-1 space-y-2 overflow-y-auto pr-0.5">
                {#each vaultStore.protocols as proto (proto.id)}
                  <div
                    class="flex items-center justify-between gap-3 rounded-md border border-border bg-bg/50 px-3 py-2"
                  >
                    <div class="min-w-0 flex-1">
                      <div class="flex items-center gap-1.5">
                        <span
                          dir="auto"
                          class="min-w-0 text-[13px] leading-snug font-medium break-words text-text"
                        >
                          {proto.name}
                        </span>
                        {#if proto.builtIn}
                          <span
                            class="inline-flex shrink-0 text-subtle"
                            title="Built-in"
                            aria-label="Built-in"
                          >
                            <svg
                              class="h-3 w-3"
                              viewBox="0 0 24 24"
                              fill="none"
                              stroke="currentColor"
                              stroke-width="1.8"
                              stroke-linecap="round"
                              stroke-linejoin="round"
                              aria-hidden="true"
                            >
                              <rect width="18" height="11" x="3" y="11" rx="2" ry="2" />
                              <path d="M7 11V7a5 5 0 0 1 10 0v4" />
                            </svg>
                          </span>
                        {/if}
                        <div class="ml-1 flex shrink-0 items-center gap-1">
                          <span
                            class="inline-flex items-center gap-1 rounded bg-surface px-1.5 py-0.5 text-[10.5px] text-muted tabular-nums"
                            title="{(proto.standards ?? []).length} standards"
                          >
                            <svg
                              class="h-3 w-3 text-subtle"
                              viewBox="0 0 24 24"
                              fill="none"
                              stroke="currentColor"
                              stroke-width="1.8"
                              stroke-linecap="round"
                              stroke-linejoin="round"
                              aria-hidden="true"
                            >
                              <path d="m9 11 3 3L22 4" />
                              <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
                            </svg>
                            {(proto.standards ?? []).length}
                          </span>
                          {#if proto.askSources}
                            <span
                              class="inline-flex items-center justify-center rounded bg-surface p-1 text-accent"
                              title="Sources step enabled"
                              aria-label="Sources step enabled"
                            >
                              <svg
                                class="h-3 w-3"
                                viewBox="0 0 24 24"
                                fill="none"
                                stroke="currentColor"
                                stroke-width="1.8"
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                aria-hidden="true"
                              >
                                <path
                                  d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"
                                />
                              </svg>
                            </span>
                          {/if}
                          {#if proto.requireZeroOpenBugs}
                            <span
                              class="inline-flex items-center justify-center rounded bg-surface p-1 text-h2"
                              title="Requires 0 open bugs to finish"
                              aria-label="Requires 0 open bugs to finish"
                            >
                              <svg
                                class="h-3 w-3"
                                viewBox="0 0 24 24"
                                fill="none"
                                stroke="currentColor"
                                stroke-width="1.8"
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                aria-hidden="true"
                              >
                                <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10" />
                                <path d="m9 12 2 2 4-4" />
                              </svg>
                            </span>
                          {/if}
                        </div>
                      </div>
                      {#if proto.description}
                        <p
                          dir="auto"
                          class="mt-0.5 text-[11.5px] leading-snug break-words text-subtle"
                        >
                          {proto.description}
                        </p>
                      {/if}
                    </div>
                    <div class="flex shrink-0 items-center gap-0.5">
                      {#if !proto.builtIn}
                        <button
                          type="button"
                          onclick={() => startEditProtocol(proto)}
                          class="flex h-7 w-7 items-center justify-center rounded text-muted hover:bg-hover hover:text-text"
                          title="Edit"
                          aria-label="Edit {proto.name}"
                        >
                          <svg
                            class="h-3.5 w-3.5"
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="1.7"
                            stroke-linecap="round"
                            stroke-linejoin="round"
                            aria-hidden="true"
                          >
                            <path d="M12 20h9" />
                            <path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z" />
                          </svg>
                        </button>
                      {/if}
                      <button
                        type="button"
                        onclick={() => startDuplicateProtocol(proto)}
                        class="flex h-7 w-7 items-center justify-center rounded text-muted hover:bg-hover hover:text-text"
                        title="Duplicate"
                        aria-label="Duplicate {proto.name}"
                      >
                        <svg
                          class="h-3.5 w-3.5"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="1.7"
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          aria-hidden="true"
                        >
                          <rect width="14" height="14" x="8" y="8" rx="2" ry="2" />
                          <path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />
                        </svg>
                      </button>
                      {#if !proto.builtIn}
                        <button
                          type="button"
                          onclick={() => removeProtocol(proto.id)}
                          class="flex h-7 w-7 items-center justify-center rounded text-subtle hover:bg-hover hover:text-danger"
                          title="Delete"
                          aria-label="Delete {proto.name}"
                        >
                          <svg
                            class="h-3.5 w-3.5"
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="1.7"
                            stroke-linecap="round"
                            stroke-linejoin="round"
                            aria-hidden="true"
                          >
                            <path d="M3 6h18" />
                            <path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6" />
                            <path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2" />
                          </svg>
                        </button>
                      {/if}
                    </div>
                  </div>
                {/each}
              </div>

              {#if protoError}
                <p
                  class="mt-3 rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
                >
                  {protoError}
                </p>
              {/if}

              <div class="mt-4 flex items-center justify-between">
                <button
                  type="button"
                  onclick={startNewProtocol}
                  class="h-8 rounded bg-accent px-3 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90"
                >
                  New protocol
                </button>
                <button
                  type="button"
                  onclick={close}
                  class="h-8 rounded border border-border bg-surface px-3.5 text-[12.5px] font-medium text-text hover:bg-hover"
                >
                  Done
                </button>
              </div>
            {:else}
              <form onsubmit={saveDraft} class="flex min-h-0 flex-1 flex-col">
                <div class="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
                  <div>
                    <label for="proto-name" class="mb-1 block text-[12px] font-medium text-muted">
                      Protocol name
                    </label>
                    <input
                      id="proto-name"
                      bind:value={draftName}
                      placeholder="Web QA"
                      autocomplete="off"
                      class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[13px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                    />
                  </div>

                  <div>
                    <label for="proto-desc" class="mb-1 block text-[12px] font-medium text-muted">
                      Description
                    </label>
                    <input
                      id="proto-desc"
                      bind:value={draftDescription}
                      placeholder="Optional short note"
                      autocomplete="off"
                      class="h-8 w-full rounded border border-border bg-bg px-2.5 text-[12.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                    />
                  </div>

                  <div class="space-y-1.5 rounded border border-border bg-bg/40 p-2.5">
                    <label class="flex cursor-pointer items-center gap-2 text-[12.5px] text-text">
                      <input type="checkbox" bind:checked={draftAskSources} class="accent-accent" />
                      Ask for source folders
                    </label>
                    <label class="flex cursor-pointer items-center gap-2 text-[12.5px] text-text">
                      <input
                        type="checkbox"
                        bind:checked={draftRequireZero}
                        class="accent-accent"
                      />
                      Require 0 open bugs to finish
                    </label>
                  </div>

                  <div>
                    <div class="mb-1.5 flex items-center justify-between">
                      <span class="text-[12px] font-medium text-muted">Standards</span>
                      <button
                        type="button"
                        onclick={addStandard}
                        class="rounded border border-border bg-surface px-2 py-0.5 text-[11px] text-text hover:bg-hover"
                      >
                        + Standard
                      </button>
                    </div>
                    {#if draftStandards.length === 0}
                      <p
                        class="rounded border border-dashed border-border py-3 text-center text-[11.5px] text-subtle"
                      >
                        No standards yet.
                      </p>
                    {:else}
                      <div
                        class="space-y-2 {dragStdKey !== null || dragSub
                          ? 'cursor-grabbing select-none'
                          : ''}"
                      >
                        {#each draftStandards as std, sIdx (std._key)}
                          {@const isDraggingStd = dragStdKey === std._key}
                          <div
                            animate:flip={{
                              duration: dragStdKey !== null ? uiStore.flipDuration(140) : 0,
                            }}
                            data-proto-std-key={std._key}
                            class="rounded border p-2 transition-colors {isDraggingStd
                              ? 'border-dashed border-accent/70 bg-accent/8 opacity-45'
                              : 'border-border bg-bg/50'}"
                          >
                            <div class="flex items-center gap-1.5">
                              <span
                                role="presentation"
                                data-drag-handle
                                title="Drag to reorder"
                                onpointerdown={(e) => startStdDrag(e, std)}
                                class="flex h-6 w-4 shrink-0 cursor-grab items-center justify-center rounded text-subtle hover:bg-hover hover:text-text active:cursor-grabbing"
                              >
                                <svg
                                  class="h-3.5 w-3.5"
                                  viewBox="0 0 16 16"
                                  fill="currentColor"
                                  aria-hidden="true"
                                >
                                  <circle cx="5.5" cy="3.5" r="1.2" />
                                  <circle cx="10.5" cy="3.5" r="1.2" />
                                  <circle cx="5.5" cy="8" r="1.2" />
                                  <circle cx="10.5" cy="8" r="1.2" />
                                  <circle cx="5.5" cy="12.5" r="1.2" />
                                  <circle cx="10.5" cy="12.5" r="1.2" />
                                </svg>
                              </span>
                              <input
                                value={std.title}
                                oninput={(e) =>
                                  updateStandardTitle(
                                    sIdx,
                                    (e.currentTarget as HTMLInputElement).value,
                                  )}
                                onkeydown={(e) => {
                                  if (e.key === "Enter") {
                                    e.preventDefault();
                                    void addStandard();
                                  }
                                }}
                                placeholder="Standard title"
                                aria-label="Standard {sIdx + 1} title"
                                class="h-7 min-w-0 flex-1 rounded border border-border bg-bg px-2 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                              />
                              <button
                                type="button"
                                onclick={() => addSubtask(sIdx)}
                                class="shrink-0 rounded px-1.5 py-1 text-[11px] text-muted hover:bg-hover hover:text-text"
                                title="Add subtask"
                              >
                                + Subtask
                              </button>
                              <button
                                type="button"
                                onclick={() => removeStandard(sIdx)}
                                class="shrink-0 rounded px-1.5 py-1 text-[11px] text-subtle hover:bg-hover hover:text-danger"
                                aria-label="Remove standard {sIdx + 1}"
                              >
                                ×
                              </button>
                            </div>
                            {#if std.subtasks.length > 0}
                              <div class="mt-1.5 space-y-1 pl-5">
                                {#each std.subtasks as sub, subIdx (sub._key)}
                                  {@const isDraggingSub =
                                    dragSub?.stdKey === std._key && dragSub?.subKey === sub._key}
                                  <div
                                    animate:flip={{
                                      duration: dragSub ? uiStore.flipDuration(140) : 0,
                                    }}
                                    data-proto-sub-key={sub._key}
                                    class="flex items-center gap-1.5 rounded border transition-colors {isDraggingSub
                                      ? 'border-dashed border-accent/70 bg-accent/8 px-1 opacity-45'
                                      : 'border-transparent'}"
                                  >
                                    <span
                                      role="presentation"
                                      data-drag-handle
                                      title="Drag to reorder subtask"
                                      onpointerdown={(e) => startSubDrag(e, std, sub)}
                                      class="flex h-5 w-3.5 shrink-0 cursor-grab items-center justify-center rounded text-subtle hover:bg-hover hover:text-text active:cursor-grabbing"
                                    >
                                      <svg
                                        class="h-3 w-3"
                                        viewBox="0 0 16 16"
                                        fill="currentColor"
                                        aria-hidden="true"
                                      >
                                        <circle cx="5.5" cy="4" r="1.2" />
                                        <circle cx="10.5" cy="4" r="1.2" />
                                        <circle cx="5.5" cy="8" r="1.2" />
                                        <circle cx="10.5" cy="8" r="1.2" />
                                        <circle cx="5.5" cy="12" r="1.2" />
                                        <circle cx="10.5" cy="12" r="1.2" />
                                      </svg>
                                    </span>
                                    <input
                                      value={sub.title}
                                      oninput={(e) =>
                                        updateSubtaskTitle(
                                          sIdx,
                                          subIdx,
                                          (e.currentTarget as HTMLInputElement).value,
                                        )}
                                      onkeydown={(e) => {
                                        if (e.key === "Enter") {
                                          e.preventDefault();
                                          void addSubtask(sIdx);
                                        }
                                      }}
                                      placeholder="Subtask title"
                                      aria-label="Standard {sIdx + 1} subtask {subIdx + 1}"
                                      class="h-6 min-w-0 flex-1 rounded border border-border bg-bg px-2 text-[11.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
                                    />
                                    <button
                                      type="button"
                                      onclick={() => removeSubtask(sIdx, subIdx)}
                                      class="shrink-0 rounded px-1.5 py-0.5 text-[11px] text-subtle hover:bg-hover hover:text-danger"
                                      aria-label="Remove subtask {subIdx + 1}"
                                    >
                                      ×
                                    </button>
                                  </div>
                                {/each}
                              </div>
                            {/if}
                          </div>
                        {/each}
                      </div>
                    {/if}
                  </div>
                </div>

                {#if protoError}
                  <p
                    class="mt-3 rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger"
                  >
                    {protoError}
                  </p>
                {/if}

                <div class="mt-4 flex items-center justify-end gap-1.5">
                  <button
                    type="button"
                    onclick={() => {
                      resetDragState();
                      editing = false;
                      protoError = null;
                    }}
                    class="h-8 rounded border border-border px-3 text-[12.5px] text-muted hover:bg-hover hover:text-text"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    disabled={savingProto}
                    class="h-8 rounded bg-accent px-3.5 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90 disabled:opacity-50"
                  >
                    {savingProto ? "Saving…" : "Save protocol"}
                  </button>
                </div>
              </form>
            {/if}
          </div>
        </div>
      </div>
    </div>
  </div>
  {#if (dragStdKey !== null || dragSub) && dragPointer}
    {@const scale = uiStore.scale || 1}
    {@const left = Math.max(8, dragPointer.x / scale - dragGrabOffset.x)}
    {@const top = Math.max(8, dragPointer.y / scale - dragGrabOffset.y)}
    <div
      class="pointer-events-none fixed z-[60] flex items-center gap-2 rounded-md border border-accent/75 bg-surface px-2.5 py-1.5 shadow-xl ring-1 ring-accent/35"
      style="left: {left}px; top: {top}px; width: {dragCardWidth}px"
      aria-hidden="true"
    >
      <svg class="h-3.5 w-3.5 shrink-0 text-accent" viewBox="0 0 16 16" fill="currentColor">
        <circle cx="5.5" cy="3.5" r="1.2" />
        <circle cx="10.5" cy="3.5" r="1.2" />
        <circle cx="5.5" cy="8" r="1.2" />
        <circle cx="10.5" cy="8" r="1.2" />
        <circle cx="5.5" cy="12.5" r="1.2" />
        <circle cx="10.5" cy="12.5" r="1.2" />
      </svg>
      <span dir="auto" class="min-w-0 flex-1 truncate text-[12px] font-medium text-text">
        {dragPreviewLabel}
      </span>
    </div>
  {/if}
{/if}
