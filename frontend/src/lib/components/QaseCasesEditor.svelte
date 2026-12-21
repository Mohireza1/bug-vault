<script lang="ts">
  import { onDestroy, onMount, tick, untrack } from "svelte";
  import {
    caseContentFingerprint,
    cloneRunMap,
    countSuiteCases,
    createCase,
    createSuite,
    flattenQaseCases,
    nextCaseId,
    nextSuiteId,
    parseQase,
    priorityBadgeClass,
    runStatusPillClass,
    serializeQase,
    summarizeRun,
    type QaseArchivedRun,
    type QaseCase,
    type QaseDocument,
    type QaseFlatCase,
    type QaseRunMap,
    type QaseRunStatus,
    type QaseStep,
    type QaseSuite,
  } from "../editor/qase";
  import {
    createBug,
    formatTimestamp,
    parseBugFile,
    serializeBugFile,
    toggleBugDone,
    type BugPriority,
    type BugSeverity,
  } from "../editor/bugs";
  import { extractCaseRef } from "../editor/caseLinks";
  import {
    QaseService,
    VaultService,
    call,
    type QaseResultInput,
    type QaseStepResultInput,
    type TestRunRecordDTO,
    type TreeNode,
  } from "../ipc";
  import { PLUGIN_UI_REGISTRY } from "../plugins/registry";
  import { isTestRunnerEnabled, loadRunsState, saveRunsState } from "../plugins/runnerClient";
  import type { NewRunMode } from "./NewRunModal.svelte";
  import {
    cloneTestRun,
    createEmptyRun,
    createRetestRun,
    nextRunNumber,
    scopeCasesForRun,
    type RetestStatus,
    type TestRun,
  } from "../editor/runs";
  import { editorStore } from "../state/editor.svelte";
  import { pluginsStore } from "../state/plugins.svelte";
  import { statsStore } from "../state/stats.svelte";
  import { vaultStore } from "../state/vault.svelte";
  import FilterPopover from "./FilterPopover.svelte";
  import QaseCaseSyncModal from "./QaseCaseSyncModal.svelte";
  import QaseSuiteBlock from "./QaseSuiteBlock.svelte";
  import QaseSyncModal from "./QaseSyncModal.svelte";
  import TextEditor from "./TextEditor.svelte";

  const initial = parseQase(editorStore.draftText);
  const runStorageKey = `bugvault:qase-run:${editorStore.file?.relPath ?? "default"}`;
  const historyStorageKey = `bugvault:qase-run-history:${editorStore.file?.relPath ?? "default"}`;
  const bugLinkStorageKey = `bugvault:qase-bug-link:${editorStore.file?.relPath ?? "default"}`;
  const MAX_ARCHIVED_RUNS = 50;

  function loadBugLink(): string {
    try {
      return localStorage.getItem(bugLinkStorageKey) ?? "";
    } catch {
      return "";
    }
  }

  const fileRelPath = editorStore.file?.relPath ?? "";
  let sidecarDirty = false;
  let sidecarLoaded = false;
  let runMapDirty = false;
  let linkDirty = false;
  let historyDirty = false;
  let cachedHistoryJson = "";
  let sidecarTimer: ReturnType<typeof setTimeout> | null = null;
  let sidecarSaveSeq = 0;

  function serializeRunsForBackend(list: readonly TestRun[]): TestRunRecordDTO[] {
    return list.map((r) => ({
      id: r.id,
      name: r.name,
      createdAt: r.createdAt,
      ...(r.scopeCaseIds && r.scopeCaseIds.length > 0 ? { scopeCaseIds: [...r.scopeCaseIds] } : {}),
      ...(Object.keys(r.results).length > 0 ? { resultsJson: JSON.stringify(r.results) } : {}),
      ...(r.externalRefs && Object.keys(r.externalRefs).length > 0
        ? { externalRefs: { ...r.externalRefs } }
        : {}),
    }));
  }

  function hydrateRunsFromBackend(list: readonly TestRunRecordDTO[] | null | undefined): TestRun[] {
    if (!list || list.length === 0) return [];
    const out: TestRun[] = [];
    for (const dto of list) {
      let results: QaseRunMap = {};
      if (dto.resultsJson && dto.resultsJson !== "{}") {
        try {
          const parsed: unknown = JSON.parse(dto.resultsJson);
          if (typeof parsed === "object" && parsed !== null && !Array.isArray(parsed)) {
            results = parsed as QaseRunMap;
          }
        } catch {
          results = {};
        }
      }
      const externalRefs: Record<string, { runId?: number; url?: string; pushedAt?: string }> = {};
      if (dto.externalRefs) {
        for (const [k, v] of Object.entries(dto.externalRefs)) {
          if (v) externalRefs[k] = v;
        }
      }
      out.push({
        id: dto.id,
        name: dto.name,
        createdAt: dto.createdAt,
        ...(dto.scopeCaseIds && dto.scopeCaseIds.length > 0
          ? { scopeCaseIds: [...dto.scopeCaseIds] }
          : {}),
        results,
        ...(Object.keys(externalRefs).length > 0 ? { externalRefs } : {}),
      });
    }
    return out;
  }

  let runnerLoaded = false;
  let runnerHydrated = false;
  let runnerDirty = false;
  let runnerTimer: ReturnType<typeof setTimeout> | null = null;

  function flushRunnerState(): void {
    if (runnerTimer) {
      clearTimeout(runnerTimer);
      runnerTimer = null;
    }
    if (!runnerDirty || !runnerLoaded || !fileRelPath) return;
    if (!isTestRunnerEnabled()) return;
    runnerDirty = false;
    void saveRunsState(fileRelPath, {
      activeRunId: activeRunId ?? "",
      linkedBugFile: linkedBugFile.trim(),
      runs: serializeRunsForBackend(runs),
    })
      .then((ok) => {
        if (!ok) runnerDirty = true;
      })
      .catch(() => {
        runnerDirty = true;
      });
  }

  function scheduleRunnerSave(): void {
    if (!fileRelPath) return;
    runnerDirty = true;
    if (runnerTimer) clearTimeout(runnerTimer);
    runnerTimer = setTimeout(() => {
      flushRunnerState();
    }, 250);
  }

  function flushSidecar(): void {
    flushRunnerState();
    if (sidecarTimer) {
      clearTimeout(sidecarTimer);
      sidecarTimer = null;
    }
    if (!sidecarDirty || !fileRelPath) return;
    // Wait until initial GetRunState resolves so we never overwrite untouched sidecar fields.
    if (!sidecarLoaded) return;
    sidecarDirty = false;
    const seq = ++sidecarSaveSeq;
    try {
      void call(
        QaseService.SaveRunState(fileRelPath, {
          runMapJson: Object.keys(runMap).length > 0 ? JSON.stringify(runMap) : "",
          linkedBugFile: "",
          historyJson: cachedHistoryJson,
        }),
      ).catch(() => {
        // Restore dirty flag so unmount or the next edit retries the save.
        if (seq === sidecarSaveSeq) {
          sidecarDirty = true;
        }
      });
    } catch {
      if (seq === sidecarSaveSeq) {
        sidecarDirty = true;
      }
    }
  }

  function scheduleSidecarSave(field: "run" | "link" | "history"): void {
    if (!fileRelPath) return;
    if (field === "run") runMapDirty = true;
    else if (field === "link") linkDirty = true;
    else historyDirty = true;
    sidecarDirty = true;
    if (sidecarTimer) clearTimeout(sidecarTimer);
    sidecarTimer = setTimeout(() => {
      flushSidecar();
    }, 250);
  }

  onMount(() => {
    cachedHistoryJson = runHistory.length > 0 ? JSON.stringify(runHistory) : "";
    if (!fileRelPath) {
      sidecarLoaded = true;
      runnerLoaded = true;
      return;
    }
    if (isTestRunnerEnabled()) {
      void loadRunsState(fileRelPath)
        .then((st) => {
          runnerLoaded = true;
          if (!st) return;
          if (!runnerDirty) {
            const hydrated = hydrateRunsFromBackend(st.runs);
            if (hydrated.length > 0) {
              runnerHydrated = true;
              runs = hydrated;
              const nextActiveId =
                st.activeRunId && hydrated.some((r) => r.id === st.activeRunId)
                  ? st.activeRunId
                  : hydrated[0]!.id;
              activeRunId = nextActiveId;
              const active = hydrated.find((r) => r.id === nextActiveId);
              if (active) {
                runMap = active.results;
              }
            } else {
              runs = runs.map((r, i) => (i === 0 ? { ...r, results: runMap } : r));
            }
            if (st.linkedBugFile && !linkDirty) {
              linkedBugFile = st.linkedBugFile;
            }
          } else {
            flushRunnerState();
          }
        })
        .catch(() => {
          runnerLoaded = true;
        });
    } else {
      runnerLoaded = true;
    }
    try {
      void call(QaseService.GetRunState(fileRelPath))
        .then((entry) => {
          sidecarLoaded = true;
          let needsMigration = false;

          const hasSidecarRun = !!entry.runMapJson && entry.runMapJson !== "{}";
          const hasSidecarLink = !!entry.linkedBugFile;
          const hasSidecarHistory = !!entry.historyJson && entry.historyJson !== "[]";

          if (!runMapDirty && !runnerHydrated) {
            if (hasSidecarRun && entry.runMapJson) {
              try {
                const parsed: unknown = JSON.parse(entry.runMapJson);
                if (typeof parsed === "object" && parsed !== null) {
                  runMap = parsed as QaseRunMap;
                  runs = runs.map((r) => (r.id === activeRunId ? { ...r, results: runMap } : r));
                  try {
                    localStorage.setItem(runStorageKey, entry.runMapJson);
                  } catch {
                    // Ignore storage quota errors.
                  }
                }
              } catch {
                // Keep localStorage copy if sidecar JSON is invalid.
              }
            } else if (Object.keys(runMap).length > 0) {
              needsMigration = true;
            }
          }

          if (!linkDirty && !runnerHydrated) {
            if (hasSidecarLink && entry.linkedBugFile) {
              linkedBugFile = entry.linkedBugFile;
              scheduleRunnerSave();
            } else if (linkedBugFile.trim() !== "") {
              scheduleRunnerSave();
            }
          }

          if (!historyDirty) {
            if (hasSidecarHistory && entry.historyJson) {
              try {
                const parsed: unknown = JSON.parse(entry.historyJson);
                if (Array.isArray(parsed)) {
                  runHistory = parsed as QaseArchivedRun[];
                  cachedHistoryJson = entry.historyJson;
                  try {
                    localStorage.setItem(historyStorageKey, entry.historyJson);
                  } catch {
                    // Ignore storage quota errors.
                  }
                }
              } catch {
                // Keep localStorage copy if sidecar JSON is invalid.
              }
            } else if (runHistory.length > 0) {
              needsMigration = true;
            }
          }

          if (needsMigration || sidecarDirty) {
            sidecarDirty = true;
            flushSidecar();
          }
        })
        .catch(() => {
          // Backend unavailable (browser preview / tests); allow local-only session.
          sidecarLoaded = true;
        });
    } catch {
      sidecarLoaded = true;
    }
    return () => {
      flushSidecar();
    };
  });

  function saveBugLink(path: string): void {
    linkDirty = true;
    linkedBugFile = path;
    try {
      localStorage.removeItem(bugLinkStorageKey);
    } catch {
      // Storage may be unavailable.
    }
    scheduleRunnerSave();
  }

  function collectBugFiles(nodes: TreeNode[], out: string[] = []): string[] {
    for (const n of nodes) {
      if (n.isDir && n.children) {
        collectBugFiles(n.children, out);
      } else if (!n.isDir && n.name.toLowerCase().endsWith(".bugs.md")) {
        out.push(n.relPath);
      }
    }
    return out;
  }

  function mapQaseSeverity(s: string): BugSeverity {
    switch (s.toLowerCase()) {
      case "blocker":
      case "critical":
        return "critical";
      case "major":
      case "high":
        return "high";
      case "minor":
      case "normal":
      case "medium":
        return "medium";
      default:
        return "low";
    }
  }

  function mapQasePriority(p: string): BugPriority {
    switch (p.toLowerCase()) {
      case "high":
        return "p1";
      case "medium":
        return "p2";
      default:
        return "p3";
    }
  }

  let bugWriteQueue: Promise<void> = Promise.resolve();

  let lastRunnerSyncVersion = editorStore.runnerSyncVersion;

  $effect(() => {
    const version = editorStore.runnerSyncVersion;
    if (version === lastRunnerSyncVersion) return;
    lastRunnerSyncVersion = version;
    if (!fileRelPath || !isTestRunnerEnabled() || runnerDirty) return;
    void loadRunsState(fileRelPath)
      .then((st) => {
        if (!st || runnerDirty) return;
        const hydrated = hydrateRunsFromBackend(st.runs);
        if (hydrated.length === 0) return;
        runs = hydrated;
        const nextActiveId =
          st.activeRunId && hydrated.some((r) => r.id === st.activeRunId)
            ? st.activeRunId
            : hydrated[0]!.id;
        activeRunId = nextActiveId;
        const active = hydrated.find((r) => r.id === nextActiveId);
        if (active) runMap = active.results;
      })
      .catch(() => {
        // Ignore refresh failures in browser preview / tests.
      });
  });

  let pendingBugClose = $state<{ caseId: number; count: number; bugPath: string } | null>(null);

  async function promptCloseBugsForCase(caseId: number): Promise<void> {
    const bugPath = effectiveLinkedBugFile;
    if (!bugPath) return;
    try {
      const openTab = editorStore.tabs.find((t) => t.relPath === bugPath);
      if (openTab?.dirty) return;
      const raw = openTab ? openTab.draftText : await call(VaultService.ReadRawText(bugPath));
      const parsed = parseBugFile(raw);
      const openCount = parsed.bugs.filter(
        (b) => !b.done && extractCaseRef(b.title)?.caseId === caseId,
      ).length;
      if (openCount > 0) {
        pendingBugClose = { caseId, count: openCount, bugPath };
      }
    } catch {
      // Non-fatal: keep runner flow smooth if linked bug file cannot be read.
    }
  }

  async function confirmCloseBugsForCase(): Promise<void> {
    const pending = pendingBugClose;
    pendingBugClose = null;
    if (!pending) return;
    await closeBugsForCase(pending.caseId);
  }

  function closeBugsForCase(caseId: number): Promise<void> {
    const bugPath = effectiveLinkedBugFile;
    if (!bugPath) return Promise.resolve();
    const run = async (): Promise<void> => {
      try {
        const openTab = editorStore.tabs.find((t) => t.relPath === bugPath);
        if (openTab?.dirty) return;
        const raw = openTab ? openTab.draftText : await call(VaultService.ReadRawText(bugPath));
        const parsed = parseBugFile(raw);
        let changed = false;
        const now = formatTimestamp();
        const nextBugs = parsed.bugs.map((b) => {
          if (b.done) return b;
          const ref = extractCaseRef(b.title);
          if (ref?.caseId !== caseId) return b;
          changed = true;
          const toggled = toggleBugDone(b);
          return toggled.completed ? toggled : { ...toggled, completed: now };
        });
        if (!changed) return;
        const serialized = serializeBugFile(parsed.headerLines, nextBugs, parsed.trailingLines);
        await call(VaultService.WriteFile(bugPath, serialized));
        const latestTab = editorStore.tabs.find((t) => t.relPath === bugPath);
        if (latestTab && !latestTab.dirty) {
          editorStore.setLoadedText(bugPath, serialized);
        }
      } catch {
        // Non-fatal: keep runner flow smooth if linked bug file cannot be updated.
      }
    };
    bugWriteQueue = bugWriteQueue.then(run, run);
    return bugWriteQueue;
  }

  $effect(() => {
    const jump = editorStore.pendingCaseJump;
    if (!jump || jump.relPath !== fileRelPath) return;
    editorStore.pendingCaseJump = null;
    priorityFilter = "all";
    statusFilter = "all";
    query = "";
    const inActiveScope =
      !activeRun?.scopeCaseIds ||
      activeRun.scopeCaseIds.length === 0 ||
      activeRun.scopeCaseIds.includes(jump.caseId);
    if (runnerEnabled && inActiveScope) {
      mode = "preview";
      runnerCaseId = jump.caseId;
    } else {
      mode = "rich";
      expandedCases[jump.caseId] = true;
    }
  });

  async function logBugEntry(
    bugKey: string,
    title: string,
    qaseSeverity: string,
    qasePriority: string,
    attachments?: string[],
  ): Promise<{ ok: boolean; error?: string }> {
    const target = effectiveLinkedBugFile.trim();
    if (!target) return { ok: false, error: "No bug file linked." };
    const cleanTitle = title.replace(/\s*\n+\s*/g, " ").trim();
    if (!cleanTitle) return { ok: false, error: "Actual behavior note is empty." };

    let result: { ok: boolean; error?: string } = { ok: false, error: "Could not log bug." };
    const run = async (): Promise<void> => {
      const openTab = editorStore.tabs.find((t) => t.relPath === target);
      if (openTab?.dirty) {
        result = {
          ok: false,
          error: "Save the linked bug file before syncing this bug.",
        };
        return;
      }
      try {
        const fc = await call(VaultService.ReadFile(target));
        const parsed = parseBugFile(fc.text);
        const matchPrefix = `${bugKey} `;
        const existingIdx = parsed.bugs.findIndex(
          (b) => b.title === bugKey || b.title.startsWith(matchPrefix),
        );

        let nextBugs = parsed.bugs;
        if (existingIdx !== -1) {
          // Update the existing entry in place while preserving manual triage edits
          // (created timestamp, severity, priority, done state, completed, extras).
          const existing = parsed.bugs[existingIdx]!;
          const mergedAtts = [...(existing.attachments ?? [])];
          for (const a of attachments ?? []) {
            if (!mergedAtts.includes(a)) mergedAtts.push(a);
          }
          nextBugs = parsed.bugs.map((b, i) =>
            i === existingIdx
              ? {
                  ...existing,
                  title: cleanTitle,
                  ...(mergedAtts.length > 0 ? { attachments: mergedAtts } : {}),
                }
              : b,
          );
        } else {
          nextBugs = [
            createBug(
              cleanTitle,
              mapQaseSeverity(qaseSeverity),
              mapQasePriority(qasePriority),
              new Date(),
              attachments,
            ),
            ...parsed.bugs,
          ];
        }

        const nextText = serializeBugFile(parsed.headerLines, nextBugs, parsed.trailingLines);
        if (nextText !== fc.text) {
          await call(VaultService.WriteFile(target, nextText));
          const latestTab = editorStore.tabs.find((t) => t.relPath === target);
          if (latestTab && !latestTab.dirty) {
            editorStore.setLoadedText(target, nextText);
          }
        }
        result = { ok: true };
      } catch (e) {
        result = { ok: false, error: e instanceof Error ? e.message : String(e) };
      }
    };

    const next = bugWriteQueue.then(run, run);
    bugWriteQueue = next;
    await next;
    return result;
  }
  let lastExternalVersion = editorStore.externalVersion;

  $effect(() => {
    const version = editorStore.externalVersion;
    if (version === lastExternalVersion) return;
    lastExternalVersion = version;
    const parsed = parseQase(editorStore.draftText);
    doc = parsed.doc;
    parseError = parsed.error;
    if (parsed.doc) {
      const validIds: Record<number, true> = Object.create(null);
      for (const item of flattenQaseCases(parsed.doc.suites)) {
        validIds[item.tc.id] = true;
      }
      untrack(() => {
        let changed = false;
        const nextRun: QaseRunMap = {};
        for (const [k, v] of Object.entries(runMap)) {
          const id = Number(k);
          if (validIds[id]) {
            nextRun[id] = v;
          } else {
            changed = true;
          }
        }
        if (changed) {
          runMap = nextRun;
          saveRunMap(nextRun);
          runs = runs.map((r) => {
            const nextRes: QaseRunMap = {};
            for (const [k, v] of Object.entries(r.results)) {
              if (validIds[Number(k)]) nextRes[Number(k)] = v;
            }
            const nextScope = r.scopeCaseIds?.filter((id) => !!validIds[id]);
            return {
              ...r,
              results: r.id === activeRunId ? nextRun : nextRes,
              ...(nextScope && nextScope.length > 0
                ? { scopeCaseIds: nextScope }
                : { scopeCaseIds: undefined }),
            };
          });
          scheduleRunnerSave();
        }
      });
    }
  });

  function loadRunMap(): QaseRunMap {
    try {
      const raw = localStorage.getItem(runStorageKey);
      if (!raw) return {};
      const parsed: unknown = JSON.parse(raw);
      return typeof parsed === "object" && parsed !== null ? (parsed as QaseRunMap) : {};
    } catch {
      return {};
    }
  }

  function saveRunMap(map: QaseRunMap): void {
    try {
      localStorage.setItem(runStorageKey, JSON.stringify(map));
    } catch {
      // Storage may be unavailable or full.
    }
    scheduleSidecarSave("run");
  }

  function loadRunHistory(): QaseArchivedRun[] {
    try {
      const raw = localStorage.getItem(historyStorageKey);
      if (!raw) return [];
      const parsed: unknown = JSON.parse(raw);
      return Array.isArray(parsed) ? (parsed as QaseArchivedRun[]) : [];
    } catch {
      return [];
    }
  }

  function saveRunHistory(list: QaseArchivedRun[]): void {
    const json = list.length > 0 ? JSON.stringify(list) : "";
    cachedHistoryJson = json;
    try {
      if (json) localStorage.setItem(historyStorageKey, json);
      else localStorage.removeItem(historyStorageKey);
    } catch {
      // Storage may be unavailable or full; sidecar remains authoritative.
    }
    scheduleSidecarSave("history");
  }

  let mode = $state<"rich" | "preview" | "source">(
    pluginsStore.isEnabled("test-runner") ? "preview" : "rich",
  );
  let doc = $state<QaseDocument | null>(initial.doc);
  let parseError = $state<string | null>(initial.error);
  let query = $state("");
  let priorityFilter = $state<string>("all");
  let statusFilter = $state<QaseRunStatus | "all">("all");
  let expandedCases = $state<Record<number, boolean>>({});
  let runMap = $state<QaseRunMap>(loadRunMap());
  let runHistory = $state<QaseArchivedRun[]>(loadRunHistory());
  let runs = $state<TestRun[]>([
    {
      ...createEmptyRun("Run #1", "initial-run"),
      results: loadRunMap(),
    },
  ]);
  let activeRunId = $state<string | null>("initial-run");
  let newRunModalOpen = $state(false);
  const runnerEnabled = $derived(pluginsStore.isEnabled("test-runner"));
  const RunnerView = $derived(
    runnerEnabled ? (PLUGIN_UI_REGISTRY["test-runner"]?.runnerView ?? null) : null,
  );
  const RunnerNewRunModal = $derived(
    runnerEnabled ? (PLUGIN_UI_REGISTRY["test-runner"]?.newRunModal ?? null) : null,
  );
  const activeRun = $derived(activeRunId ? (runs.find((r) => r.id === activeRunId) ?? null) : null);
  const activeRunPushed = $derived(!!activeRun?.externalRefs?.qase?.pushedAt);

  $effect(() => {
    if (!runnerEnabled && mode === "preview") {
      runnerCaseId = null;
      mode = "rich";
    }
  });
  let linkedBugFile = $state(loadBugLink());
  let runnerCaseId = $state<number | null>(null);

  const availableBugFiles = $derived(collectBugFiles(vaultStore.tree));
  const effectiveLinkedBugFile = $derived(
    availableBugFiles.includes(linkedBugFile) ? linkedBugFile : "",
  );
  let syncModal = $state<"pull" | "push" | null>(null);
  let diffSyncOpen = $state(false);
  let qaseMenuOpen = $state(false);
  let qaseMenuEl = $state<HTMLDivElement | null>(null);
  let copied = $state(false);
  let copiedTimer: ReturnType<typeof setTimeout> | null = null;

  const pushResults = $derived.by<QaseResultInput[]>(() => {
    const out: QaseResultInput[] = [];
    for (const item of scopeCasesForRun(flatCases, activeRun)) {
      const state = runMap[item.tc.id];
      if (!state || state.status === "untested") continue;
      const steps: QaseStepResultInput[] = [];
      (item.tc.steps ?? []).forEach((st, idx) => {
        const status = state.steps[idx];
        const comment = state.stepNotes?.[idx]?.trim() ?? "";
        const stepAtts = state.stepAttachments?.[idx] ?? [];
        if (status && status !== "untested") {
          const entry: QaseStepResultInput = {
            position: st.position > 0 ? st.position : idx + 1,
            status,
          };
          if (comment) {
            entry.comment = comment;
          }
          if (stepAtts.length > 0) {
            entry.attachments = [...stepAtts];
          }
          steps.push(entry);
        }
      });
      const result: QaseResultInput = {
        case_id: item.tc.id,
        status: state.status,
        comment: state.note ?? "",
        steps,
      };
      if (state.attachments && state.attachments.length > 0) {
        result.attachments = [...state.attachments];
      }
      out.push(result);
    }
    return out;
  });

  function handlePulled(text: string): void {
    const prevFingerprints: Record<number, string> = Object.create(null);
    if (doc) {
      for (const item of flattenQaseCases(doc.suites)) {
        prevFingerprints[item.tc.id] = caseContentFingerprint(item.tc);
      }
    }
    const relPath = editorStore.file?.relPath;
    if (relPath) {
      editorStore.setLoadedText(relPath, text);
    } else {
      editorStore.draftText = text;
    }
    const parsed = parseQase(text);
    const prevDoc = doc;
    doc = parsed.doc;
    parseError = parsed.error;
    // Prune deleted case IDs and reset cases whose testable content changed on pull.
    if (parsed.doc) {
      const nextFingerprints: Record<number, string> = Object.create(null);
      for (const item of flattenQaseCases(parsed.doc.suites)) {
        nextFingerprints[item.tc.id] = caseContentFingerprint(item.tc);
      }
      const pruned: QaseRunMap = {};
      let changed = false;
      let anyExecutedReset = false;
      for (const [key, val] of Object.entries(runMap)) {
        const id = Number(key);
        const nextFp = nextFingerprints[id];
        if (nextFp === undefined) {
          changed = true;
          continue;
        }
        const prevFp = prevFingerprints[id];
        if (prevFp !== undefined && prevFp !== nextFp) {
          changed = true;
          if (val.status !== "untested") anyExecutedReset = true;
          continue;
        }
        pruned[id] = val;
      }
      if (changed) {
        if (anyExecutedReset && prevDoc) {
          // Archive the pre-reset results against the previous document structure.
          const curDoc = doc;
          doc = prevDoc;
          archiveCurrentRun("retest");
          doc = curDoc;
        }
        runMap = pruned;
        saveRunMap(pruned);
        runs = runs.map((r) => {
          const nextRes: QaseRunMap = {};
          for (const [k, v] of Object.entries(r.results)) {
            if (nextFingerprints[Number(k)] !== undefined) nextRes[Number(k)] = v;
          }
          const nextScope = r.scopeCaseIds?.filter((id) => nextFingerprints[id] !== undefined);
          return {
            ...r,
            results: r.id === activeRunId ? pruned : nextRes,
            ...(nextScope && nextScope.length > 0
              ? { scopeCaseIds: nextScope }
              : { scopeCaseIds: undefined }),
          };
        });
        scheduleRunnerSave();
      }
    }
    runnerCaseId = null;
    statusFilter = "all";
    if (mode === "source") mode = "rich";
  }

  $effect(() => {
    if ((syncModal || diffSyncOpen || qaseMenuOpen) && !pluginsStore.isEnabled("qase")) {
      syncModal = null;
      diffSyncOpen = false;
      qaseMenuOpen = false;
    }
  });

  $effect(() => {
    if (!qaseMenuOpen) return;
    function onPointerDown(e: MouseEvent): void {
      if (qaseMenuEl && !qaseMenuEl.contains(e.target as Node)) {
        qaseMenuOpen = false;
      }
    }
    function onKeyDown(e: KeyboardEvent): void {
      if (e.key === "Escape") {
        qaseMenuOpen = false;
      }
    }
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  });

  // Non-serialized stable identity per step object (auto-GC'd when removed).
  let nextStepKey = 0;
  const stepKeyMap = new WeakMap<QaseStep, number>();
  function stepKey(step: QaseStep): number {
    let key = stepKeyMap.get(step);
    if (key === undefined) {
      key = ++nextStepKey;
      stepKeyMap.set(step, key);
    }
    return key;
  }

  onDestroy(() => {
    if (copiedTimer) clearTimeout(copiedTimer);
  });

  const flatCases = $derived(doc ? flattenQaseCases(doc.suites) : []);
  const runSummary = $derived(summarizeRun(flatCases, runMap));
  const totalCases = $derived.by(() => {
    if (!doc) return 0;
    return doc.suites.reduce((sum, s) => sum + countSuiteCases(s), 0);
  });

  function commit(): void {
    if (!doc) return;
    editorStore.updateText(serializeQase(doc));
  }

  function switchMode(next: "rich" | "preview" | "source"): void {
    if (next === mode) return;
    if (next === "source") {
      if (doc) {
        editorStore.updateText(serializeQase(doc));
      }
      runnerCaseId = null;
      mode = "source";
      return;
    }
    if (mode === "source") {
      const parsed = parseQase(editorStore.draftText);
      doc = parsed.doc;
      parseError = parsed.error;
    }
    if (next !== "preview") {
      runnerCaseId = null;
    }
    mode = next;
  }

  function syncActiveRunResults(next: QaseRunMap): void {
    if (!activeRunId) return;
    runs = runs.map((r) => {
      if (r.id !== activeRunId) return r;
      let nextRefs = r.externalRefs;
      // Clear stale Qase pushedAt once results are modified after pushing.
      if (nextRefs?.qase?.pushedAt) {
        const { pushedAt: _dropped, ...rest } = nextRefs.qase;
        void _dropped;
        nextRefs = { ...nextRefs, qase: rest };
      }
      return {
        ...r,
        results: next,
        ...(nextRefs ? { externalRefs: nextRefs } : {}),
      };
    });
    scheduleRunnerSave();
  }

  function updateRun(next: QaseRunMap): void {
    const prevSummary = summarizeRun(flatCases, runMap);
    const nextSummary = summarizeRun(flatCases, next);
    runMap = next;
    saveRunMap(next);
    syncActiveRunResults(next);
    if (nextSummary.executed > prevSummary.executed) {
      void statsStore.record("case_executed");
    }
    if (
      flatCases.length > 0 &&
      nextSummary.passed === flatCases.length &&
      prevSummary.passed < flatCases.length
    ) {
      void statsStore.record("clean_sweep");
    }
  }

  function selectRun(id: string): void {
    const target = runs.find((r) => r.id === id);
    if (!target) return;
    activeRunId = target.id;
    runMap = target.results;
    runnerCaseId = null;
    statusFilter = "all";
    scheduleRunnerSave();
  }

  function createIsolatedRun(opts: {
    mode: NewRunMode;
    name: string;
    statuses: RetestStatus[];
    scopeCaseIds?: number[];
  }): void {
    const source = activeRun ?? runs[0];
    let created: TestRun;
    if (opts.mode === "retest" && source) {
      created = createRetestRun(opts.name, source, opts.statuses, flatCases);
    } else if (opts.mode === "clone" && source) {
      created = cloneTestRun(opts.name, source);
    } else {
      created = createEmptyRun(opts.name, undefined, opts.scopeCaseIds);
    }
    runs = [created, ...runs];
    activeRunId = created.id;
    runMap = created.results;
    runnerCaseId = null;
    statusFilter = "all";
    priorityFilter = "all";
    query = "";
    newRunModalOpen = false;
    scheduleRunnerSave();
  }

  function deleteRun(id: string): void {
    if (runs.length <= 1) return;
    const next = runs.filter((r) => r.id !== id);
    runs = next;
    if (activeRunId === id) {
      activeRunId = next[0]!.id;
      runMap = next[0]!.results;
      runnerCaseId = null;
      statusFilter = "all";
    }
    scheduleRunnerSave();
  }

  function handleQasePushed(runId: number, pushedAt: string): void {
    if (!activeRunId) return;
    runs = runs.map((r) =>
      r.id === activeRunId
        ? {
            ...r,
            externalRefs: {
              ...(r.externalRefs ?? {}),
              qase: { runId, pushedAt },
            },
          }
        : r,
    );
    scheduleRunnerSave();
  }

  function nextArchiveNumber(): number {
    let maxNum = 0;
    for (const run of runHistory) {
      const match = /#(\d+)/.exec(run.label);
      if (match) {
        const n = Number(match[1]);
        if (Number.isFinite(n) && n > maxNum) maxNum = n;
      }
    }
    return Math.max(maxNum, runHistory.length) + 1;
  }

  function archiveCurrentRun(kind: "full" | "retest"): void {
    const summary = summarizeRun(flatCases, runMap);
    if (summary.executed === 0) return;
    const validIds = new Set(flatCases.map((c) => c.tc.id));
    const pruned: QaseRunMap = {};
    for (const [key, val] of Object.entries(runMap)) {
      const id = Number(key);
      if (validIds.has(id)) pruned[id] = val;
    }
    const nextNum = nextArchiveNumber();
    const entry: QaseArchivedRun = {
      id: `${Date.now()}-${nextNum}`,
      label: kind === "retest" ? `Pass #${nextNum} (before retest)` : `Run #${nextNum}`,
      createdAt: new Date().toISOString(),
      kind,
      summary,
      results: cloneRunMap(pruned),
    };
    const nextHistory = [entry, ...runHistory].slice(0, MAX_ARCHIVED_RUNS);
    runHistory = nextHistory;
    saveRunHistory(nextHistory);
  }

  function resetRun(): void {
    archiveCurrentRun("full");
    runMap = {};
    statusFilter = "all";
    saveRunMap({});
    syncActiveRunResults({});
  }

  function rerunFailed(): void {
    const targets = flatCases.filter((item) => {
      const st = runMap[item.tc.id]?.status ?? "untested";
      return st === "failed" || st === "blocked" || st === "invalid";
    });
    if (targets.length === 0) return;
    archiveCurrentRun("retest");
    const validIds = new Set(flatCases.map((c) => c.tc.id));
    const targetIds = new Set(targets.map((t) => t.tc.id));
    const next: QaseRunMap = {};
    for (const [key, val] of Object.entries(runMap)) {
      const id = Number(key);
      if (validIds.has(id) && !targetIds.has(id)) {
        next[id] = val;
      }
    }
    runMap = next;
    saveRunMap(next);
    syncActiveRunResults(next);
    // Retest is global (matches the Rerun failed count), so clear filters that would hide targets.
    priorityFilter = "all";
    query = "";
    statusFilter = "untested";
    runnerCaseId = targets[0]!.tc.id;
  }

  async function editCaseFromPreview(caseId: number): Promise<void> {
    expandedCases[caseId] = true;
    runnerCaseId = null;
    mode = "rich";
    await tick();
    document.getElementById(`case-title-${caseId}`)?.focus();
  }

  const hasActiveFilter = $derived(
    priorityFilter !== "all" ||
      query.trim() !== "" ||
      (mode === "preview" && statusFilter !== "all"),
  );
  const filteredCaseCount = $derived(
    hasActiveFilter ? flatCases.filter((item) => matchesCase(item.tc)).length : totalCases,
  );

  function matchesFlatCase(item: QaseFlatCase): boolean {
    return matchesCase(item.tc);
  }

  function matchesScopeFlatCase(item: QaseFlatCase): boolean {
    return matchesBaseCase(item.tc);
  }

  function isCaseExpanded(id: number): boolean {
    return !!expandedCases[id];
  }

  function toggleCase(id: number): void {
    expandedCases[id] = !expandedCases[id];
  }

  function matchesBaseCase(tc: QaseCase): boolean {
    if (mode === "preview" && activeRun?.scopeCaseIds && activeRun.scopeCaseIds.length > 0) {
      if (!activeRun.scopeCaseIds.includes(tc.id)) return false;
    }
    if (priorityFilter !== "all" && tc.priority !== priorityFilter) {
      return false;
    }
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return (
      tc.title.toLowerCase().includes(q) ||
      String(tc.id).includes(q) ||
      (tc.preconditions ?? "").toLowerCase().includes(q) ||
      (tc.description ?? "").toLowerCase().includes(q) ||
      (tc.tags ?? []).some((t) => t.toLowerCase().includes(q))
    );
  }

  function matchesCase(tc: QaseCase): boolean {
    if (!matchesBaseCase(tc)) return false;
    if (mode === "preview" && statusFilter !== "all") {
      const st = runMap[tc.id]?.status ?? "untested";
      if (st !== statusFilter) return false;
    }
    return true;
  }

  function addSuite(): void {
    if (!doc) {
      doc = { suites: [] };
      parseError = null;
    }
    const id = nextSuiteId(doc.suites);
    doc.suites = [...doc.suites, createSuite(id)];
    commit();
  }

  function addSubSuite(parent: QaseSuite): void {
    if (!doc) return;
    const id = nextSuiteId(doc.suites);
    parent.suites = [...(parent.suites ?? []), createSuite(id, "New Sub-Suite")];
    commit();
  }

  function removeSuiteRecursive(list: QaseSuite[], targetId: number): QaseSuite[] {
    return list
      .filter((s) => s.id !== targetId)
      .map((s) => {
        if (!s.suites || s.suites.length === 0) return s;
        const nextChildren = removeSuiteRecursive(s.suites, targetId);
        if (nextChildren.length !== s.suites.length) {
          s.suites = nextChildren;
        }
        return s;
      });
  }

  function removeSuite(suiteId: number): void {
    if (!doc) return;
    doc.suites = removeSuiteRecursive(doc.suites, suiteId);
    commit();
  }

  function addCase(suite: QaseSuite): void {
    if (!doc) return;
    const id = nextCaseId(doc.suites);
    suite.cases = [...(suite.cases ?? []), createCase(id)];
    expandedCases[id] = true;
    commit();
    queueMicrotask(() => {
      document.getElementById(`case-title-${id}`)?.focus();
    });
  }

  async function copyJson(): Promise<void> {
    const text = doc ? serializeQase(doc) : editorStore.draftText;
    try {
      await navigator.clipboard.writeText(text);
      copied = true;
      if (copiedTimer) clearTimeout(copiedTimer);
      copiedTimer = setTimeout(() => {
        copied = false;
      }, 1500);
    } catch {
      // Clipboard may be unavailable.
    }
  }
