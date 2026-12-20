import { describe, expect, it } from "vitest";
import {
  caseContentFingerprint,
  countSuiteCases,
  createCase,
  createStep,
  createSuite,
  deriveCaseStatusFromSteps,
  flattenQaseCases,
  nextCaseId,
  nextSuiteId,
  parseQase,
  renumberSteps,
  serializeQase,
  summarizeRun,
} from "./qase";

describe("qase schema module", () => {
  const sample = JSON.stringify({
    suites: [
      {
        id: 1170,
        title: "انتخاب هدف",
        description: "",
        preconditions: "",
        suites: [],
        cases: [
          {
            id: 8981,
            title: "نمایش کاربران زنده",
            description: null,
            preconditions: "پیش‌شرط",
            postconditions: null,
            priority: "high",
            severity: "major",
            type: "functional",
            behavior: "positive",
            automation: "is-not-automated",
            status: "actual",
            is_flaky: "no",
            layer: "unknown",
            milestone: null,
            custom_fields: [],
            steps_type: "classic",
            steps: [
              {
                position: 1,
                action: "اقدام",
                expected_result: "نتیجه",
                data: "",
                steps: [],
              },
            ],
            tags: [],
            params: [],
            is_muted: "no",
          },
        ],
      },
    ],
  });

  it("parses and round-trips Qase JSON losslessly including null fields and Unicode", () => {
    const { doc, error } = parseQase(sample);
    expect(error).toBeNull();
    expect(doc?.suites).toHaveLength(1);
    const c = doc!.suites[0]!.cases[0]!;
    expect(c.id).toBe(8981);
    expect(c.description).toBeNull();
    expect(c.preconditions).toBe("پیش‌شرط");

    const reparsed = parseQase(serializeQase(doc!));
    expect(reparsed.error).toBeNull();
    expect(reparsed.doc).toEqual(doc);
  });

  it("computes next IDs, counts cases, and renumbers steps", () => {
    const { doc } = parseQase(sample);
    expect(nextSuiteId(doc!.suites)).toBe(1171);
    expect(nextCaseId(doc!.suites)).toBe(8982);
    expect(countSuiteCases(doc!.suites[0]!)).toBe(1);

    const newSuite = createSuite(nextSuiteId(doc!.suites), "Smoke");
    const newCase = createCase(nextCaseId(doc!.suites), "Login");
    newCase.steps.push(createStep(99));
    newCase.steps = renumberSteps(newCase.steps);
    expect(newCase.steps.map((s) => s.position)).toEqual([1, 2]);
    newSuite.cases.push(newCase);
    expect(countSuiteCases(newSuite)).toBe(1);
  });

  it("reports an error for invalid JSON or missing suites array", () => {
    expect(parseQase("{bad").error).toBeTruthy();
    expect(parseQase('{"hello": "world"}').error).toContain("suites");
  });

  it("fingerprints testable case content while ignoring metadata edits", () => {
    const { doc } = parseQase(sample);
    const tc = doc!.suites[0]!.cases[0]!;
    const base = caseContentFingerprint(tc);

    // Metadata-only changes keep the exact same fingerprint.
    expect(
      caseContentFingerprint({ ...tc, priority: "low", severity: "minor", tags: ["smoke"] }),
    ).toBe(base);

    // Step / precondition changes alter the fingerprint.
    expect(caseContentFingerprint({ ...tc, preconditions: "changed" })).not.toBe(base);
    expect(
      caseContentFingerprint({
        ...tc,
        steps: [{ ...tc.steps[0]!, expected_result: "updated result" }],
      }),
    ).not.toBe(base);
  });

  it("flattens nested suites, derives case status from steps, and summarizes runs", () => {
    const { doc } = parseQase(sample);
    const flat = flattenQaseCases(doc!.suites);
    expect(flat).toHaveLength(1);
    expect(flat[0]!.suitePath).toEqual(["انتخاب هدف"]);
    expect(flat[0]!.index).toBe(0);

    expect(deriveCaseStatusFromSteps(2, { 0: "passed", 1: "passed" })).toBe("passed");
    expect(deriveCaseStatusFromSteps(2, { 0: "passed", 1: "failed" })).toBe("failed");
    expect(deriveCaseStatusFromSteps(2, { 0: "blocked" })).toBe("blocked");
    expect(deriveCaseStatusFromSteps(2, { 0: "passed" })).toBeNull();
    expect(deriveCaseStatusFromSteps(2, { 0: "skipped", 1: "skipped" })).toBe("skipped");

    const summary = summarizeRun(flat, { 8981: { status: "passed", steps: { 0: "passed" } } });
    expect(summary).toEqual({
      total: 1,
      passed: 1,
      failed: 0,
      blocked: 0,
      skipped: 0,
      invalid: 0,
      untested: 0,
      executed: 1,
    });
  });
});
