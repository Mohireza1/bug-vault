import { describe, expect, it } from "vitest";
import { parseQase, flattenQaseCases } from "./qase";
import {
  cloneTestRun,
  createEmptyRun,
  createRetestRun,
  getCaseHistoryAcrossRuns,
  nextRunNumber,
  scopeCasesForRun,
} from "./runs";

const sample = JSON.stringify({
  suites: [
    {
      id: 1,
      title: "Auth",
      description: "",
      preconditions: "",
      suites: [],
      cases: [101, 102, 103, 104].map((id) => ({
        id,
        title: `Case ${id}`,
        description: null,
        preconditions: null,
        postconditions: null,
        priority: "high",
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
        steps: [],
        tags: [],
        params: [],
        is_muted: "no",
      })),
    },
  ],
});

describe("isolated test runs", () => {
  const flat = flattenQaseCases(parseQase(sample).doc!.suites);

  it("creates strictly isolated retest runs with only selected statuses", () => {
    const run1 = createEmptyRun("Run #1", "r1");
    run1.results = {
      101: { status: "passed", steps: {} },
      102: { status: "failed", steps: {}, note: "broken" },
      103: { status: "blocked", steps: {} },
      104: { status: "skipped", steps: {} },
    };

    const retest = createRetestRun("Retest #2", run1, ["failed", "blocked"], flat, "r2");
    expect(retest.scopeCaseIds).toEqual([102, 103]);
    expect(Object.keys(retest.results)).toHaveLength(0);
    expect(scopeCasesForRun(flat, retest).map((c) => c.tc.id)).toEqual([102, 103]);
    expect(nextRunNumber([run1, retest])).toBe(3);

    // Updating the retest run does not touch Run #1.
    retest.results[102] = { status: "passed", steps: {} };
    expect(run1.results[102]?.status).toBe("failed");

    const history = getCaseHistoryAcrossRuns([retest, run1], "r2", 102);
    expect(history).toHaveLength(1);
    expect(history[0]?.runLabel).toBe("Run #1");
    expect(history[0]?.state.status).toBe("failed");
  });

  it("deep-clones a run independently without spilling mutations", () => {
    const run1 = createEmptyRun("Run #1", "r1");
    run1.results = {
      101: { status: "passed", steps: { 0: "passed" } },
      102: { status: "failed", steps: { 0: "failed" }, note: "old note" },
    };

    const copy = cloneTestRun("Copy of Run #1", run1, "r2");
    copy.results[102]!.status = "passed";
    copy.results[102]!.note = "new note";
    copy.results[102]!.steps[0] = "passed";

    expect(run1.results[102]?.status).toBe("failed");
    expect(run1.results[102]?.note).toBe("old note");
    expect(run1.results[102]?.steps[0]).toBe("failed");
  });
});
