/**
 * Exact Qase test-case JSON schema types, parser, serializer, and factories.
 * Matches Qase export/import files (e.g. `S52-2026-12-19.json`) losslessly.
 */

export const QASE_PRIORITIES = ["high", "medium", "low", "undefined"] as const;
export const QASE_SEVERITIES = [
  "blocker",
  "critical",
  "major",
  "normal",
  "minor",
  "trivial",
  "undefined",
] as const;
export const QASE_TYPES = [
  "functional",
  "smoke",
  "regression",
  "security",
  "usability",
  "performance",
  "acceptance",
  "compatibility",
  "integration",
  "exploratory",
  "other",
] as const;
export const QASE_BEHAVIORS = ["positive", "negative", "destructive", "undefined"] as const;
export const QASE_AUTOMATIONS = ["is-not-automated", "automated", "to-be-automated"] as const;
export const QASE_STATUSES = ["actual", "draft", "deprecated"] as const;
export const QASE_LAYERS = ["e2e", "api", "unit", "unknown"] as const;
export const QASE_YES_NO = ["no", "yes"] as const;

export interface QaseStep {
  position: number;
  action: string;
  expected_result: string;
  data: string;
  steps: QaseStep[];
}

export interface QaseCase {
  id: number;
  title: string;
  description: string | null;
  preconditions: string | null;
  postconditions: string | null;
  priority: string;
  severity: string;
  type: string;
  behavior: string;
  automation: string;
  status: string;
  is_flaky: string;
  layer: string;
  milestone: string | null;
  custom_fields: unknown[];
  steps_type: string;
  steps: QaseStep[];
  tags: string[];
  params: unknown[];
  is_muted: string;
  [extra: string]: unknown;
}

export interface QaseSuite {
  id: number;
  title: string;
  description: string;
  preconditions: string;
  suites: QaseSuite[];
  cases: QaseCase[];
  [extra: string]: unknown;
}

export interface QaseDocument {
  suites: QaseSuite[];
  [extra: string]: unknown;
}

export const QASE_STARTER_JSON = serializeQase({
  suites: [
    {
      id: 1,
      title: "New Suite",
      description: "",
      preconditions: "",
      suites: [],
      cases: [],
    },
  ],
});

export function parseQase(text: string): { doc: QaseDocument | null; error: string | null } {
  const trimmed = text.trim();
  if (!trimmed) {
    return { doc: { suites: [] }, error: null };
  }
  try {
    const raw: unknown = JSON.parse(trimmed);
    if (typeof raw !== "object" || raw === null || !Array.isArray((raw as QaseDocument).suites)) {
      return { doc: null, error: 'Invalid Qase JSON: expected a top-level "suites" array.' };
    }
    return { doc: raw as QaseDocument, error: null };
  } catch (e) {
    return { doc: null, error: e instanceof Error ? e.message : "Invalid JSON." };
  }
}

export function serializeQase(doc: QaseDocument): string {
  return JSON.stringify(doc, null, 2) + "\n";
}

export function nextSuiteId(suites: QaseSuite[]): number {
  let maxId = 0;
  const walk = (list: QaseSuite[]): void => {
    for (const s of list) {
      if (typeof s.id === "number" && s.id > maxId) maxId = s.id;
      if (Array.isArray(s.suites)) walk(s.suites);
    }
  };
  walk(suites);
  return maxId + 1;
}

export function nextCaseId(suites: QaseSuite[]): number {
  let maxId = 0;
  const walk = (list: QaseSuite[]): void => {
    for (const s of list) {
      for (const c of s.cases ?? []) {
        if (typeof c.id === "number" && c.id > maxId) maxId = c.id;
      }
      if (Array.isArray(s.suites)) walk(s.suites);
    }
  };
  walk(suites);
  return maxId + 1;
}

export function countSuiteCases(suite: QaseSuite): number {
  let total = (suite.cases ?? []).length;
  for (const child of suite.suites ?? []) {
    total += countSuiteCases(child);
  }
  return total;
}

export function createSuite(id: number, title = "New Suite"): QaseSuite {
  return {
    id,
    title,
    description: "",
    preconditions: "",
    suites: [],
    cases: [],
  };
}

export function createCase(id: number, title = "New Test Case"): QaseCase {
  return {
    id,
    title,
    description: null,
    preconditions: null,
    postconditions: null,
    priority: "medium",
    severity: "normal",
    type: "functional",
    behavior: "positive",
    automation: "is-not-automated",
    status: "actual",
    is_flaky: "no",
    layer: "unknown",
    milestone: null,
    custom_fields: [],
    steps_type: "classic",
    steps: [createStep(1)],
    tags: [],
    params: [],
    is_muted: "no",
  };
}

export function createStep(position: number): QaseStep {
  return {
    position,
    action: "",
    expected_result: "",
    data: "",
    steps: [],
  };
}

/**
 * Updates step positions in-place so existing step object references stay stable
 * (preserving WeakMap UI keys and textarea DOM state across insert/delete).
 */
