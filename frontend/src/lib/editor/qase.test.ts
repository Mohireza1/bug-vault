import { describe, expect, it } from "vitest";
import {
  countSuiteCases,
  createCase,
  createStep,
  createSuite,
  nextCaseId,
  nextSuiteId,
  parseQase,
  renumberSteps,
  serializeQase,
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
});
