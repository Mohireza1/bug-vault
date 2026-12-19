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