</script>

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  <!-- Compact iconized toolbar -->
  <div
    class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-sidebar/60 px-4 py-1.5"
  >
    <div class="flex flex-wrap items-center gap-2">
      <span
        class="inline-flex items-center gap-1.5 rounded border border-border bg-surface px-2 py-0.5 text-[11px] font-medium text-h1 tabular-nums"
      >
        <svg
          class="h-3 w-3 shrink-0"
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
        Qase · {hasActiveFilter ? `${filteredCaseCount}/${totalCases}` : totalCases}
      </span>
      {#if mode !== "source"}
        <div class="relative flex items-center">
          <svg
            class="pointer-events-none absolute left-2 h-3 w-3 text-subtle"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <circle cx="11" cy="11" r="8" />
            <path d="m21 21-4.3-4.3" />
          </svg>
          <input
            bind:value={query}
            dir="auto"
            placeholder="Filter…"
            aria-label="Filter test cases"
            class="h-6 w-36 rounded border border-border bg-bg pr-2 pl-6 text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
          />
        </div>
        <FilterPopover
          activeCount={(priorityFilter !== "all" ? 1 : 0) +
            (mode === "preview" && statusFilter !== "all" ? 1 : 0)}
          onReset={() => {
            priorityFilter = "all";
            statusFilter = "all";
          }}
        >
          <div class="space-y-3">
            <div>
              <span class="mb-1.5 block text-[11px] font-medium text-subtle">Priority</span>
              <div
                class="grid grid-cols-4 gap-1 rounded-md border border-border bg-bg p-0.5 text-[11px]"
                role="group"
                aria-label="Filter by priority"
              >
                {#each ["all", "high", "medium", "low"] as p (p)}
                  <button
                    type="button"
                    onclick={() => (priorityFilter = p)}
                    aria-pressed={priorityFilter === p}
                    class="rounded-sm px-1.5 py-1 capitalize transition-colors {priorityFilter === p
                      ? p === 'all'
                        ? 'bg-surface text-text'
                        : priorityBadgeClass(p)
                      : 'text-subtle hover:text-text'}"
                  >
                    {p}
                  </button>
                {/each}
              </div>
            </div>
            {#if mode === "preview"}
              <div>
                <span class="mb-1.5 block text-[11px] font-medium text-subtle">Run status</span>
                <div
                  class="grid grid-cols-3 gap-1 rounded-md border border-border bg-bg p-0.5 text-[11px]"
                  role="group"
                  aria-label="Filter by run status"
                >
                  {#each ["all", "untested", "failed", "blocked", "passed", "skipped", "invalid"] as s (s)}
                    <button
                      type="button"
                      onclick={() => (statusFilter = s as QaseRunStatus | "all")}
                      aria-pressed={statusFilter === s}
                      class="rounded-sm px-1.5 py-1 capitalize transition-colors {statusFilter === s
                        ? s === 'all'
                          ? 'bg-surface text-text'
                          : runStatusPillClass(s as QaseRunStatus)
                        : 'text-subtle hover:text-text'}"
                    >
                      {s}
                    </button>
                  {/each}
                </div>
              </div>
            {/if}
          </div>
        </FilterPopover>

        {#if availableBugFiles.length > 0}
          <label
            class="inline-flex h-7 items-center gap-1.5 rounded-md border border-border bg-bg px-2 text-[11px] text-subtle"
            title="Optional: link a .bugs.md file to log failures from the runner"
          >
            <svg
              class="h-3 w-3 shrink-0 text-danger/80"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.75"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="m8 2 1.88 1.88M14.12 3.88 16 2" />
              <path d="M9 7.13v-1a3.003 3.003 0 1 1 6 0v1" />
              <path
                d="M12 20c-3.3 0-6-2.7-6-6v-3a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v3c0 3.3-2.7 6-6 6"
              />
            </svg>
            <select
              value={effectiveLinkedBugFile}
              onchange={(e) => saveBugLink((e.currentTarget as HTMLSelectElement).value)}
              aria-label="Linked bug file"
              class="max-w-[140px] bg-transparent text-[11px] text-text focus:outline-none"
            >
              <option value="" class="bg-sidebar text-subtle">No bug file</option>
              {#each availableBugFiles as bf (bf)}
                <option value={bf} class="bg-sidebar text-text">{bf}</option>
              {/each}
            </select>
          </label>
        {/if}
      {/if}
    </div>

    <div class="flex shrink-0 items-center gap-1.5">
      {#if pluginsStore.isEnabled("qase")}
        <div class="relative" bind:this={qaseMenuEl}>
          <button
            type="button"
            onclick={() => (qaseMenuOpen = !qaseMenuOpen)}
            aria-expanded={qaseMenuOpen}
            aria-haspopup="menu"
            class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11.5px] text-accent hover:bg-hover"
            title="Qase sync actions"
          >
            Qase
            <svg
              class="h-3 w-3 opacity-70"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="m6 9 6 6 6-6" />
            </svg>
          </button>
          {#if qaseMenuOpen}
            <div
              role="menu"
              class="absolute right-0 z-30 mt-1 w-44 rounded-md border border-border bg-surface p-1 shadow-xl"
            >
              <button
                type="button"
                role="menuitem"
                onclick={() => {
                  qaseMenuOpen = false;
                  diffSyncOpen = true;
                }}
                class="flex w-full items-center justify-between rounded px-2.5 py-1.5 text-left text-[11.5px] text-text hover:bg-hover"
              >
                <span>Sync Cases</span>
              </button>
              {#if runnerEnabled && pushResults.length > 0}
                <button
                  type="button"
                  role="menuitem"
                  onclick={() => {
                    qaseMenuOpen = false;
                    syncModal = "push";
                  }}
                  class="flex w-full items-center justify-between rounded px-2.5 py-1.5 text-left text-[11.5px] text-h2 hover:bg-hover"
                >
                  <span>{activeRunPushed ? "Push Run Again" : "Push Run"}</span>
                  <span class="font-mono text-[10px] opacity-80">{pushResults.length}</span>
                </button>
              {/if}
            </div>
          {/if}
        </div>
      {/if}
      {#if mode === "rich" && totalCases > 0 && !parseError && runSummary.executed > 0}
        <button
          type="button"
          onclick={() => (mode = "preview")}
          class="inline-flex h-6 items-center gap-1 rounded bg-accent px-2.5 text-[11.5px] font-medium text-bg hover:opacity-90"
          title={runSummary.untested > 0
            ? "Return to preview view to continue your run"
            : "Return to preview view to view your run"}
        >
          <svg class="h-3 w-3" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            <path d="M8 5v14l11-7z" />
          </svg>
          {runSummary.untested > 0 ? "Continue run" : "View run"}
        </button>
      {/if}
      {#if mode === "rich"}
        <button
          type="button"
          onclick={addSuite}
          title="New suite"
          aria-label="New suite"
          class="inline-flex h-6 w-6 items-center justify-center rounded border border-border bg-surface text-text hover:bg-hover"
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
            <path d="M12 5v14M5 12h14" />
          </svg>
        </button>
      {/if}
      <button
        type="button"
        onclick={() => void copyJson()}
        class="inline-flex h-6 w-6 items-center justify-center rounded border border-border bg-surface hover:bg-hover {copied
          ? 'text-h2'
          : 'text-muted hover:text-text'}"
        title={copied ? "Copied JSON" : "Copy Qase JSON"}
        aria-label={copied ? "Copied JSON" : "Copy Qase JSON"}
      >
        <svg
          class="h-3 w-3"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.7"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          {#if copied}
            <path d="M20 6 9 17l-5-5" />
          {:else}
            <rect x="9" y="9" width="13" height="13" rx="2" />
            <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
          {/if}
        </svg>
      </button>
      <div
        class="flex shrink-0 items-center rounded border border-border bg-bg p-0.5 text-[11px]"
        role="group"
        aria-label="Test cases view mode"
      >
        {#if runnerEnabled}
          <button
            type="button"
            onclick={() => switchMode("preview")}
            aria-pressed={mode === "preview"}
            class="inline-flex items-center gap-1 rounded-sm px-2 py-0.5 transition-colors {mode ===
            'preview'
              ? 'bg-surface text-text'
              : 'text-subtle hover:text-text'}"
          >
            <svg
              class="h-3 w-3"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.7"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z" />
              <circle cx="12" cy="12" r="3" />
            </svg>
            Run
          </button>
        {/if}
        <button
          type="button"
          onclick={() => switchMode("rich")}
          aria-pressed={mode === "rich"}
          class="inline-flex items-center gap-1 rounded-sm px-2 py-0.5 transition-colors {mode ===
          'rich'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
          <svg
            class="h-3 w-3"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            aria-hidden="true"
          >
            <rect x="3" y="3" width="7" height="7" rx="1" />
            <rect x="14" y="3" width="7" height="7" rx="1" />
            <rect x="3" y="14" width="7" height="7" rx="1" />
            <rect x="14" y="14" width="7" height="7" rx="1" />
          </svg>
          Cases
        </button>
        <button
          type="button"
          onclick={() => switchMode("source")}
          aria-pressed={mode === "source"}
          class="inline-flex items-center gap-1 rounded-sm px-2 py-0.5 transition-colors {mode ===
          'source'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
          <svg
            class="h-3 w-3"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.7"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="m8 9-4 3 4 3M16 9l4 3-4 3M14 5l-4 14" />
          </svg>
          JSON
        </button>
      </div>
    </div>
  </div>

  {#if pendingBugClose}
    <div
      class="flex items-center justify-between gap-2 border-b border-h2/30 bg-h2/10 px-4 py-1.5 text-[11.5px] text-text"
      role="status"
    >
      <span>
        <span class="font-mono text-h2">#{pendingBugClose.caseId}</span> passed ·
        {pendingBugClose.count} open
      </span>
      <div class="flex shrink-0 items-center gap-1">
        <button
          type="button"
          onclick={() => void confirmCloseBugsForCase()}
          title="Close {pendingBugClose.count} linked bug{pendingBugClose.count === 1
            ? ''
            : 's'} in {pendingBugClose.bugPath}"
          aria-label="Close linked bugs"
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
          onclick={() => (pendingBugClose = null)}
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
  {/if}

  {#if mode === "source"}
    <TextEditor />
  {:else if parseError}
    <div class="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
      <p class="text-[12.5px] text-danger" role="alert">{parseError}</p>
      <button
        type="button"
        onclick={() => switchMode("source")}
        class="h-7 rounded border border-border bg-surface px-3 text-[12px] text-text hover:bg-hover"
      >
        Edit JSON source
      </button>
    </div>
  {:else if !doc || doc.suites.length === 0}
    <div class="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
      <p class="text-[12.5px] text-subtle">No test suites yet.</p>
      <button
        type="button"
        onclick={addSuite}
        class="h-8 rounded bg-accent px-3.5 text-[12.5px] font-medium text-bg hover:opacity-90"
      >
        New suite
      </button>
    </div>
  {:else if mode === "preview" && RunnerView}
    <RunnerView
      flatCases={scopeCasesForRun(flatCases, activeRun)}
      {runMap}
      {runs}
      {activeRunId}
      {runHistory}
      {statusFilter}
      {runnerCaseId}
      linkedBugFile={effectiveLinkedBugFile}
      matchesCase={matchesFlatCase}
      matchesScopeCase={matchesScopeFlatCase}
      onOpenRunner={(id) => (runnerCaseId = id)}
      onCloseRunner={() => (runnerCaseId = null)}
      onUpdateRun={updateRun}
      onResetRun={resetRun}
      onSelectRun={selectRun}
      onOpenNewRun={() => (newRunModalOpen = true)}
      onDeleteRun={deleteRun}
      onRerunFailed={rerunFailed}
      onSetStatusFilter={(s) => (statusFilter = s)}
      onEditCase={editCaseFromPreview}
      onCasePassed={(caseId) => void promptCloseBugsForCase(caseId)}
      onOpenLinkedBug={(caseId) => {
        if (effectiveLinkedBugFile) {
          void editorStore.jumpToBugForCase(effectiveLinkedBugFile, caseId);
        }
      }}
      onLogBug={logBugEntry}
    />
  {:else}
    <div class="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
      {#each doc.suites as suite (suite.id)}
        <QaseSuiteBlock
          {suite}
          depth={0}
          {matchesCase}
          {isCaseExpanded}
          onToggleCase={toggleCase}
          onAddCase={addCase}
          onAddSubSuite={addSubSuite}
          onRemoveSuite={removeSuite}
          onCommit={commit}
          {stepKey}
        />
      {/each}
    </div>
  {/if}
</div>

{#if newRunModalOpen && activeRun && RunnerNewRunModal}
  <RunnerNewRunModal
    {flatCases}
    sourceRun={activeRun}
    suggestedNumber={nextRunNumber(runs)}
    onCreate={createIsolatedRun}
    onClose={() => (newRunModalOpen = false)}
  />
{/if}

{#if syncModal}
  <QaseSyncModal
    mode={syncModal}
    relPath={editorStore.file?.relPath ?? ""}
    results={pushResults}
    defaultRunTitle={activeRun?.name ?? ""}
    onPulled={handlePulled}
    onPushed={handleQasePushed}
    onClose={() => (syncModal = null)}
  />
{/if}

{#if diffSyncOpen}
  <QaseCaseSyncModal
    relPath={editorStore.file?.relPath ?? ""}
    localJSON={doc ? serializeQase(doc) : editorStore.draftText}
    onSynced={handlePulled}
    onOpenPull={() => (syncModal = "pull")}
    onClose={() => (diffSyncOpen = false)}
  />
{/if}
