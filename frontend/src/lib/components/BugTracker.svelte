<script lang="ts">
  import { onDestroy, tick } from "svelte";
  import { flip } from "svelte/animate";
  import {
    PRIORITIES,
    SEVERITIES,
    compareTimestamps,
    createBug,
    formatBugLine,
    parseBugFile,
    parseTimestampMs,
    serializeBugFile,
    toggleBugDone,
    type BugEntry,
    type BugPriority,
    type BugSeverity,
  } from "../editor/bugs";
  import { findVerticalDropIndex, moveItem } from "../editor/reorder";
  import { renderInlineMarkdown, wrapInputSelection } from "../editor/inlineFormat";
  import { buildCaseBugKey, createCaseFromBug, extractCaseRef } from "../editor/caseLinks";
  import { createSuite, nextCaseId, nextSuiteId, parseQase, serializeQase } from "../editor/qase";
  import { VaultService, call, type TreeNode, errorMessage } from "../ipc";
  import {
    findCaseFilesForBug,
    isTestRunnerEnabled,
    syncCaseStatusFromBug,
  } from "../plugins/runnerClient";
  import { PLUGIN_UI_REGISTRY } from "../plugins/registry";
  import { pluginsStore } from "../state/plugins.svelte";
  import { editorStore } from "../state/editor.svelte";
  import { emitPluginEvent } from "../plugins/events";
  import { uiStore } from "../state/ui.svelte";
  import { vaultStore } from "../state/vault.svelte";
  import AttachmentChips from "./AttachmentChips.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";
  import DatePicker from "./DatePicker.svelte";
  import FilterPopover from "./FilterPopover.svelte";

  const initial = parseBugFile(editorStore.draftText);
  let lastExternalVersion = editorStore.externalVersion;

  let headerLines = $state<string[]>(initial.headerLines);
  let trailingLines = $state<string[]>(initial.trailingLines);
  let bugs = $state<BugEntry[]>(initial.bugs);

  $effect(() => {
    const version = editorStore.externalVersion;
    if (version === lastExternalVersion) return;
    lastExternalVersion = version;
    stopDragAutoScroll();
    resetBugDrag(false);
    dragSelecting = false;
    dragAnchorIndex = -1;
    dragBaseSelected = {};
    const parsed = parseBugFile(editorStore.draftText);
    headerLines = parsed.headerLines;
    trailingLines = parsed.trailingLines;
    bugs = parsed.bugs;
    editingId = null;
    confirmingDeleteId = null;
    editingMeta = null;
    selectedIds = {};
    selectionAnchor = null;
  });
  let mode = $state<"tracker" | "source">("tracker");
  let statusFilter = $state<"open" | "done" | "all">("open");
  let createdFilter = $state("");
  let completedFilter = $state("");
  let bulkConfirm = $state<"complete" | "delete" | null>(null);
  let bulkDialogEl = $state<HTMLElement | null>(null);
  let bulkCancelBtn = $state<HTMLButtonElement | null>(null);
  let bulkPreviousFocus: HTMLElement | null = null;
  let bugCtxMenu = $state<{ x: number; y: number; bugId: string | null } | null>(null);

  function handleBugListContextMenu(e: MouseEvent): void {
    if (e.shiftKey) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("input, textarea, select")) return;
    e.preventDefault();
    const card = target?.closest<HTMLElement>("[data-bug-id]");
    bugCtxMenu = { x: e.clientX, y: e.clientY, bugId: card?.dataset.bugId ?? null };
  }

  const bugCtxMenuItems = $derived.by((): MenuItem[] => {
    const m = bugCtxMenu;
    if (!m) return [];
    if (!m.bugId) {
      return [
        {
          kind: "action",
          label: "Add new bug",
          icon: "file",
          onSelect: () => newTitleEl?.focus(),
        },
        {
          kind: "action",
          label: "Select all visible",
          icon: "selectAll",
          disabled: visibleBugs.length === 0,
          onSelect: () => selectAllVisible(),
        },
        { kind: "separator" },
        {
          kind: "action",
          label: "Copy open bugs",
          icon: "copy",
          disabled: openCount === 0,
          onSelect: () =>
            void copyLines(
              bugs.filter((b) => !b.done),
              "open",
            ),
        },
        {
          kind: "action",
          label: "Export open bugs (.md)",
          icon: "file",
          disabled: openCount === 0 || exportedState === "saving",
          onSelect: () =>
            void exportBugsToMarkdown(
              bugs.filter((b) => !b.done),
              "open",
            ),
        },
        { kind: "separator" },
        {
          kind: "action",
          label:
            uiStore.bugAddPosition === "top" ? "Move composer to bottom" : "Move composer to top",
          icon: "switch",
          onSelect: () => uiStore.toggleBugAddPosition(),
        },
        {
          kind: "action",
          label: "Switch to Source",
          icon: "code",
          onSelect: () => switchMode("source"),
        },
      ];
    }
    const bug = bugs.find((b) => b.id === m.bugId);
    if (!bug) return [];
    const caseRef = extractCaseRef(bug.title);
    const isSel = !!selectedIds[bug.id];
    return [
      {
        kind: "action",
        label: "Edit bug",
        icon: "rename",
        onSelect: () => startEdit(bug),
      },
      {
        kind: "action",
        label: bug.done ? "Reopen bug" : "Mark complete",
        icon: "task",
        onSelect: () => toggle(bug.id),
      },
      { kind: "separator" },
      {
        kind: "submenu",
        label: `Severity (${bug.severity})`,
        icon: "format",
        items: SEVERITIES.map((sev) => ({
          kind: "action",
          label: sev.charAt(0).toUpperCase() + sev.slice(1) + (bug.severity === sev ? " ✓" : ""),
          onSelect: () => setSeverity(bug.id, sev),
        })),
      },
      {
        kind: "submenu",
        label: `Priority (${bug.priority.toUpperCase()})`,
        icon: "format",
        items: PRIORITIES.map((prio) => ({
          kind: "action",
          label: prio.toUpperCase() + (bug.priority === prio ? " ✓" : ""),
          onSelect: () => setPriority(bug.id, prio),
        })),
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Copy bug",
        icon: "copy",
        onSelect: () => void copyLines([bug], bug.id),
      },
      {
        kind: "action",
        label: "Export bug (.md)",
        icon: "file",
        disabled: exportedState === "saving",
        onSelect: () => void exportBugsToMarkdown([bug], "selected"),
      },
      {
        kind: "action",
        label: "Attach image…",
        icon: "folder",
        onSelect: () => {
          const input = bugListEl?.querySelector<HTMLInputElement>(
            `[data-bug-id="${bug.id}"] input[type="file"]`,
          );
          input?.click();
        },
      },
      ...(caseRef
        ? [
            {
              kind: "action" as const,
              label: `Open linked case #${caseRef.caseId}`,
              icon: "link" as const,
              onSelect: () => void openCaseFromBug(caseRef.caseId),
            },
          ]
        : isTestRunnerEnabled()
          ? [
              {
                kind: "action" as const,
                label: "Create test case from bug",
                icon: "file" as const,
                onSelect: () => void createTestCaseFromBug(bug),
              },
            ]
          : []),
      { kind: "separator" },
      {
        kind: "action",
        label: isSel ? "Deselect" : "Select",
        icon: "selectAll",
        onSelect: () => setSelected(bug.id, !isSel),
      },
      {
        kind: "action",
        label: "Delete bug",
        icon: "trash",
        danger: true,
        onSelect: () => (confirmingDeleteId = bug.id),
      },
    ];
  });

  $effect(() => {
    if (bulkConfirm) {
      bulkPreviousFocus = document.activeElement as HTMLElement | null;
      queueMicrotask(() => bulkCancelBtn?.focus());
    } else if (bulkPreviousFocus) {
      const target = bulkPreviousFocus;
      bulkPreviousFocus = null;
      queueMicrotask(() => target.focus());
    }
  });

  let newTitle = $state("");
  let newTitleEl = $state<HTMLTextAreaElement | null>(null);
  let newAttachments = $state<string[]>([]);
  let attachInputEl = $state<HTMLInputElement | null>(null);
  let attaching = $state(false);
  let newSeverity = $state<BugSeverity>("medium");
  let newPriority = $state<BugPriority>("p2");

  const IMAGE_EXT_RE = /\.(png|jpe?g|webp|gif|bmp)$/i;

  function isImageFile(file: File): boolean {
    if (file.type === "image/svg+xml" || /\.svg$/i.test(file.name)) return false;
    return file.type.startsWith("image/") || IMAGE_EXT_RE.test(file.name);
  }

  async function saveImageFiles(files: File[]): Promise<string[]> {
    const saved: string[] = [];
    for (const file of files) {
      if (!isImageFile(file)) continue;
      const res = await editorStore.savePastedImage(file);
      if (res) saved.push(res.relPath);
    }
    return saved;
  }

  let fileDropBugId = $state<string | null>(null);

  async function handleComposerPaste(e: ClipboardEvent): Promise<void> {
    const items = Array.from(e.clipboardData?.items ?? []);
    const files: File[] = [];
    for (const item of items) {
      if (item.type.startsWith("image/")) {
        const f = item.getAsFile();
        if (f) files.push(f);
      }
    }
    if (files.length === 0) return;
    e.preventDefault();
    attaching = true;
    try {
      const added = await saveImageFiles(files);
      if (added.length > 0) {
        newAttachments = [...newAttachments, ...added];
      }
    } finally {
      attaching = false;
    }
  }

  async function handleComposerFilePick(e: Event): Promise<void> {
    const input = e.currentTarget as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    input.value = "";
    if (files.length === 0) return;
    attaching = true;
    try {
      const added = await saveImageFiles(files);
      if (added.length > 0) {
        newAttachments = [...newAttachments, ...added];
      }
    } finally {
      attaching = false;
    }
  }

  function autoResizeNewTitle(): void {
    if (!newTitleEl) return;
    newTitleEl.style.height = "auto";
    const borderY = newTitleEl.offsetHeight - newTitleEl.clientHeight;
    const nextH = newTitleEl.scrollHeight + borderY;
    newTitleEl.style.height = `${Math.min(nextH, 160)}px`;
    newTitleEl.style.overflowY = nextH > 160 ? "auto" : "hidden";
  }

  let editingId = $state<string | null>(null);
  let editValue = $state("");
  let editInput = $state<HTMLTextAreaElement | null>(null);

  function autoResizeEditInput(): void {
    const el = editInput;
    if (!el) return;
    el.style.height = "auto";
    const maxH = 220;
    const next = Math.min(el.scrollHeight, maxH);
    el.style.height = `${next}px`;
    el.style.overflowY = el.scrollHeight > maxH ? "auto" : "hidden";
  }
  let confirmingDeleteId = $state<string | null>(null);
  let editingMeta = $state<{ id: string; kind: "severity" | "priority" } | null>(null);
  let completingIds = $state<Record<string, boolean>>({});
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const completingTimers = new Map<string, ReturnType<typeof setTimeout>>();

  let selectedIds = $state<Record<string, boolean>>({});
  let bugListEl = $state<HTMLDivElement | null>(null);
  let dragSelecting = false;
  let dragMode: "select" | "deselect" = "select";
  let dragAnchorIndex = -1;
  let dragBaseSelected: Record<string, boolean> = {};
  let dragStartY = 0;
  let dragLastClientX = 0;
  let dragLastClientY = 0;
  let selectionAnchor = $state<{ x: number; y: number } | null>(null);
  let selectionBarEl = $state<HTMLDivElement | null>(null);
  let viewportSize = $state({
    w: typeof window !== "undefined" ? window.innerWidth : 1280,
    h: typeof window !== "undefined" ? window.innerHeight : 800,
  });

  function handleWindowResize(): void {
    viewportSize = { w: window.innerWidth, h: window.innerHeight };
  }

  const selectionBarPos = $derived.by(() => {
    if (selectedCount === 0 || !selectionAnchor) return null;
    const scale = uiStore.scale || 1;
    const vw = viewportSize.w / scale;
    const vh = viewportSize.h / scale;
    const w = Math.max(310, selectionBarEl?.offsetWidth ?? 310);
    const h = selectionBarEl?.offsetHeight ?? 40;
    const rawX = selectionAnchor.x / scale;
    const rawY = selectionAnchor.y / scale;
    const left = Math.max(12, Math.min(rawX - w / 2, vw - w - 12));
    const above = rawY - h - 14;
    const top = above >= 12 ? above : Math.min(vh - h - 12, rawY + 18);
    return { left, top };
  });
  let dragScrollRaf: number | null = null;

  let dragBugId = $state<string | null>(null);
  let dragOriginBugs: BugEntry[] | null = null;
  let dragPointer = $state<{ x: number; y: number } | null>(null);
  let dragGrabOffset = $state({ x: 24, y: 18 });
  let dragCardWidth = $state(420);

  const draggedBug = $derived(dragBugId ? (bugs.find((b) => b.id === dragBugId) ?? null) : null);

  function resetBugDrag(revert = false): void {
    if (revert && dragOriginBugs) {
      bugs = dragOriginBugs;
    }
    dragBugId = null;
    dragOriginBugs = null;
    dragPointer = null;
  }

  function startBugReorder(e: PointerEvent, id: string): void {
    if (e.button !== 0 || sortBy !== "manual") return;
    e.preventDefault();
    e.stopPropagation();
    dragSelecting = false;
    const card = (e.currentTarget as HTMLElement | null)?.closest<HTMLElement>("[data-bug-id]");
    const rect = card?.getBoundingClientRect();
    const scale = uiStore.scale || 1;
    if (rect) {
      dragGrabOffset = {
        x: Math.min(rect.width / scale - 24, Math.max(12, (e.clientX - rect.left) / scale)),
        y: Math.min(rect.height / scale - 12, Math.max(10, (e.clientY - rect.top) / scale)),
      };
      dragCardWidth = Math.min(640, Math.max(260, rect.width / scale));
    } else {
      dragGrabOffset = { x: 24, y: 18 };
      dragCardWidth = 420;
    }
    dragOriginBugs = [...bugs];
    dragBugId = id;
    dragLastClientX = e.clientX;
    dragLastClientY = e.clientY;
    dragPointer = { x: e.clientX, y: e.clientY };
    if (dragScrollRaf === null) {
      dragScrollRaf = requestAnimationFrame(stepDragAutoScroll);
    }
  }

  function liveReorderBugAtY(clientY: number): void {
    if (!dragBugId || !bugListEl || sortBy !== "manual") return;
    const els = Array.from(bugListEl.querySelectorAll<HTMLElement>("[data-bug-id]"));
    if (els.length < 2) return;
    const currentVisIdx = els.findIndex((el) => el.dataset.bugId === dragBugId);
    if (currentVisIdx === -1) return;
    const targetVisIdx = findVerticalDropIndex(els, clientY, currentVisIdx);
    if (targetVisIdx === -1 || targetVisIdx === currentVisIdx) return;
    const targetId = els[targetVisIdx]?.dataset.bugId;
    if (!targetId || targetId === dragBugId) return;
    const fromIdx = bugs.findIndex((b) => b.id === dragBugId);
    const toIdx = bugs.findIndex((b) => b.id === targetId);
    if (fromIdx === -1 || toIdx === -1 || fromIdx === toIdx) return;
    bugs = moveItem(bugs, fromIdx, toIdx);
  }

  function finishBugReorder(): void {
    const origin = dragOriginBugs;
    resetBugDrag(false);
    if (!origin || sortBy !== "manual") return;
    const changed = origin.length !== bugs.length || origin.some((b, i) => bugs[i]?.id !== b.id);
    if (changed) {
      commit();
    }
  }

  function onBugDragOver(e: DragEvent, id: string): void {
    if (e.dataTransfer?.types.includes("Files")) {
      e.preventDefault();
      e.dataTransfer.dropEffect = "copy";
      fileDropBugId = id;
    }
  }

  function onBugDragLeave(e: DragEvent, id: string): void {
    const current = e.currentTarget as HTMLElement | null;
    const related = e.relatedTarget as Node | null;
    if (related && current?.contains(related)) return;
    if (fileDropBugId === id) fileDropBugId = null;
  }

  function onBugDrop(e: DragEvent, targetId: string): void {
    if (e.dataTransfer?.files && e.dataTransfer.files.length > 0) {
      e.preventDefault();
      fileDropBugId = null;
      const files = Array.from(e.dataTransfer.files);
      void (async () => {
        const added = await saveImageFiles(files);
        if (added.length === 0 && !editorStore.saveError) {
          editorStore.saveError = "Only PNG, JPEG, WebP, GIF, or BMP images can be attached.";
          return;
        }
        appendBugAttachments(targetId, added);
      })();
      return;
    }
    fileDropBugId = null;
  }

  let copiedLabel = $state<string | null>(null);
  let copiedTimer: ReturnType<typeof setTimeout> | null = null;
  let exportedState = $state<"idle" | "saving" | "saved" | "error">("idle");
  let exportedTimer: ReturnType<typeof setTimeout> | null = null;

  onDestroy(() => {
    stopDragAutoScroll();
    if (copiedTimer) clearTimeout(copiedTimer);
    if (exportedTimer) clearTimeout(exportedTimer);
    for (const t of completingTimers.values()) clearTimeout(t);
    completingTimers.clear();
  });

  type BugSort = "manual" | "severity" | "priority" | "created" | "completed";
  type SortDir = "desc" | "asc";
  const SORT_STORAGE_KEY = "bugvault:bug-sort";
  const SORT_DIR_STORAGE_KEY = "bugvault:bug-sort-dir";
  const SEVERITY_RANK: Record<BugSeverity, number> = {
    critical: 0,
    high: 1,
    medium: 2,
    low: 3,
  };
  const PRIORITY_RANK: Record<BugPriority, number> = {
    p0: 0,
    p1: 1,
    p2: 2,
    p3: 3,
  };

  function loadBugSort(): { sort: BugSort; dir: SortDir } {
    let sort: BugSort = "manual";
    let dir: SortDir = "desc";
    try {
      const raw = localStorage.getItem(SORT_STORAGE_KEY);
      if (
        raw === "manual" ||
        raw === "severity" ||
        raw === "priority" ||
        raw === "created" ||
        raw === "completed"
      ) {
        sort = raw;
      } else if (raw === "newest") {
        sort = "created";
        dir = "desc";
      } else if (raw === "oldest") {
        sort = "created";
        dir = "asc";
      }
      const rawDir = localStorage.getItem(SORT_DIR_STORAGE_KEY);
      if (rawDir === "asc" || rawDir === "desc") {
        dir = rawDir;
      }
    } catch {
      // Storage may be unavailable.
    }
    return { sort, dir };
  }

  function formatDayKey(d: Date): string {
    const pad = (n: number): string => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  function formatBatchLabel(rawTimestamp: string, referenceTimestamp: string | null): string {
    const time = rawTimestamp.slice(11, 16);
    const day = rawTimestamp.slice(0, 10);
    const ms = parseTimestampMs(rawTimestamp);
    if (ms === null) return time || day;

    const now = new Date();
    const todayKey = formatDayKey(now);
    const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    const yesterdayKey = formatDayKey(yesterday);

    const isFirstOnDay = referenceTimestamp === null || referenceTimestamp.slice(0, 10) !== day;

    if (day === todayKey) {
      if (!isFirstOnDay) return time;
      return time ? `Today · ${time}` : "Today";
    }
    if (day === yesterdayKey) {
      return time ? `Yesterday · ${time}` : "Yesterday";
    }
    const d = new Date(ms);
    const datePart =
      d.getFullYear() === now.getFullYear()
        ? d.toLocaleDateString(undefined, { month: "short", day: "numeric" })
        : d.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
    return time ? `${datePart} · ${time}` : datePart;
  }

  function batchGapBefore(visIdx: number): string | null {
    if (!uiStore.bugBatchSeparatorEnabled) return null;
    if (sortBy !== "created" && sortBy !== "manual") return null;
    const cur = visibleBugs[visIdx];
    if (!cur) return null;
    const curMs = parseTimestampMs(cur.created);
    if (curMs === null) return null;
    if (visIdx === 0) {
      return formatBatchLabel(cur.created, null);
    }
    const prev = visibleBugs[visIdx - 1];
    if (!prev) return null;
    const prevMs = parseTimestampMs(prev.created);
    if (prevMs === null) return null;
    const dayChanged = cur.created.slice(0, 10) !== prev.created.slice(0, 10);
    const diffMs = Math.abs(curMs - prevMs);
    if (!dayChanged && diffMs < uiStore.bugBatchGapMinutes * 60_000) return null;
    return formatBatchLabel(cur.created, prev.created);
  }

  const initialSort = loadBugSort();
  let sortBy = $state<BugSort>(initialSort.sort);
  let sortDir = $state<SortDir>(initialSort.dir);

  function setSortBy(next: BugSort): void {
    sortBy = next;
    try {
      localStorage.setItem(SORT_STORAGE_KEY, next);
    } catch {
      // Storage may be unavailable.
    }
  }

  function setSortDir(next: SortDir): void {
    sortDir = next;
    try {
      localStorage.setItem(SORT_DIR_STORAGE_KEY, next);
    } catch {
      // Storage may be unavailable.
    }
  }

  function toggleSortDir(): void {
    setSortDir(sortDir === "desc" ? "asc" : "desc");
  }

  const openCount = $derived(bugs.filter((b) => !b.done).length);
  const doneCount = $derived(bugs.filter((b) => b.done).length);
  const totalCount = $derived(bugs.length);
  const donePct = $derived(totalCount > 0 ? Math.round((doneCount / totalCount) * 100) : 0);

  const visibleBugs = $derived.by(() => {
    const filtered = bugs.filter((b) => {
      if (statusFilter === "open" && b.done && !completingIds[b.id]) return false;
      if (statusFilter === "done" && !b.done) return false;
      if (createdFilter && !b.created.startsWith(createdFilter)) return false;
      if (completedFilter && !(b.completed ?? "").startsWith(completedFilter)) return false;
      return true;
    });
    const sort = sortBy;
    const dir = sortDir;
    if (sort === "manual") {
      return dir === "asc" ? [...filtered].reverse() : filtered;
    }
    const indexMap: Record<string, number> = Object.create(null);
    filtered.forEach((b, i) => {
      indexMap[b.id] = i;
    });
    const sign = dir === "desc" ? 1 : -1;
    return [...filtered].sort((a, b) => {
      const idxA = indexMap[a.id] ?? 0;
      const idxB = indexMap[b.id] ?? 0;
      switch (sort) {
        case "severity": {
          const d = SEVERITY_RANK[a.severity] - SEVERITY_RANK[b.severity];
          if (d !== 0) return d * sign;
          const p = PRIORITY_RANK[a.priority] - PRIORITY_RANK[b.priority];
          if (p !== 0) return p * sign;
          return (idxA - idxB) * sign;
        }
        case "priority": {
          const d = PRIORITY_RANK[a.priority] - PRIORITY_RANK[b.priority];
          if (d !== 0) return d * sign;
          const s = SEVERITY_RANK[a.severity] - SEVERITY_RANK[b.severity];
          if (s !== 0) return s * sign;
          return (idxA - idxB) * sign;
        }
        case "created": {
          const t = compareTimestamps(b.created, a.created);
          if (t !== 0) return t * sign;
          // Tie-breaker for same-second additions: preserve exact creation order.
          return (idxA - idxB) * sign;
        }
        case "completed": {
          const aDone = a.completed ?? "";
          const bDone = b.completed ?? "";
          if (Boolean(aDone) !== Boolean(bDone)) {
            return aDone ? -1 : 1;
          }
          if (aDone && bDone) {
            const t = compareTimestamps(bDone, aDone);
            if (t !== 0) return t * sign;
          }
          return (idxA - idxB) * sign;
        }
      }
    });
  });

  const selectedBugs = $derived(bugs.filter((b) => selectedIds[b.id]));
  const selectedCount = $derived(selectedBugs.length);
  const selectedOpenCount = $derived(selectedBugs.filter((b) => !b.done).length);
  const hasDateFilter = $derived(createdFilter !== "" || completedFilter !== "");
  const activeFilterCount = $derived(
    (statusFilter !== "open" ? 1 : 0) +
      (createdFilter !== "" ? 1 : 0) +
      (completedFilter !== "" ? 1 : 0) +
      (sortBy !== "manual" ? 1 : 0),
  );

  function resetFilters(): void {
    statusFilter = "open";
    createdFilter = "";
    completedFilter = "";
    setSortBy("manual");
    setSortDir("desc");
  }

  $effect(() => {
    const id = editingId;
    if (!id || !editInput) return;
    autoResizeEditInput();
    editInput.focus();
    editInput.select();

    const onOutsidePointerDown = (e: PointerEvent): void => {
      if (editInput && e.target instanceof Node && !editInput.contains(e.target)) {
        commitEdit(id);
      }
    };
    document.addEventListener("pointerdown", onOutsidePointerDown, true);
    return () => {
      document.removeEventListener("pointerdown", onOutsidePointerDown, true);
    };
  });

  function commit(): void {
    editorStore.updateText(serializeBugFile(headerLines, bugs, trailingLines));
  }

  $effect(() => {
    if (selectedCount > 0 && newTitleEl && document.activeElement === newTitleEl) {
      newTitleEl.blur();
    }
  });

  function addBug(e?: SubmitEvent): void {
    e?.preventDefault();
    if (attaching) return;
    const title = newTitle.replace(/\s*\n+\s*/g, " ").trim();
    if (!title) return;
    const entry = createBug(title, newSeverity, newPriority, new Date(), newAttachments);
    bugs = [entry, ...bugs];
    emitPluginEvent({ type: "bug:logged" });
    if (extractCaseRef(title)) emitPluginEvent({ type: "bug:linked" });
    if (newAttachments.length > 0) emitPluginEvent({ type: "screenshot:added" });
    if (statusFilter === "done") statusFilter = "open";
    newTitle = "";
    newAttachments = [];
    if (newTitleEl) {
      newTitleEl.style.height = "auto";
    }
    commit();
    void tick().then(() => {
      const list = bugListEl;
      if (!list) return;
      const runScroll = (): void => {
        const lastIdx = visibleBugs.length - 1;
        if (lastIdx >= 0 && visibleBugs[lastIdx]?.id === entry.id) {
          list.scrollTo?.({ top: list.scrollHeight, behavior: "smooth" });
          return;
        }
        if (visibleBugs[0]?.id === entry.id) {
          list.scrollTo?.({ top: 0, behavior: "smooth" });
          return;
        }
        const card = list.querySelector<HTMLElement>(`[data-bug-id="${entry.id}"]`);
        scrollCardIntoList(card, false);
      };
      if (typeof requestAnimationFrame === "function") {
        requestAnimationFrame(runScroll);
      } else {
        runScroll();
      }
    });
  }

  function scrollCardIntoList(card: HTMLElement | null | undefined, center = false): void {
    const list = bugListEl;
    if (!list || !card) return;
    // Scroll strictly inside bugListEl so CSS zoom on <html> and ancestor
    // overflow:hidden containers (tab bar, header, sidebar) are never shifted.
    const listRect = list.getBoundingClientRect();
    const cardRect = card.getBoundingClientRect();
    const scale =
      listRect.height > 0 && list.clientHeight > 0 ? listRect.height / list.clientHeight : 1;
    const relTop = (cardRect.top - listRect.top) / scale;
    const relHeight = cardRect.height / scale;
    const relBottom = relTop + relHeight;
    if (center) {
      const target = list.scrollTop + relTop - (list.clientHeight - relHeight) / 2;
      list.scrollTo?.({ top: Math.max(0, target), behavior: "smooth" });
    } else if (relTop < 0) {
      list.scrollTo?.({ top: Math.max(0, list.scrollTop + relTop - 12), behavior: "smooth" });
    } else if (relBottom > list.clientHeight) {
      const maxTop = Math.max(0, list.scrollHeight - list.clientHeight);
      list.scrollTo?.({
        top: Math.min(maxTop, list.scrollTop + relBottom - list.clientHeight + 12),
        behavior: "smooth",
      });
    }
  }

  function collectCaseFiles(nodes: readonly TreeNode[], out: string[] = []): string[] {
    for (const n of nodes) {
      if (n.isDir && n.children) {
        collectCaseFiles(n.children, out);
      } else if (!n.isDir && n.name.toLowerCase().endsWith(".cases.json")) {
        out.push(n.relPath);
      }
    }
    return out;
  }

  async function resolveCaseFilesForThisBug(): Promise<string[]> {
    const bugPath = editorStore.file?.relPath ?? "";
    if (bugPath) {
      const linked = await findCaseFilesForBug(bugPath);
      if (linked.length > 0) return linked;
    }
    return collectCaseFiles(vaultStore.tree);
  }

  let pendingCasePassIds = $state<number[]>([]);

  async function syncCasePassedIfNoOpenBugs(closedCaseIds: readonly number[]): Promise<void> {
    const bugPath = editorStore.file?.relPath ?? "";
    if (!bugPath || closedCaseIds.length === 0 || !isTestRunnerEnabled()) return;
    const unique = [...new Set(closedCaseIds)];
    const ready: number[] = [];
    for (const caseId of unique) {
      const stillOpen = bugs.some((b) => !b.done && extractCaseRef(b.title)?.caseId === caseId);
      if (!stillOpen) ready.push(caseId);
    }
    if (ready.length === 0) return;
    const linked = await findCaseFilesForBug(bugPath);
    if (linked.length === 0) return;
    const next = [...pendingCasePassIds];
    for (const id of ready) {
      if (!next.includes(id)) next.push(id);
    }
    pendingCasePassIds = next;
  }

  async function confirmMarkCasePassed(caseId: number): Promise<void> {
    pendingCasePassIds = pendingCasePassIds.filter((id) => id !== caseId);
    const bugPath = editorStore.file?.relPath ?? "";
    if (!bugPath) return;
    const updated = await syncCaseStatusFromBug(bugPath, caseId, "passed");
    if (updated > 0) {
      editorStore.runnerSyncVersion += 1;
    }
  }

  function dismissMarkCasePassed(caseId: number): void {
    pendingCasePassIds = pendingCasePassIds.filter((id) => id !== caseId);
  }

  async function openCaseFromBug(caseId: number): Promise<void> {
    const files = await resolveCaseFilesForThisBug();
    if (files.length === 0) {
      editorStore.saveError = "No .cases.json file found in this vault.";
      return;
    }
    // Prefer the first linked file that contains caseId.
    for (const f of files) {
      try {
        const raw = await call(VaultService.ReadRawText(f));
        const parsed = parseQase(raw);
        const found = parsed.doc?.suites.some(function walk(s): boolean {
          if (s.cases?.some((c) => c.id === caseId)) return true;
          return (s.suites ?? []).some(walk);
        });
        if (found) {
          await editorStore.jumpToCase(f, caseId);
          return;
        }
      } catch {
        // Continue checking remaining files.
      }
    }
    editorStore.saveError = `Test case #${caseId} not found in any .cases.json file.`;
  }

  async function createTestCaseFromBug(bug: BugEntry): Promise<void> {
    if (extractCaseRef(bug.title)) return;
    const bugPath = editorStore.file?.relPath ?? "";
    let linkedFiles: string[] = [];
    if (bugPath) {
      linkedFiles = await findCaseFilesForBug(bugPath);
    }
    const files = linkedFiles.length > 0 ? linkedFiles : collectCaseFiles(vaultStore.tree);
    if (files.length === 0) {
      editorStore.saveError = "Create a .cases.json file first to add a test case from this bug.";
      return;
    }
    if (linkedFiles.length === 0 && files.length > 1) {
      editorStore.saveError =
        "Multiple .cases.json files found — link this bug file inside the target cases file first.";
      return;
    }
    const targetFile = files[0]!;
    const openTab = editorStore.tabs.find((t) => t.relPath === targetFile);
    if (openTab?.dirty) {
      editorStore.saveError = `Save unsaved changes in ${targetFile} first.`;
      return;
    }
    try {
      const raw = openTab ? openTab.draftText : await call(VaultService.ReadRawText(targetFile));
      const parsed = parseQase(raw);
      if (!parsed.doc) {
        editorStore.saveError = parsed.error ?? `Could not parse ${targetFile}.`;
        return;
      }
      if (parsed.doc.suites.length === 0) {
        parsed.doc.suites = [createSuite(nextSuiteId(parsed.doc.suites), "From Bugs")];
      }
      const newId = nextCaseId(parsed.doc.suites);
      const tc = createCaseFromBug(newId, bug);
      parsed.doc.suites[0]!.cases = [...(parsed.doc.suites[0]!.cases ?? []), tc];
      const nextJson = serializeQase(parsed.doc);
      await call(VaultService.WriteFile(targetFile, nextJson));
      const latestTab = editorStore.tabs.find((t) => t.relPath === targetFile);
      if (latestTab && !latestTab.dirty) {
        editorStore.setLoadedText(targetFile, nextJson);
      } else if (!latestTab) {
        editorStore.invalidateCache(targetFile);
      }
      const marker = buildCaseBugKey(newId);
      bugs = bugs.map((b) => (b.id === bug.id ? { ...b, title: `${marker} ${b.title}` } : b));
      commit();
      emitPluginEvent({ type: "bug:linked" });
    } catch (e) {
      editorStore.saveError = errorMessage(e);
    }
  }

  // Handle jump-to-bug requests from the Test Runner panel.
  $effect(() => {
    const jump = editorStore.pendingBugJump;
    const curPath = editorStore.file?.relPath ?? "";
    if (!jump || jump.relPath !== curPath) return;
    editorStore.pendingBugJump = null;
    statusFilter = "all";
    createdFilter = "";
    completedFilter = "";
    const nextSelected: Record<string, boolean> = {};
    for (const b of bugs) {
      if (extractCaseRef(b.title)?.caseId === jump.caseId) {
        nextSelected[b.id] = true;
      }
    }
    if (Object.keys(nextSelected).length > 0) {
      selectedIds = nextSelected;
      selectionAnchor = null;
      const firstId = Object.keys(nextSelected)[0];
      if (firstId) {
        void tick().then(() => {
          const card = bugListEl?.querySelector<HTMLElement>(`[data-bug-id="${firstId}"]`);
          scrollCardIntoList(card, true);
        });
      }
    }
  });

  function toggle(id: string): void {
    const before = bugs.find((b) => b.id === id);
    const willComplete = before && !before.done;
    const ref = before ? extractCaseRef(before.title) : null;
    if (selectedIds[id]) {
      setSelected(id, false);
    }
    if (willComplete && statusFilter === "open" && uiStore.microAnimated) {
      completingIds = { ...completingIds, [id]: true };
      const prev = completingTimers.get(id);
      if (prev) clearTimeout(prev);
      completingTimers.set(
        id,
        setTimeout(() => {
          completingTimers.delete(id);
          const next = { ...completingIds };
          delete next[id];
          completingIds = next;
        }, 230),
      );
    }
    bugs = bugs.map((b) => (b.id === id ? toggleBugDone(b) : b));
    commit();
    if (willComplete && before) {
      emitPluginEvent({
        type:
          before.severity === "critical" || before.priority === "p0"
            ? "bug:critical_closed"
            : "bug:closed",
      });
    }
    if (ref) {
      if (willComplete) {
        void syncCasePassedIfNoOpenBugs([ref.caseId]);
      } else {
        pendingCasePassIds = pendingCasePassIds.filter((cid) => cid !== ref.caseId);
      }
    }
  }

  function setSeverity(id: string, severity: BugSeverity): void {
    bugs = bugs.map((b) => (b.id === id ? { ...b, severity } : b));
    commit();
  }

  function setPriority(id: string, priority: BugPriority): void {
    bugs = bugs.map((b) => (b.id === id ? { ...b, priority } : b));
    commit();
  }

  function appendBugAttachments(id: string, added: string[]): void {
    if (added.length === 0) return;
    emitPluginEvent({ type: "screenshot:added" });
    bugs = bugs.map((b) => {
      if (b.id !== id) return b;
      const merged = [...(b.attachments ?? [])];
      for (const p of added) {
        if (!merged.includes(p)) merged.push(p);
      }
      return { ...b, attachments: merged };
    });
    commit();
  }

  function removeBugAttachment(id: string, path: string): void {
    bugs = bugs.map((b) => {
      if (b.id !== id) return b;
      const next = (b.attachments ?? []).filter((p) => p !== path);
      return next.length > 0 ? { ...b, attachments: next } : { ...b, attachments: undefined };
    });
    commit();
  }

  async function handleBugFilePick(id: string, e: Event): Promise<void> {
    const input = e.currentTarget as HTMLInputElement;
    const files = Array.from(input.files ?? []);
    input.value = "";
    if (files.length === 0) return;
    const added = await saveImageFiles(files);
    appendBugAttachments(id, added);
  }

  async function handleWindowPaste(e: ClipboardEvent): Promise<void> {
    if (mode !== "tracker") return;
    if (bulkConfirm || document.querySelector('[role="dialog"]')) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("input, textarea, select, [contenteditable='true']")) return;
    const selectedVisible = visibleBugs.filter((b) => selectedIds[b.id]);
    const targetId =
      editingId ?? (selectedVisible.length === 1 ? (selectedVisible[0]?.id ?? null) : null);
    if (!targetId) return;
    const items = Array.from(e.clipboardData?.items ?? []);
    const files: File[] = [];
    for (const item of items) {
      if (item.type.startsWith("image/") && item.type !== "image/svg+xml") {
        const f = item.getAsFile();
        if (f) files.push(f);
      }
    }
    if (files.length === 0) return;
    e.preventDefault();
    const added = await saveImageFiles(files);
    appendBugAttachments(targetId, added);
  }

  async function handleBugEditPaste(id: string, e: ClipboardEvent): Promise<void> {
    const items = Array.from(e.clipboardData?.items ?? []);
    const files: File[] = [];
    for (const item of items) {
      if (item.type.startsWith("image/")) {
        const f = item.getAsFile();
        if (f) files.push(f);
      }
    }
    if (files.length === 0) return;
    e.preventDefault();
    const added = await saveImageFiles(files);
    appendBugAttachments(id, added);
  }

  function startEdit(bug: BugEntry): void {
    editingId = bug.id;
    editValue = bug.title;
  }

  function commitEdit(id: string): void {
    if (editingId !== id) return;
    const next = editValue.replace(/\r?\n+/g, " ").trim();
    editingId = null;
    if (!next) return;
    const prev = bugs.find((b) => b.id === id);
    bugs = bugs.map((b) => (b.id === id ? { ...b, title: next } : b));
    commit();
    if (prev && !extractCaseRef(prev.title) && extractCaseRef(next)) {
      emitPluginEvent({ type: "bug:linked" });
    }
  }

  function removeBug(id: string): void {
    confirmingDeleteId = null;
    if (selectedIds[id]) {
      setSelected(id, false);
    }
    bugs = bugs.filter((b) => b.id !== id);
    commit();
  }

  function handleFormatShortcut(e: KeyboardEvent, onChange: (value: string) => void): void {
    const mod = e.ctrlKey || e.metaKey;
    if (!mod) return;
    const marker =
      e.key.toLowerCase() === "b"
        ? "**"
        : e.key.toLowerCase() === "i"
          ? "*"
          : e.key === "`"
            ? "`"
            : null;
    if (!marker) return;
    e.preventDefault();
    const input = e.currentTarget as HTMLInputElement | HTMLTextAreaElement;
    const res = wrapInputSelection(input, marker);
    onChange(res.value);
    queueMicrotask(() => {
      input.setSelectionRange(res.start, res.end);
    });
  }

  function setSelected(id: string, value: boolean): void {
    if (value) {
      if (!selectedIds[id]) selectedIds = { ...selectedIds, [id]: true };
    } else if (selectedIds[id]) {
      const next = { ...selectedIds };
      delete next[id];
      selectedIds = next;
      if (Object.keys(next).length === 0) {
        selectionAnchor = null;
      }
    }
  }

  function selectAllVisible(): void {
    const next: Record<string, boolean> = { ...selectedIds };
    for (const b of visibleBugs) {
      next[b.id] = true;
    }
    selectedIds = next;
  }

  function clearSelection(): void {
    selectedIds = {};
    selectionAnchor = null;
  }

  function confirmBulkAction(): void {
    const action = bulkConfirm;
    bulkConfirm = null;
    if (!action || selectedCount === 0) return;
    if (action === "complete") {
      const closedCaseIds: number[] = [];
      const closedEvents: ("bug:closed" | "bug:critical_closed")[] = [];
      for (const b of bugs) {
        if (selectedIds[b.id] && !b.done) {
          const ref = extractCaseRef(b.title);
          if (ref) closedCaseIds.push(ref.caseId);
          closedEvents.push(
            b.severity === "critical" || b.priority === "p0" ? "bug:critical_closed" : "bug:closed",
          );
        }
      }
      bugs = bugs.map((b) => (selectedIds[b.id] && !b.done ? toggleBugDone(b) : b));
      clearSelection();
      commit();
      for (const type of closedEvents) {
        emitPluginEvent({ type });
      }
      if (closedCaseIds.length > 0) {
        void syncCasePassedIfNoOpenBugs(closedCaseIds);
      }
      return;
    } else {
      bugs = bugs.filter((b) => !selectedIds[b.id]);
    }
    clearSelection();
    commit();
  }

  function applyDragRange(targetIndex: number): void {
    if (dragAnchorIndex === -1 || targetIndex === -1) return;
    const lo = Math.min(dragAnchorIndex, targetIndex);
    const hi = Math.max(dragAnchorIndex, targetIndex);
    const next: Record<string, boolean> = { ...dragBaseSelected };
    for (let i = lo; i <= hi; i++) {
      const item = visibleBugs[i];
      if (!item) continue;
      if (dragMode === "select") {
        next[item.id] = true;
      } else {
        delete next[item.id];
      }
    }
    selectedIds = next;
  }

  function stopDragAutoScroll(): void {
    if (dragScrollRaf !== null) {
      cancelAnimationFrame(dragScrollRaf);
      dragScrollRaf = null;
    }
  }

  function stepDragAutoScroll(): void {
    if ((!dragSelecting && !dragBugId) || !bugListEl) {
      dragScrollRaf = null;
      return;
    }
    const rect = bugListEl.getBoundingClientRect();
    const edge = 48;
    let delta = 0;
    if (dragLastClientY < rect.top + edge) {
      const ratio = Math.min(1, Math.max(0.25, (rect.top + edge - dragLastClientY) / edge));
      delta = -Math.round(ratio * 14);
    } else if (dragLastClientY > rect.bottom - edge) {
      const ratio = Math.min(1, Math.max(0.25, (dragLastClientY - (rect.bottom - edge)) / edge));
      delta = Math.round(ratio * 14);
    }
    if (delta !== 0) {
      const before = bugListEl.scrollTop;
      bugListEl.scrollTop += delta;
      if (bugListEl.scrollTop !== before) {
        if (dragBugId) {
          liveReorderBugAtY(dragLastClientY);
        } else {
          const probeY = Math.min(rect.bottom - 8, Math.max(rect.top + 8, dragLastClientY));
          const probeX = Math.min(rect.right - 16, Math.max(rect.left + 16, dragLastClientX));
          const hit = document
            .elementFromPoint(probeX, probeY)
            ?.closest<HTMLElement>("[data-bug-id]");
          const hitId = hit?.dataset.bugId;
          if (hitId) {
            const idx = visibleBugs.findIndex((b) => b.id === hitId);
            if (idx !== -1 && dragAnchorIndex !== -1) {
              applyDragRange(idx);
            }
          }
        }
      }
    }
    dragScrollRaf = requestAnimationFrame(stepDragAutoScroll);
  }

  function handleWindowMouseMove(e: MouseEvent): void {
    if (!dragSelecting && !dragBugId) return;
    if ((e.buttons & 1) === 0) {
      handleWindowMouseUp();
      return;
    }
    dragLastClientX = e.clientX;
    dragLastClientY = e.clientY;
    if (dragBugId) {
      dragPointer = { x: e.clientX, y: e.clientY };
      liveReorderBugAtY(e.clientY);
    }
    if (dragScrollRaf === null) {
      dragScrollRaf = requestAnimationFrame(stepDragAutoScroll);
    }
  }

  function handleCardMouseDown(e: MouseEvent, id: string): void {
    if (e.button !== 0) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("button, input, label, select, textarea, a, [data-drag-handle]")) return;
    const idx = visibleBugs.findIndex((b) => b.id === id);
    dragSelecting = true;
    dragMode = selectedIds[id] ? "deselect" : "select";
    dragAnchorIndex = idx;
    dragBaseSelected = { ...selectedIds };
    dragStartY = e.clientY;
    dragLastClientX = e.clientX;
    dragLastClientY = e.clientY;
    selectionAnchor = { x: e.clientX, y: e.clientY };
    if (idx !== -1) {
      applyDragRange(idx);
    } else {
      setSelected(id, dragMode === "select");
    }
    e.preventDefault();
  }

  function handleCardMouseEnter(e: MouseEvent, id: string): void {
    if (dragBugId) {
      if ((e.buttons & 1) === 0) {
        handleWindowMouseUp();
      }
      return;
    }
    if (!dragSelecting) return;
    if ((e.buttons & 1) === 0) {
      handleWindowMouseUp();
      return;
    }
    // Ignore synthetic mouseenter caused by layout shifts while the pointer is stationary.
    if (Math.abs(e.clientY - dragStartY) < 4) return;
    const idx = visibleBugs.findIndex((b) => b.id === id);
    if (idx !== -1 && dragAnchorIndex !== -1) {
      applyDragRange(idx);
    }
  }

  function handleWindowCancel(): void {
    stopDragAutoScroll();
    if (dragBugId) {
      resetBugDrag(true);
    }
    dragSelecting = false;
    dragAnchorIndex = -1;
    dragBaseSelected = {};
  }

  function handleWindowPointerMove(e: PointerEvent): void {
    if (!dragBugId) return;
    if ((e.buttons & 1) === 0) {
      finishBugReorder();
      return;
    }
    dragLastClientX = e.clientX;
    dragLastClientY = e.clientY;
    dragPointer = { x: e.clientX, y: e.clientY };
    liveReorderBugAtY(e.clientY);
    if (dragScrollRaf === null) {
      dragScrollRaf = requestAnimationFrame(stepDragAutoScroll);
    }
  }

  function handleWindowMouseUp(e?: Event): void {
    stopDragAutoScroll();
    if (dragBugId) {
      finishBugReorder();
    }
    if (dragSelecting) {
      const x = e instanceof MouseEvent ? e.clientX : dragLastClientX;
      const y = e instanceof MouseEvent ? e.clientY : dragLastClientY;
      selectionAnchor = { x, y };
    }
    dragSelecting = false;
    dragAnchorIndex = -1;
    dragBaseSelected = {};
  }

  function handleWindowPointerDown(e: PointerEvent): void {
    if (!editingMeta) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("[data-meta-picker]")) return;
    editingMeta = null;
  }

  function handleWindowKey(e: KeyboardEvent): void {
    if (bulkConfirm && e.key === "Tab" && bulkDialogEl) {
      const focusables = Array.from(
        bulkDialogEl.querySelectorAll<HTMLElement>("button:not([disabled])"),
      );
      if (focusables.length > 0) {
        const first = focusables[0];
        const last = focusables[focusables.length - 1];
        if (!bulkDialogEl.contains(document.activeElement)) {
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
      return;
    }
    if (e.key !== "Escape" || e.defaultPrevented) return;
    if (dragBugId) {
      e.preventDefault();
      stopDragAutoScroll();
      resetBugDrag(true);
      return;
    }
    if (bulkConfirm) {
      e.preventDefault();
      bulkConfirm = null;
      return;
    }
    if (document.querySelector('[role="dialog"]')) return;
    if (editingMeta) {
      e.preventDefault();
      editingMeta = null;
      return;
    }
    if (selectedCount > 0 && !editingId) {
      e.preventDefault();
      clearSelection();
    }
  }

  function switchMode(next: "tracker" | "source"): void {
    if (next === mode) return;
    if (next === "tracker") {
      const parsed = parseBugFile(editorStore.draftText);
      headerLines = parsed.headerLines;
      trailingLines = parsed.trailingLines;
      bugs = parsed.bugs;
      editingId = null;
      confirmingDeleteId = null;
      editingMeta = null;
      selectedIds = {};
      resetBugDrag();
    }
    mode = next;
  }

  function handleSourceInput(e: Event): void {
    const el = e.currentTarget as HTMLTextAreaElement;
    editorStore.updateText(el.value);
  }

  type BugShareFlags = { copied?: boolean; exported?: boolean };
  const shareStorageKey = `bugvault:bug-share:${editorStore.file?.relPath ?? "default"}`;

  function bugShareKey(bug: BugEntry): string {
    return `${bug.created ?? ""}|${bug.title.trim()}`;
  }

  function loadShareState(): Record<string, BugShareFlags> {
    try {
      const raw = localStorage.getItem(shareStorageKey);
      if (!raw) return {};
      const parsed: unknown = JSON.parse(raw);
      return typeof parsed === "object" && parsed !== null
        ? (parsed as Record<string, BugShareFlags>)
        : {};
    } catch {
      return {};
    }
  }

  let shareState = $state<Record<string, BugShareFlags>>(loadShareState());

  function markShared(list: readonly BugEntry[], kind: "copied" | "exported"): void {
    const next: Record<string, BugShareFlags> = { ...shareState };
    for (const bug of list) {
      const key = bugShareKey(bug);
      next[key] = { ...next[key], [kind]: true };
    }
    shareState = next;
    try {
      localStorage.setItem(shareStorageKey, JSON.stringify(next));
    } catch {
      // Storage may be unavailable or full.
    }
  }

  async function copyLines(list: readonly BugEntry[], label: string): Promise<void> {
    const text = list.map(formatBugLine).join("\n");
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      markShared(list, "copied");
      copiedLabel = label;
      if (copiedTimer) clearTimeout(copiedTimer);
      copiedTimer = setTimeout(() => (copiedLabel = null), 1500);
    } catch {
      // Clipboard may be unavailable in restricted contexts.
    }
  }

  async function exportBugsToMarkdown(
    list: readonly BugEntry[],
    suffix: "open" | "selected",
  ): Promise<void> {
    if (list.length === 0 || exportedState === "saving") return;
    const rawName = editorStore.file?.name ?? "bugs.bugs.md";
    const baseName = rawName.replace(/\.bugs\.md$/i, "").replace(/\.md$/i, "") || "bugs";
    const suggestedName = `${baseName}-${suffix}.md`;
    const heading = suffix === "open" ? "Open bugs" : `Selected bugs (${list.length})`;
    const body = list.map(formatBugLine).join("\n");
    const markdown = `# ${heading} — ${baseName}\n\n${body}\n`;
    exportedState = "saving";
    try {
      const savedPath = await call(VaultService.ExportMarkdownFile(suggestedName, markdown));
      if (!savedPath) {
        exportedState = "idle";
        return;
      }
      markShared(list, "exported");
      exportedState = "saved";
      if (exportedTimer) clearTimeout(exportedTimer);
      exportedTimer = setTimeout(() => (exportedState = "idle"), 2000);
    } catch {
      exportedState = "error";
      if (exportedTimer) clearTimeout(exportedTimer);
      exportedTimer = setTimeout(() => (exportedState = "idle"), 2500);
    }
  }

  function severityClass(s: BugSeverity): string {
    switch (s) {
      case "critical":
        return "bg-danger/20 text-danger";
      case "high":
        return "bg-h3/20 text-h3";
      case "medium":
        return "bg-accent/15 text-accent";
      case "low":
        return "bg-surface text-muted";
    }
  }

  function priorityClass(p: BugPriority): string {
    switch (p) {
      case "p0":
        return "bg-danger/20 text-danger";
      case "p1":
        return "bg-h3/20 text-h3";
      case "p2":
        return "bg-italic/20 text-italic";
      case "p3":
        return "bg-surface text-muted";
    }
  }
</script>

<svelte:window
  onmousemove={handleWindowMouseMove}
  onmouseup={(e) => handleWindowMouseUp(e)}
  onpointerdown={handleWindowPointerDown}
  onpointermove={handleWindowPointerMove}
  onpointerup={handleWindowMouseUp}
  onpointercancel={handleWindowCancel}
  onblur={handleWindowCancel}
  onresize={handleWindowResize}
  onkeydown={handleWindowKey}
  onpaste={(e) => void handleWindowPaste(e)}
/>

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  <!-- Filter & mode bar -->
  <div
    class="flex shrink-0 flex-wrap items-center justify-between gap-2.5 border-b border-border bg-sidebar/60 px-5 py-2"
  >
    <div class="flex items-center gap-2">
      <span
        class="inline-flex h-6 w-6 items-center justify-center rounded border border-border bg-surface text-danger"
        title="Bug tracker"
        aria-hidden="true"
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.7"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="m8 2 1.88 1.88M14.12 3.88 16 2" />
          <path d="M9 7.13v-1a3.003 3.003 0 1 1 6 0v1" />
          <path d="M12 20c-3.3 0-6-2.7-6-6v-3a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v3c0 3.3-2.7 6-6 6" />
          <path
            d="M12 20v-9M6.53 9C4.6 8.8 3 7.1 3 5M6 13H2M3 21c0-2.1 1.7-3.9 3.8-4M20.97 5c0 2.1-1.6 3.8-3.5 4M22 13h-4M17.2 17c2.1.1 3.8 1.9 3.8 4"
          />
        </svg>
      </span>
      {#if mode === "tracker"}
        <FilterPopover activeCount={activeFilterCount} onReset={resetFilters}>
          <div>
            <span class="mb-1.5 block text-[11px] font-medium text-subtle">Status</span>
            <div
              class="grid grid-cols-3 gap-1 rounded-md border border-border bg-bg p-0.5 text-[11px]"
              role="group"
              aria-label="Bug filter"
            >
              <button
                type="button"
                onclick={() => (statusFilter = "open")}
                aria-pressed={statusFilter === "open"}
                class="rounded-sm px-2 py-1 {statusFilter === 'open'
                  ? 'bg-surface text-text'
                  : 'text-subtle hover:text-text'}"
              >
                Open ({openCount})
              </button>
              <button
                type="button"
                onclick={() => (statusFilter = "done")}
                aria-pressed={statusFilter === "done"}
                class="rounded-sm px-2 py-1 {statusFilter === 'done'
                  ? 'bg-surface text-h2'
                  : 'text-subtle hover:text-text'}"
              >
                Done ({doneCount})
              </button>
              <button
                type="button"
                onclick={() => (statusFilter = "all")}
                aria-pressed={statusFilter === "all"}
                class="rounded-sm px-2 py-1 {statusFilter === 'all'
                  ? 'bg-surface text-text'
                  : 'text-subtle hover:text-text'}"
              >
                All
              </button>
            </div>
          </div>

          <div class="grid grid-cols-1 gap-2">
            <div>
              <span class="mb-1 block text-[11px] font-medium text-subtle">Added date</span>
              <DatePicker
                bind:value={createdFilter}
                placeholder="Any date"
                ariaLabel="Filter by added date"
                class="w-full"
              />
            </div>
            <div>
              <span class="mb-1 block text-[11px] font-medium text-subtle">Completed date</span>
              <DatePicker
                bind:value={completedFilter}
                placeholder="Any date"
                ariaLabel="Filter by completed date"
                class="w-full"
              />
            </div>
          </div>
          <div>
            <span class="mb-1.5 block text-[11px] font-medium text-subtle">Sort by</span>
            <div
              class="grid grid-cols-3 gap-1 rounded-md border border-border bg-bg p-0.5 text-[11px]"
              role="group"
              aria-label="Sort bugs"
            >
              {#each [{ id: "manual", label: "Manual" }, { id: "severity", label: "Severity" }, { id: "priority", label: "Priority" }, { id: "created", label: "Added" }, { id: "completed", label: "Completed" }] as opt (opt.id)}
                <button
                  type="button"
                  onclick={() => setSortBy(opt.id as BugSort)}
                  aria-pressed={sortBy === opt.id}
                  class="rounded-sm px-1.5 py-1 transition-colors {sortBy === opt.id
                    ? 'bg-surface text-text'
                    : 'text-subtle hover:text-text'}"
                >
                  {opt.label}
                </button>
              {/each}
            </div>
          </div>
        </FilterPopover>
        <button
          type="button"
          onclick={toggleSortDir}
          aria-pressed={sortDir === "asc"}
          title={sortDir === "desc"
            ? "Sort order: Descending (click to flip)"
            : "Sort order: Ascending (click to flip)"}
          aria-label={sortDir === "desc" ? "Flip sort to ascending" : "Flip sort to descending"}
          class="flex h-7 w-7 shrink-0 items-center justify-center rounded-md border transition-colors {sortDir ===
          'asc'
            ? 'border-accent/50 bg-accent/10 text-accent'
            : 'border-border bg-surface text-muted hover:bg-hover hover:text-text'}"
        >
          <svg
            class="h-3.5 w-3.5 transition-transform duration-150 {sortDir === 'asc'
              ? 'rotate-180'
              : ''}"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="m3 16 4 4 4-4M7 20V4M11 4h10M11 8h7M11 12h4" />
          </svg>
        </button>
      {/if}
    </div>

    <div class="flex items-center gap-1.5">
      {#if mode === "tracker"}
        <button
          type="button"
          onclick={() => uiStore.toggleBugAddPosition()}
          class="flex h-6 w-6 items-center justify-center rounded border border-border bg-surface text-muted transition-colors hover:bg-hover hover:text-text"
          title={uiStore.bugAddPosition === "top"
            ? "Move quick add box to bottom"
            : "Move quick add box to top"}
          aria-label={uiStore.bugAddPosition === "top"
            ? "Move quick add box to bottom"
            : "Move quick add box to top"}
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
            {#if uiStore.bugAddPosition === "top"}
              <rect x="3" y="4" width="18" height="16" rx="2" />
              <path d="M3 14h18" />
            {:else}
              <rect x="3" y="4" width="18" height="16" rx="2" />
              <path d="M3 10h18" />
            {/if}
          </svg>
        </button>
      {/if}

      <button
        type="button"
        onclick={() =>
          void copyLines(
            bugs.filter((b) => !b.done),
            "open",
          )}
        disabled={openCount === 0 || mode === "source"}
        title={copiedLabel === "open" ? "Copied open bugs" : "Copy open bugs"}
        aria-label={copiedLabel === "open" ? "Copied open bugs" : "Copy open bugs"}
        class="inline-flex h-6 w-6 items-center justify-center rounded border border-border bg-surface transition-colors hover:bg-hover disabled:opacity-40 {copiedLabel ===
        'open'
          ? 'text-h2'
          : 'text-muted hover:text-text'}"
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
          {#if copiedLabel === "open"}
            <path d="M20 6 9 17l-5-5" />
          {:else}
            <rect x="9" y="9" width="13" height="13" rx="2" />
            <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
          {/if}
        </svg>
      </button>

      <button
        type="button"
        onclick={() =>
          void exportBugsToMarkdown(
            bugs.filter((b) => !b.done),
            "open",
          )}
        disabled={openCount === 0 || mode === "source" || exportedState === "saving"}
        title={exportedState === "saving"
          ? "Exporting…"
          : exportedState === "saved"
            ? "Exported open bugs"
            : exportedState === "error"
              ? "Export failed"
              : "Export open bugs to self-contained Markdown (.md) with embedded images"}
        aria-label="Export open bugs"
        class="inline-flex h-6 w-6 items-center justify-center rounded border border-border bg-surface transition-colors hover:bg-hover disabled:opacity-40 {exportedState ===
        'saved'
          ? 'text-h2'
          : exportedState === 'error'
            ? 'text-danger'
            : 'text-muted hover:text-text'}"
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
          {#if exportedState === "saved"}
            <path d="M20 6 9 17l-5-5" />
          {:else}
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
            <path d="m7 10 5 5 5-5M12 15V3" />
          {/if}
        </svg>
      </button>

      <div
        class="flex items-center rounded border border-border bg-bg p-0.5 text-[11px]"
        role="group"
        aria-label="Tracker mode"
      >
        <button
          type="button"
          onclick={() => switchMode("tracker")}
          aria-pressed={mode === "tracker"}
          class="rounded-sm px-2 py-0.5 {mode === 'tracker'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
          Tracker
        </button>
        <button
          type="button"
          onclick={() => switchMode("source")}
          aria-pressed={mode === "source"}
          class="rounded-sm px-2 py-0.5 {mode === 'source'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
          Source
        </button>
      </div>
    </div>
  </div>

  {#if mode === "source"}
    <textarea
      value={editorStore.draftText}
      oninput={handleSourceInput}
      dir="auto"
      spellcheck="false"
      aria-label="Bug tracker source"
      class="min-h-0 flex-1 resize-none bg-bg px-6 py-4 font-mono text-[13px] leading-relaxed text-text outline-none selection:bg-accent/25"
    ></textarea>
  {:else}
    {#snippet composerCard()}
      <!-- Quick add composer card -->
      <div
        class="relative shrink-0 bg-bg px-5 py-3.5 {uiStore.bugAddPosition === 'top'
          ? 'border-b border-border/60'
          : 'border-t border-border/60'}"
      >
        <form onsubmit={addBug} class="space-y-3 rounded-lg border border-border bg-sidebar/50 p-3">
          <div class="flex items-end gap-2.5">
            <textarea
              bind:this={newTitleEl}
              bind:value={newTitle}
              rows="1"
              dir="auto"
              oninput={autoResizeNewTitle}
              onpaste={(e) => void handleComposerPaste(e)}
              onkeydown={(e) => {
                handleFormatShortcut(e, (v) => {
                  newTitle = v;
                  queueMicrotask(autoResizeNewTitle);
                });
                if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
                  e.preventDefault();
                  addBug();
                }
              }}
              placeholder="Add a bug… (paste screenshot or attach)"
              aria-label="New bug title"
              class="max-h-[160px] min-h-[38px] min-w-0 flex-1 resize-none overflow-x-hidden overflow-y-hidden rounded-md border border-border bg-bg px-3 py-2 text-[13.5px] leading-snug text-text placeholder:text-subtle focus:border-accent focus:outline-none"
            ></textarea>
            <input
              bind:this={attachInputEl}
              type="file"
              accept="image/*"
              multiple
              onchange={(e) => void handleComposerFilePick(e)}
              class="hidden"
              tabindex="-1"
            />
            <button
              type="button"
              onclick={() => attachInputEl?.click()}
              disabled={attaching}
              title="Attach image"
              aria-label="Attach image"
              class="flex h-9 w-9 shrink-0 items-center justify-center rounded-md border border-border bg-bg text-muted transition-colors hover:bg-hover hover:text-text disabled:opacity-40"
            >
              <svg
                class="h-4 w-4"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path
                  d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"
                />
              </svg>
            </button>
            <button
              type="submit"
              disabled={attaching}
              class="h-9 shrink-0 rounded-md bg-accent px-4 text-[13px] font-medium text-bg transition-opacity hover:opacity-90 disabled:opacity-45"
            >
              {attaching ? "…" : "Add"}
            </button>
          </div>

          {#if newAttachments.length > 0}
            <AttachmentChips
              paths={newAttachments}
              onRemove={(p) => (newAttachments = newAttachments.filter((a) => a !== p))}
            />
          {/if}

          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="flex flex-wrap items-center gap-4">
              <div class="flex items-center gap-2">
                <span class="text-[11.5px] font-medium text-subtle">Severity</span>
                <div
                  class="flex items-center gap-0.5 rounded-md border border-border/80 bg-bg p-0.5"
                  role="group"
                  aria-label="New bug severity"
                >
                  {#each SEVERITIES as s (s)}
                    <button
                      type="button"
                      onclick={() => (newSeverity = s)}
                      aria-pressed={newSeverity === s}
                      class="rounded px-2.5 py-1 text-[11.5px] capitalize transition-colors {newSeverity ===
                      s
                        ? severityClass(s)
                        : 'text-subtle hover:bg-hover hover:text-text'}"
                    >
                      {s}
                    </button>
                  {/each}
                </div>
              </div>

              <div class="flex items-center gap-2">
                <span class="text-[11.5px] font-medium text-subtle">Priority</span>
                <div
                  class="flex items-center gap-0.5 rounded-md border border-border/80 bg-bg p-0.5"
                  role="group"
                  aria-label="New bug priority"
                >
                  {#each PRIORITIES as p (p)}
                    <button
                      type="button"
                      onclick={() => (newPriority = p)}
                      aria-pressed={newPriority === p}
                      class="rounded px-2.5 py-1 font-mono text-[11.5px] uppercase transition-colors {newPriority ===
                      p
                        ? priorityClass(p)
                        : 'text-subtle hover:bg-hover hover:text-text'}"
                    >
                      {p}
                    </button>
                  {/each}
                </div>
              </div>
            </div>

            <span class="hidden text-[11px] text-subtle/70 md:inline">
              **bold** · *italic* · `code`
            </span>
          </div>
        </form>
      </div>
    {/snippet}

    {#if totalCount > 0}
      {@const ActiveBossBanner = pluginsStore.isEnabled("boss-fight")
        ? PLUGIN_UI_REGISTRY["boss-fight"]?.bugBanner
        : undefined}
      {#if ActiveBossBanner}
        <ActiveBossBanner
          relPath={editorStore.file?.relPath ?? ""}
          {bugs}
          {openCount}
          {doneCount}
          {donePct}
          {statusFilter}
          onToggleFilter={(target) => {
            statusFilter = statusFilter === target ? "all" : target;
          }}
        />
      {:else}
        <div
          class="flex shrink-0 items-center gap-2.5 border-b border-border/60 bg-sidebar/50 px-5 py-1.5 text-[11px]"
        >
          <button
            type="button"
            onclick={() => (statusFilter = statusFilter === "open" ? "all" : "open")}
            aria-pressed={statusFilter === "open"}
            title="Filter open bugs"
            class="inline-flex shrink-0 items-center gap-1 rounded px-1 py-0.5 font-mono tabular-nums transition-colors hover:bg-hover {statusFilter ===
            'open'
              ? 'bg-danger/15 text-danger'
              : 'text-muted'}"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-danger" aria-hidden="true"></span>
            {openCount}
          </button>

          <div
            class="flex h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-bg"
            role="progressbar"
            aria-label="Bugs resolved"
            aria-valuenow={doneCount}
            aria-valuemin={0}
            aria-valuemax={totalCount}
          >
            {#if doneCount > 0}
              <div
                class="h-full bg-success transition-[width] duration-300"
                style:width="{donePct}%"
              ></div>
            {/if}
            {#if openCount > 0}
              <div
                class="h-full bg-danger/55 transition-[width] duration-300"
                style:width="{100 - donePct}%"
              ></div>
            {/if}
          </div>

          <button
            type="button"
            onclick={() => (statusFilter = statusFilter === "done" ? "all" : "done")}
            aria-pressed={statusFilter === "done"}
            title="Filter closed bugs"
            class="inline-flex shrink-0 items-center gap-1 rounded px-1 py-0.5 font-mono tabular-nums transition-colors hover:bg-hover {statusFilter ===
            'done'
              ? 'bg-success/15 text-success'
              : 'text-muted'}"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-success" aria-hidden="true"></span>
            {doneCount}
          </button>

          <span
            class="shrink-0 font-mono text-[10.5px] text-subtle tabular-nums"
            title="{doneCount} of {totalCount} bugs closed"
          >
            {donePct}%
          </span>
        </div>
      {/if}
    {/if}

    {#if uiStore.bugAddPosition === "top"}
      {@render composerCard()}
    {/if}

    <!-- Bug entries -->
    <div class="relative flex min-h-0 flex-1 flex-col">
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div
        bind:this={bugListEl}
        oncontextmenu={handleBugListContextMenu}
        class="min-h-0 flex-1 overflow-y-auto px-4 pt-3 {selectedCount > 0 ? 'pb-16' : 'pb-3'}"
      >
        {#if pendingCasePassIds.length > 0}
          <div class="mb-2 space-y-1.5">
            {#each pendingCasePassIds as caseId (caseId)}
              <div
                class="bv-anim-slide-down flex items-center justify-between gap-2 rounded-md border border-h2/35 bg-h2/10 px-3 py-1.5 text-[11.5px] text-text"
                role="status"
              >
                <span>
                  <span class="font-mono text-h2">#{caseId}</span> · all bugs closed
                </span>
                <div class="flex shrink-0 items-center gap-1">
                  <button
                    type="button"
                    onclick={() => void confirmMarkCasePassed(caseId)}
                    title="Mark test case #{caseId} as Passed"
                    aria-label="Mark test case #{caseId} as Passed"
                    class="flex h-6 w-6 items-center justify-center rounded bg-h2 text-bg hover:opacity-90"
                  >
                    <svg
                      class="h-3.5 w-3.5"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      stroke-width="2.2"
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      aria-hidden="true"
                    >
                      <path d="M20 6 9 17l-5-5" />
                    </svg>
                  </button>
                  <button
                    type="button"
                    onclick={() => dismissMarkCasePassed(caseId)}
                    title="Dismiss"
                    aria-label="Dismiss"
                    class="flex h-6 w-6 items-center justify-center rounded border border-border text-muted hover:text-text"
                  >
                    <svg
                      class="h-3 w-3"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      stroke-width="2"
                      stroke-linecap="round"
                      aria-hidden="true"
                    >
                      <path d="M18 6 6 18M6 6l12 12" />
                    </svg>
                  </button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
        {#if visibleBugs.length === 0}
          <p class="py-10 text-center text-[12.5px] text-subtle">
            {hasDateFilter
              ? "No bugs match the current filters."
              : statusFilter === "open"
                ? "No open bugs."
                : statusFilter === "done"
                  ? "No completed bugs yet."
                  : "No bugs logged yet."}
          </p>
        {:else}
          <div class="space-y-1.5 {dragBugId ? 'cursor-grabbing select-none' : ''}">
            {#each visibleBugs as bug, visIdx (bug.id)}
              {@const batchGap = batchGapBefore(visIdx)}
              {@const isSelected = !!selectedIds[bug.id]}
              {@const isDraggingBug = dragBugId === bug.id}
              <div animate:flip={{ duration: dragBugId ? uiStore.flipDuration(140) : 0 }}>
                {#if batchGap && !dragBugId}
                  <div
                    class="flex items-center gap-2.5 px-1 py-2 text-[10px] text-subtle/55 select-none"
                    aria-hidden="true"
                  >
                    <span class="h-px flex-1 bg-border/45"></span>
                    <span class="font-mono whitespace-nowrap tabular-nums">{batchGap}</span>
                    <span class="h-px flex-1 bg-border/45"></span>
                  </div>
                {/if}
                <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
                <article
                  data-bug-id={bug.id}
                  ondragover={(e) => onBugDragOver(e, bug.id)}
                  ondragleave={(e) => onBugDragLeave(e, bug.id)}
                  ondrop={(e) => onBugDrop(e, bug.id)}
                  onmousedown={(e) => handleCardMouseDown(e, bug.id)}
                  onmouseenter={(e) => handleCardMouseEnter(e, bug.id)}
                  class="group rounded-md border px-2.5 py-1.5 transition-colors {completingIds[
                    bug.id
                  ]
                    ? 'bv-completing'
                    : ''} {isDraggingBug
                    ? 'border-dashed border-accent/70 bg-accent/8 opacity-45'
                    : isSelected
                      ? 'border-l-2 border-accent/60 border-l-accent bg-accent/10'
                      : 'border-border/80 bg-sidebar/40 hover:border-border hover:bg-sidebar/80'} {fileDropBugId ===
                  bug.id
                    ? 'ring-2 ring-accent/70'
                    : ''}"
                >
                  <div class="flex items-center gap-2">
                    <!-- Drag handle to reorder (pointer-based, isolated from drag-select) -->
                    <span
                      role="presentation"
                      data-drag-handle
                      title={sortBy === "manual"
                        ? "Drag to reorder"
                        : "Switch sort to Manual to reorder"}
                      onpointerdown={(e) => startBugReorder(e, bug.id)}
                      class="-ml-0.5 flex h-5 w-3.5 shrink-0 items-center justify-center rounded text-subtle transition-opacity {sortBy ===
                      'manual'
                        ? 'cursor-grab opacity-35 group-hover:opacity-100 hover:bg-hover hover:text-text active:cursor-grabbing'
                        : 'cursor-not-allowed opacity-15'}"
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

                    <!-- Single Done/Completed checkbox (click card background or drag across rows to select) -->
                    <input
                      type="checkbox"
                      checked={bug.done}
                      onchange={() => toggle(bug.id)}
                      aria-label="Mark {bug.title} {bug.done ? 'open' : 'completed'}"
                      class="h-3.5 w-3.5 shrink-0 accent-h2"
                    />

                    <div class="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1 pr-2">
                      {#if editingId === bug.id}
                        <textarea
                          bind:this={editInput}
                          bind:value={editValue}
                          rows="2"
                          dir="auto"
                          oninput={autoResizeEditInput}
                          onblur={() => commitEdit(bug.id)}
                          onpaste={(e) => void handleBugEditPaste(bug.id, e)}
                          onkeydown={(e) => {
                            handleFormatShortcut(e, (v) => {
                              editValue = v;
                              queueMicrotask(autoResizeEditInput);
                            });
                            if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
                              e.preventDefault();
                              commitEdit(bug.id);
                            } else if (e.key === "Escape") {
                              e.preventDefault();
                              e.stopPropagation();
                              editingId = null;
                            }
                          }}
                          aria-label="Edit bug title"
                          class="max-h-[220px] min-h-[48px] w-full min-w-[200px] flex-1 resize-none rounded border border-accent bg-bg px-2.5 py-1.5 text-[13px] leading-snug text-text outline-none"
                        ></textarea>
                      {:else}
                        <button
                          type="button"
                          dir="auto"
                          onclick={() => startEdit(bug)}
                          class="min-w-0 text-start text-[13px] leading-snug font-medium {bug.done
                            ? 'text-subtle line-through'
                            : 'text-text'}"
                        >
                          <!-- eslint-disable-next-line svelte/no-at-html-tags -->
                          {@html renderInlineMarkdown(bug.title)}
                        </button>
                        {@const linkedCase = extractCaseRef(bug.title)}
                        {#if linkedCase}
                          <button
                            type="button"
                            onclick={(e) => {
                              e.stopPropagation();
                              void openCaseFromBug(linkedCase.caseId);
                            }}
                            title="Open test case #{linkedCase.caseId}"
                            class="shrink-0 rounded border border-accent/35 bg-accent/10 px-1.5 py-0.5 font-mono text-[10px] font-medium text-accent transition-colors hover:bg-accent/20"
                          >
                            #{linkedCase.caseId}{linkedCase.stepPos !== undefined
                              ? `:S${linkedCase.stepPos}`
                              : ""}
                          </button>
                        {/if}
                      {/if}

                      <!-- Inline click-to-edit Severity badge/picker (zero wasted vertical space) -->
                      {#if editingMeta?.id === bug.id && editingMeta.kind === "severity"}
                        <div
                          data-meta-picker
                          class="flex items-center gap-0.5 rounded border border-border bg-bg p-0.5"
                          role="group"
                          aria-label="Set severity for {bug.title}"
                        >
                          {#each SEVERITIES as s (s)}
                            <button
                              type="button"
                              onclick={() => {
                                setSeverity(bug.id, s);
                                editingMeta = null;
                              }}
                              aria-pressed={bug.severity === s}
                              class="rounded px-1.5 py-0.5 font-mono text-[10px] transition-colors {bug.severity ===
                              s
                                ? severityClass(s)
                                : 'text-subtle hover:bg-hover hover:text-text'}"
                            >
                              {s}
                            </button>
                          {/each}
                        </div>
                      {:else}
                        <button
                          type="button"
                          onclick={() => (editingMeta = { id: bug.id, kind: "severity" })}
                          title="Change severity"
                          aria-label="Severity {bug.severity} for {bug.title}"
                          class="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10.5px] font-medium transition-opacity hover:opacity-85 {severityClass(
                            bug.severity,
                          )}"
                        >
                          {bug.severity}
                        </button>
                      {/if}

                      <!-- Inline click-to-edit Priority badge/picker -->
                      {#if editingMeta?.id === bug.id && editingMeta.kind === "priority"}
                        <div
                          data-meta-picker
                          class="flex items-center gap-0.5 rounded border border-border bg-bg p-0.5"
                          role="group"
                          aria-label="Set priority for {bug.title}"
                        >
                          {#each PRIORITIES as p (p)}
                            <button
                              type="button"
                              onclick={() => {
                                setPriority(bug.id, p);
                                editingMeta = null;
                              }}
                              aria-pressed={bug.priority === p}
                              class="rounded px-1.5 py-0.5 font-mono text-[10px] uppercase transition-colors {bug.priority ===
                              p
                                ? priorityClass(p)
                                : 'text-subtle hover:bg-hover hover:text-text'}"
                            >
                              {p}
                            </button>
                          {/each}
                        </div>
                      {:else}
                        <button
                          type="button"
                          onclick={() => (editingMeta = { id: bug.id, kind: "priority" })}
                          title="Change priority"
                          aria-label="Priority {bug.priority} for {bug.title}"
                          class="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10.5px] font-medium uppercase transition-opacity hover:opacity-85 {priorityClass(
                            bug.priority,
                          )}"
                        >
                          {bug.priority}
                        </button>
                      {/if}
                    </div>

                    {#if shareState[bugShareKey(bug)]?.copied || shareState[bugShareKey(bug)]?.exported}
                      {@const flags = shareState[bugShareKey(bug)]}
                      <div class="flex shrink-0 items-center gap-1">
                        {#if flags?.copied}
                          <span
                            class="inline-flex text-accent/80"
                            title="Copied"
                            aria-label="Copied"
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
                              <rect x="9" y="9" width="13" height="13" rx="2" />
                              <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                            </svg>
                          </span>
                        {/if}
                        {#if flags?.exported}
                          <span
                            class="inline-flex text-h2/90"
                            title="Exported to Markdown"
                            aria-label="Exported to Markdown"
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
                              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                              <path d="m7 10 5 5 5-5M12 15V3" />
                            </svg>
                          </span>
                        {/if}
                      </div>
                    {/if}

                    <div
                      class="hidden shrink-0 items-center gap-2 font-mono text-[10px] text-subtle sm:flex"
                    >
                      <span title="Created {bug.created}">{bug.created}</span>
                      {#if bug.completed}
                        <span class="text-h2" title="Completed {bug.completed}">
                          ✓ {bug.completed}
                        </span>
                      {/if}
                    </div>

                    {#if confirmingDeleteId === bug.id}
                      <div class="flex shrink-0 items-center gap-1">
                        <button
                          type="button"
                          onclick={() => removeBug(bug.id)}
                          class="rounded bg-danger/20 px-1.5 py-0.5 text-[11px] font-medium text-danger hover:bg-danger/30"
                        >
                          Delete
                        </button>
                        <button
                          type="button"
                          onclick={() => (confirmingDeleteId = null)}
                          class="rounded px-1 py-0.5 text-[11px] text-muted hover:bg-border hover:text-text"
                        >
                          Cancel
                        </button>
                      </div>
                    {:else}
                      <div class="flex shrink-0 items-center gap-0.5">
                        <input
                          id="bug-attach-{bug.id}"
                          type="file"
                          accept="image/*"
                          multiple
                          class="sr-only"
                          onchange={(e) => void handleBugFilePick(bug.id, e)}
                        />
                        <button
                          type="button"
                          onclick={(e) => {
                            e.stopPropagation();
                            document.getElementById(`bug-attach-${bug.id}`)?.click();
                          }}
                          onmousedown={(e) => e.stopPropagation()}
                          class="cursor-pointer rounded p-1 text-subtle opacity-50 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-hover hover:text-text hover:opacity-100"
                          title="Attach image (or drag & drop / paste)"
                          aria-label="Attach image to {bug.title}"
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
                            <path
                              d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"
                            />
                          </svg>
                        </button>
                        {#if !extractCaseRef(bug.title)}
                          <button
                            type="button"
                            onclick={(e) => {
                              e.stopPropagation();
                              void createTestCaseFromBug(bug);
                            }}
                            onmousedown={(e) => e.stopPropagation()}
                            class="cursor-pointer rounded p-1 text-subtle opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-hover hover:text-accent"
                            title="Create test case from this bug"
                            aria-label="Create test case from {bug.title}"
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
                              <path d="m9 11 3 3L22 4" />
                              <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
                            </svg>
                          </button>
                        {:else}
                          <span class="h-5.5 w-5.5 shrink-0" aria-hidden="true"></span>
                        {/if}
                        <button
                          type="button"
                          onclick={() => (confirmingDeleteId = bug.id)}
                          class="rounded p-1 text-subtle opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-danger/15 hover:text-danger"
                          title="Delete bug"
                          aria-label="Delete {bug.title}"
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
                            <path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6" />
                          </svg>
                        </button>
                      </div>
                    {/if}
                  </div>
                  {#if bug.attachments && bug.attachments.length > 0}
                    <div class="mt-2 pl-7">
                      <AttachmentChips
                        paths={bug.attachments}
                        onRemove={(p) => removeBugAttachment(bug.id, p)}
                      />
                    </div>
                  {/if}
                </article>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <!-- Floating live-reorder drag preview card -->
      {#if draggedBug && dragPointer}
        {@const scale = uiStore.scale || 1}
        {@const left = Math.max(8, dragPointer.x / scale - dragGrabOffset.x)}
        {@const top = Math.max(8, dragPointer.y / scale - dragGrabOffset.y)}
        <div
          class="pointer-events-none fixed z-50 flex items-center gap-2 rounded-md border border-accent/75 bg-surface px-2.5 py-1.5 shadow-xl ring-1 ring-accent/35"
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
          <span
            dir="auto"
            class="min-w-0 flex-1 truncate text-[12.5px] font-medium text-text {draggedBug.done
              ? 'line-through opacity-70'
              : ''}"
          >
            {draggedBug.title}
          </span>
          <span
            class="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] font-medium uppercase {severityClass(
              draggedBug.severity,
            )}"
          >
            {draggedBug.severity}
          </span>
          <span
            class="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] font-medium uppercase {priorityClass(
              draggedBug.priority,
            )}"
          >
            {draggedBug.priority}
          </span>
        </div>
      {/if}

      <!-- Floating selection toolbar positioned near the mouse (falls back to bottom-center) -->
      {#if selectedCount > 0 && !bulkConfirm}
        <div
          bind:this={selectionBarEl}
          class="bv-anim-menu z-40 flex items-center gap-0.5 rounded-md border border-border bg-surface p-1 whitespace-nowrap shadow-xl {selectionBarPos
            ? 'fixed'
            : 'absolute bottom-3 left-1/2 -translate-x-1/2'}"
          style={selectionBarPos
            ? `left: ${selectionBarPos.left}px; top: ${selectionBarPos.top}px`
            : undefined}
          role="toolbar"
          aria-label="Selected bugs"
        >
          <span
            class="px-2 font-mono text-[11.5px] font-medium whitespace-nowrap text-text tabular-nums"
            title="{selectedCount} selected"
          >
            {selectedCount} selected
          </span>

          <span class="mx-0.5 h-4 w-px bg-border" aria-hidden="true"></span>

          <button
            type="button"
            onclick={selectAllVisible}
            title="Select all visible"
            aria-label="Select all"
            class="flex h-7 w-7 items-center justify-center rounded text-muted transition-colors hover:bg-hover hover:text-text"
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
              <rect x="3" y="3" width="14" height="14" rx="2" />
              <path d="m7 10 2 2 4-4" />
              <path d="M7 21h12a2 2 0 0 0 2-2V7" />
            </svg>
          </button>

          <button
            type="button"
            onclick={() => {
              const items = selectedBugs;
              clearSelection();
              void copyLines(items, "selected");
            }}
            title={copiedLabel === "selected" ? "Copied" : "Copy selected"}
            aria-label={copiedLabel === "selected" ? "Copied" : "Copy selected"}
            class="flex h-7 w-7 items-center justify-center rounded transition-colors hover:bg-hover {copiedLabel ===
            'selected'
              ? 'text-h2'
              : 'text-muted hover:text-text'}"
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
              {#if copiedLabel === "selected"}
                <path d="M20 6 9 17l-5-5" />
              {:else}
                <rect x="9" y="9" width="13" height="13" rx="2" />
                <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
              {/if}
            </svg>
          </button>

          <button
            type="button"
            onclick={() => {
              const items = selectedBugs;
              clearSelection();
              void exportBugsToMarkdown(items, "selected");
            }}
            disabled={exportedState === "saving"}
            title="Export selected to Markdown (.md) with embedded images"
            aria-label="Export selected"
            class="flex h-7 w-7 items-center justify-center rounded transition-colors hover:bg-hover disabled:opacity-40 {exportedState ===
            'saved'
              ? 'text-h2'
              : exportedState === 'error'
                ? 'text-danger'
                : 'text-muted hover:text-text'}"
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
              {#if exportedState === "saved"}
                <path d="M20 6 9 17l-5-5" />
              {:else}
                <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                <path d="m7 10 5 5 5-5M12 15V3" />
              {/if}
            </svg>
          </button>

          <button
            type="button"
            onclick={() => (bulkConfirm = "complete")}
            disabled={selectedOpenCount === 0}
            title="Mark selected completed"
            aria-label="Complete"
            class="flex h-7 w-7 items-center justify-center rounded text-muted transition-colors hover:bg-h2/15 hover:text-h2 disabled:opacity-35"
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
              <circle cx="12" cy="12" r="9" />
              <path d="m9 12 2 2 4-4" />
            </svg>
          </button>

          <button
            type="button"
            onclick={() => (bulkConfirm = "delete")}
            title="Delete selected"
            aria-label="Delete"
            class="flex h-7 w-7 items-center justify-center rounded text-muted transition-colors hover:bg-danger/15 hover:text-danger"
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
              <path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6" />
            </svg>
          </button>

          <span class="mx-0.5 h-4 w-px bg-border" aria-hidden="true"></span>

          <button
            type="button"
            onclick={clearSelection}
            title="Clear selection (Esc)"
            aria-label="Clear"
            class="flex h-7 w-7 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text"
          >
            <svg
              class="h-3.5 w-3.5"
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
      {/if}
    </div>

    {#if uiStore.bugAddPosition === "bottom"}
      {@render composerCard()}
    {/if}
  {/if}
</div>

{#if bulkConfirm}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
    role="dialog"
    aria-modal="true"
    aria-labelledby="bulk-bug-dialog-title"
  >
    <div
      bind:this={bulkDialogEl}
      class="w-full max-w-sm rounded-lg border border-border bg-sidebar p-5 shadow-2xl"
    >
      <h3 id="bulk-bug-dialog-title" class="text-[14px] font-semibold text-text">
        {bulkConfirm === "delete"
          ? `Delete ${selectedCount} selected bug${selectedCount === 1 ? "" : "s"}?`
          : `Complete ${selectedOpenCount} selected bug${selectedOpenCount === 1 ? "" : "s"}?`}
      </h3>
      <p class="mt-1.5 text-[12px] text-muted">
        {bulkConfirm === "delete"
          ? "Selected entries will be permanently removed from this bug file."
          : "All selected open entries will be marked completed with the current timestamp."}
      </p>
      <div class="mt-4 flex justify-end gap-2">
        <button
          bind:this={bulkCancelBtn}
          type="button"
          onclick={() => (bulkConfirm = null)}
          class="h-7 rounded border border-border px-3 text-[12px] text-muted hover:bg-hover hover:text-text"
        >
          Cancel
        </button>
        <button
          type="button"
          onclick={confirmBulkAction}
          class="h-7 rounded px-3 text-[12px] font-medium transition-opacity hover:opacity-90 {bulkConfirm ===
          'delete'
            ? 'bg-danger text-bg'
            : 'bg-h2 text-bg'}"
        >
          {bulkConfirm === "delete" ? "Delete" : "Complete"}
        </button>
      </div>
    </div>
  </div>
{/if}

{#if bugCtxMenu && bugCtxMenuItems.length > 0}
  <ContextMenu
    x={bugCtxMenu.x}
    y={bugCtxMenu.y}
    items={bugCtxMenuItems}
    label={bugCtxMenu.bugId ? "Bug actions" : "Bug tracker actions"}
    onClose={() => (bugCtxMenu = null)}
  />
{/if}