export function renumberSteps(steps: QaseStep[]): QaseStep[] {
  for (let i = 0; i < steps.length; i++) {
    const step = steps[i]!;
    if (step.position !== i + 1) {
      step.position = i + 1;
    }
  }
  return steps;
}

export function priorityBadgeClass(priority: string): string {
  switch (priority) {
    case "high":
      return "bg-danger/15 text-danger";
    case "medium":
      return "bg-h3/15 text-h3";
    case "low":
      return "bg-h2/15 text-h2";
    default:
      return "bg-surface text-subtle";
  }
}

export function severityBadgeClass(severity: string): string {
  switch (severity) {
    case "blocker":
    case "critical":
      return "bg-danger/15 text-danger";
    case "major":
      return "bg-bold/15 text-bold";
    case "normal":
      return "bg-accent/15 text-accent";
    case "minor":
    case "trivial":
      return "bg-surface text-muted";
    default:
      return "bg-surface text-subtle";
  }
}

export const QASE_RUN_STATUSES = ["passed", "failed", "blocked", "skipped", "invalid"] as const;
export const QASE_STEP_STATUSES = ["passed", "failed", "blocked", "skipped"] as const;

export type QaseRunResult = (typeof QASE_RUN_STATUSES)[number];
export type QaseRunStatus = "untested" | QaseRunResult;
export type QaseStepStatus = "untested" | (typeof QASE_STEP_STATUSES)[number];

export interface QaseCaseRunState {
  status: QaseRunStatus;
  steps: Record<number, QaseStepStatus>;
  stepNotes?: Record<number, string>;
  stepAttachments?: Record<number, string[]>;
  note?: string;
  attachments?: string[];
  updatedAt?: string;
  /** FNV-1a fingerprint of the case content when the result was recorded. */
  caseHash?: string;
}

/**
 * Deterministic fingerprint of execution-relevant case fields so the runner
 * can flag results that became outdated after a case edit or Qase pull.
 */
export function computeCaseHash(tc: QaseCase): string {
  const parts: string[] = [
    (tc.title ?? "").trim(),
    (tc.description ?? "").trim(),
    (tc.preconditions ?? "").trim(),
    (tc.postconditions ?? "").trim(),
  ];
  for (const step of tc.steps ?? []) {
    parts.push(
      (step.action ?? "").trim(),
      (step.data ?? "").trim(),
      (step.expected_result ?? "").trim(),
    );
  }
  const input = parts.join("\x1f");
  let hash = 0x811c9dc5;
  for (let i = 0; i < input.length; i++) {
    hash ^= input.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193);
  }
  return (hash >>> 0).toString(36);
}

/**
 * Reports whether a recorded (non-untested) result is stale because the case
 * content changed after execution. Legacy entries without caseHash return false.
 */
export function isCaseRunStale(tc: QaseCase, state: QaseCaseRunState | undefined): boolean {
  if (!state || state.status === "untested" || !state.caseHash) return false;
  return state.caseHash !== computeCaseHash(tc);
}

export type QaseRunMap = Record<number, QaseCaseRunState>;

export interface QaseFlatCase {
  tc: QaseCase;
  suitePath: string[];
  suiteKey: string;
  index: number;
}

/**
 * Flattens all cases across nested suites in display order, recording each
 * case's suite breadcrumb path and unique ID-based suite key.
 */
export function flattenQaseCases(suites: QaseSuite[]): QaseFlatCase[] {
  const out: QaseFlatCase[] = [];
  const walk = (list: QaseSuite[], path: string[], idPath: number[]): void => {
    for (const suite of list) {
      const nextPath = [...path, suite.title || `Suite ${suite.id}`];
      const nextIdPath = [...idPath, suite.id];
      const suiteKey = nextIdPath.join(":");
      for (const tc of suite.cases ?? []) {
        out.push({ tc, suitePath: nextPath, suiteKey, index: out.length });
      }
      if (Array.isArray(suite.suites) && suite.suites.length > 0) {
        walk(suite.suites, nextPath, nextIdPath);
      }
    }
  };
  walk(suites, [], []);
  return out;
}

export function runStatusLabel(status: QaseRunStatus): string {
  switch (status) {
    case "passed":
      return "Passed";
    case "failed":
      return "Failed";
    case "blocked":
      return "Blocked";
    case "skipped":
      return "Skipped";
    case "invalid":
      return "Invalid";
    default:
      return "Untested";
  }
}

export function runStatusDotClass(status: QaseRunStatus): string {
  switch (status) {
    case "passed":
      return "bg-h2";
    case "failed":
      return "bg-danger";
    case "blocked":
      return "bg-h3";
    case "skipped":
      return "bg-subtle";
    case "invalid":
      return "bg-italic";
    default:
      return "bg-border";
  }
}

