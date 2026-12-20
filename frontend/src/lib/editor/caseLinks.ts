import type { BugEntry, BugPriority, BugSeverity } from "./bugs";
import { createCase, type QaseCase } from "./qase";

const CASE_REF_RE = /\[#(\d+)(?::S(\d+))?\]/;

export interface CaseRef {
  caseId: number;
  stepPos?: number;
}

/** Extracts `[#caseId]` or `[#caseId:S<stepPos>]` from a bug title. */
export function extractCaseRef(title: string): CaseRef | null {
  const m = CASE_REF_RE.exec(title);
  if (!m) return null;
  const caseId = Number(m[1]);
  if (!Number.isFinite(caseId) || caseId <= 0) return null;
  const stepPos = m[2] !== undefined ? Number(m[2]) : undefined;
  return stepPos !== undefined && Number.isFinite(stepPos) && stepPos > 0
    ? { caseId, stepPos }
    : { caseId };
}

/** Formats the canonical bracket marker linking a bug entry to a test case (and optional step). */
export function buildCaseBugKey(caseId: number, stepPos?: number): string {
  return stepPos !== undefined ? `[#${caseId}:S${stepPos}]` : `[#${caseId}]`;
}

/** Returns all bug entries linked to `caseId` (both case-level and step-level). */
export function findBugsForCase(bugs: readonly BugEntry[], caseId: number): BugEntry[] {
  return bugs.filter((b) => extractCaseRef(b.title)?.caseId === caseId);
}

/** Maps a BugTracker severity onto the closest Qase severity string. */
export function bugSeverityToQase(s: BugSeverity): string {
  switch (s) {
    case "critical":
      return "critical";
    case "high":
      return "major";
    case "medium":
      return "normal";
    case "low":
      return "minor";
  }
}

/** Maps a BugTracker priority onto the closest Qase priority string. */
export function bugPriorityToQase(p: BugPriority): string {
  switch (p) {
    case "p0":
    case "p1":
      return "high";
    case "p2":
      return "medium";
    case "p3":
      return "low";
  }
}

/** Strips any `[#id]` / `[#id:Spos]` tag from a bug title and collapses extra spaces. */
export function stripCaseRef(title: string): string {
  return title
    .replace(CASE_REF_RE, "")
    .replace(/\s{2,}/g, " ")
    .trim();
}

/** Builds a new QaseCase populated from a BugEntry. */
export function createCaseFromBug(newCaseId: number, bug: BugEntry): QaseCase {
  const cleanTitle = stripCaseRef(bug.title) || bug.title.trim() || `Bug #${newCaseId}`;
  const tc = createCase(newCaseId, cleanTitle);
  tc.severity = bugSeverityToQase(bug.severity);
  tc.priority = bugPriorityToQase(bug.priority);
  tc.type = "regression";
  tc.description = `Created from bug logged on ${bug.created}.`;
  if (tc.steps[0]) {
    tc.steps[0].action = `Verify fix for: ${cleanTitle}`;
    tc.steps[0].expected_result = "Issue no longer reproduces.";
  }
  return tc;
}
