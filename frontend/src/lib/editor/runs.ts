import {
  cloneRunMap,
  type QaseArchivedRun,
  type QaseCaseHistoryEntry,
  type QaseFlatCase,
  type QaseRunMap,
  type QaseRunResult,
} from "./qase";

export type RetestStatus = Extract<QaseRunResult, "failed" | "blocked" | "skipped" | "invalid">;

export const RETEST_STATUS_OPTIONS: readonly { id: RetestStatus; label: string }[] = [
  { id: "failed", label: "Failed" },
  { id: "blocked", label: "Blocked" },
  { id: "skipped", label: "Skipped" },
  { id: "invalid", label: "Invalid" },
];

/** Provider-agnostic sync metadata stored per plugin ID (e.g. "qase"). */
export interface TestRunExternalRef {
  runId?: number;
  url?: string;
  pushedAt?: string;
}

/** A single isolated, switchable test run for a *.cases.json file. */
export interface TestRun {
  id: string;
  name: string;
  createdAt: string;
  /** When set, restricts the run to only these case IDs (zero spilling from other runs). */
  scopeCaseIds?: number[];
  results: QaseRunMap;
  /** Per-plugin sync metadata keyed by plugin ID (e.g. `externalRefs["qase"]`). */
  externalRefs?: Record<string, TestRunExternalRef>;
}

export function generateRunId(): string {
  return `run-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`;
}

export function nextRunNumber(runs: readonly TestRun[]): number {
  let maxNum = 0;
  for (const r of runs) {
    const match = /#(\d+)/.exec(r.name);
    if (match) {
      const n = Number(match[1]);
      if (Number.isFinite(n) && n > maxNum) maxNum = n;
    }
  }
  return Math.max(maxNum, runs.length) + 1;
}

export function createEmptyRun(
  name: string,
  id = generateRunId(),
  scopeCaseIds?: number[],
): TestRun {
  return {
    id,
    name: name.trim() || "Run #1",
    createdAt: new Date().toISOString(),
    ...(scopeCaseIds && scopeCaseIds.length > 0 ? { scopeCaseIds: [...scopeCaseIds] } : {}),
    results: {},
  };
}

/**
 * Creates a strictly isolated retest run containing ONLY the cases whose status
 * in `source` matches one of `statuses`. Previous `passed` / other results are
 * never copied into the new run.
 */
export function createRetestRun(
  name: string,
  source: TestRun,
  statuses: readonly RetestStatus[],
  flatCases: readonly QaseFlatCase[],
  id = generateRunId(),
): TestRun {
  const allowed = new Set<string>(statuses);
  const scope = scopeCasesForRun(flatCases, source);
  const scopeCaseIds: number[] = [];
  for (const item of scope) {
    const st = source.results[item.tc.id]?.status ?? "untested";
    if (allowed.has(st)) {
      scopeCaseIds.push(item.tc.id);
    }
  }
  return {
    id,
    name: name.trim() || "Retest",
    createdAt: new Date().toISOString(),
    scopeCaseIds,
    results: {},
  };
}

/**
 * Creates a new independent run initialized with a deep copy of `source.results`
 * (and same `scopeCaseIds` if scoped). Mutating either run never affects the other.
 */
export function cloneTestRun(name: string, source: TestRun, id = generateRunId()): TestRun {
  return {
    id,
    name: name.trim() || `${source.name} (copy)`,
    createdAt: new Date().toISOString(),
    ...(source.scopeCaseIds && source.scopeCaseIds.length > 0
      ? { scopeCaseIds: [...source.scopeCaseIds] }
      : {}),
    results: cloneRunMap(source.results),
  };
}

/** Returns a new runs array with the matching run renamed (ignoring blank names). */
export function renameRun(runs: readonly TestRun[], id: string, name: string): TestRun[] {
  const trimmed = name.trim();
  if (!trimmed) return [...runs];
  return runs.map((r) => (r.id === id ? { ...r, name: trimmed } : r));
}

/** Returns only the cases that belong to `run` (all cases if unscoped). */
export function scopeCasesForRun(
  flatCases: readonly QaseFlatCase[],
  run: TestRun | null | undefined,
): QaseFlatCase[] {
  if (!run?.scopeCaseIds || run.scopeCaseIds.length === 0) {
    return [...flatCases];
  }
  const set = new Set(run.scopeCaseIds);
  return flatCases.filter((item) => set.has(item.tc.id));
}

/** Builds per-case history entries across all OTHER runs (newest first). */
export function getCaseHistoryAcrossRuns(
  runs: readonly TestRun[],
  activeRunId: string | null,
  caseId: number,
): QaseCaseHistoryEntry[] {
  const out: QaseCaseHistoryEntry[] = [];
  for (const run of runs) {
    if (run.id === activeRunId) continue;
    const state = run.results[caseId];
    if (!state) continue;
    const hasContent =
      state.status !== "untested" ||
      !!state.note?.trim() ||
      (state.attachments?.length ?? 0) > 0 ||
      Object.values(state.steps ?? {}).some((s) => s !== "untested");
    if (!hasContent) continue;
    out.push({
      runId: run.id,
      runLabel: run.name,
      runKind: run.scopeCaseIds && run.scopeCaseIds.length > 0 ? "retest" : "full",
      createdAt: state.updatedAt ?? run.createdAt,
      state,
    });
  }
  return out;
}

/** Helper to migrate legacy archived runs into isolated TestRun objects. */
export function legacyArchiveToRuns(archived: readonly QaseArchivedRun[]): TestRun[] {
  return archived.map((a) => ({
    id: a.id || generateRunId(),
    name: a.label || "Archived run",
    createdAt: a.createdAt,
    results: cloneRunMap(a.results ?? {}),
  }));
}

export function countRunResults(run: TestRun): number {
  let n = 0;
  for (const st of Object.values(run.results)) {
    if (st.status !== "untested") n++;
  }
  return n;
}

export function countStatusesInRun(
  flatCases: readonly QaseFlatCase[],
  run: TestRun,
): Record<RetestStatus, number> {
  const counts: Record<RetestStatus, number> = {
    failed: 0,
    blocked: 0,
    skipped: 0,
    invalid: 0,
  };
  for (const item of scopeCasesForRun(flatCases, run)) {
    const st = run.results[item.tc.id]?.status ?? "untested";
    if (st === "failed" || st === "blocked" || st === "skipped" || st === "invalid") {
      counts[st]++;
    }
  }
  return counts;
}