export function runStatusPillClass(status: QaseRunStatus): string {
  switch (status) {
    case "passed":
      return "bg-h2/20 text-h2 border-h2/40";
    case "failed":
      return "bg-danger/20 text-danger border-danger/40";
    case "blocked":
      return "bg-h3/20 text-h3 border-h3/40";
    case "skipped":
      return "bg-surface text-muted border-subtle/40";
    case "invalid":
      return "bg-italic/20 text-italic border-italic/40";
    default:
      return "bg-surface text-subtle border-border";
  }
}

export function runStatusSolidClass(status: QaseRunResult): string {
  switch (status) {
    case "passed":
      return "bg-h2 text-bg border-h2";
    case "failed":
      return "bg-danger text-bg border-danger";
    case "blocked":
      return "bg-h3 text-bg border-h3";
    case "skipped":
      return "bg-subtle text-bg border-subtle";
    case "invalid":
      return "bg-italic text-bg border-italic";
  }
}

export function deriveCaseStatusFromSteps(
  stepCount: number,
  steps: Record<number, QaseStepStatus>,
): QaseRunStatus | null {
  if (stepCount <= 0) return null;
  let hasBlocked = false;
  let passedCount = 0;
  let skippedCount = 0;
  for (let i = 0; i < stepCount; i++) {
    const st = steps[i] ?? "untested";
    if (st === "failed") return "failed";
    if (st === "blocked") hasBlocked = true;
    else if (st === "passed") passedCount++;
    else if (st === "skipped") skippedCount++;
  }
  if (hasBlocked) return "blocked";
  if (passedCount + skippedCount === stepCount && passedCount > 0) return "passed";
  if (skippedCount === stepCount) return "skipped";
  return null;
}

export interface QaseRunSummary {
  total: number;
  passed: number;
  failed: number;
  blocked: number;
  skipped: number;
  invalid: number;
  untested: number;
  executed: number;
}

export interface QaseArchivedRun {
  id: string;
  label: string;
  createdAt: string;
  kind: "full" | "retest";
  summary: QaseRunSummary;
  results: QaseRunMap;
}

export interface QaseCaseHistoryEntry {
  runId: string;
  runLabel: string;
  runKind: "full" | "retest";
  createdAt: string;
  state: QaseCaseRunState;
}

export function cloneRunMap(map: QaseRunMap): QaseRunMap {
  const out: QaseRunMap = {};
  for (const [key, state] of Object.entries(map)) {
    const id = Number(key);
    const stepAttachments: Record<number, string[]> = {};
    for (const [sk, paths] of Object.entries(state.stepAttachments ?? {})) {
      stepAttachments[Number(sk)] = [...paths];
    }
    out[id] = {
      status: state.status,
      steps: { ...state.steps },
      ...(state.stepNotes ? { stepNotes: { ...state.stepNotes } } : {}),
      ...(Object.keys(stepAttachments).length > 0 ? { stepAttachments } : {}),
      ...(state.note ? { note: state.note } : {}),
      ...(state.attachments && state.attachments.length > 0
        ? { attachments: [...state.attachments] }
        : {}),
      ...(state.updatedAt ? { updatedAt: state.updatedAt } : {}),
      ...(state.caseHash ? { caseHash: state.caseHash } : {}),
    };
  }
  return out;
}

export function getCaseHistory(
  history: readonly QaseArchivedRun[],
  caseId: number,
): QaseCaseHistoryEntry[] {
  const out: QaseCaseHistoryEntry[] = [];
  for (const run of history) {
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
      runLabel: run.label,
      runKind: run.kind,
      createdAt: state.updatedAt ?? run.createdAt,
      state,
    });
  }
  return out;
}

function normalizeStepsForFingerprint(steps: readonly QaseStep[] | undefined): unknown[] {
  if (!Array.isArray(steps)) return [];
  return steps.map((s) => ({
    a: (s.action ?? "").trim(),
    e: (s.expected_result ?? "").trim(),
    d: (s.data ?? "").trim(),
    s: normalizeStepsForFingerprint(s.steps),
  }));
}

/**
 * Returns a deterministic fingerprint of a case's testable content
 * (preconditions, postconditions, and step actions/expected results/data).
 * Metadata-only changes (priority, severity, tags, automation, etc.) do not
 * affect the fingerprint.
 */
export function caseContentFingerprint(tc: QaseCase): string {
  return JSON.stringify({
    pre: (tc.preconditions ?? "").trim(),
    post: (tc.postconditions ?? "").trim(),
    steps: normalizeStepsForFingerprint(tc.steps),
  });
}

export function summarizeRun(
  flatCases: readonly QaseFlatCase[],
  runMap: QaseRunMap,
): QaseRunSummary {
  const s: QaseRunSummary = {
    total: flatCases.length,
    passed: 0,
    failed: 0,
    blocked: 0,
    skipped: 0,
    invalid: 0,
    untested: 0,
    executed: 0,
  };
  for (const item of flatCases) {
    const status = runMap[item.tc.id]?.status ?? "untested";
    s[status]++;
  }
  s.executed = s.total - s.untested;
  return s;
}
