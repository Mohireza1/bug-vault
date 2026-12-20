import { describe, expect, it } from "vitest";
import { createBug } from "./bugs";
import { buildCaseBugKey, createCaseFromBug, extractCaseRef, findBugsForCase } from "./caseLinks";

describe("caseLinks", () => {
  it("extracts case and step refs from bug titles", () => {
    expect(extractCaseRef("[#101] Login fails")).toEqual({ caseId: 101 });
    expect(extractCaseRef("[#205:S3] Checkout crashes")).toEqual({ caseId: 205, stepPos: 3 });
    expect(extractCaseRef("Plain bug without ref")).toBeNull();
    expect(buildCaseBugKey(42)).toBe("[#42]");
    expect(buildCaseBugKey(42, 2)).toBe("[#42:S2]");
  });

  it("finds all bugs linked to a case (case-level and step-level)", () => {
    const b1 = createBug("[#10] Main bug", "high", "p1");
    const b2 = createBug("[#10:S2] Step bug", "medium", "p2");
    const b3 = createBug("[#11] Other case", "low", "p3");
    expect(findBugsForCase([b1, b2, b3], 10)).toEqual([b1, b2]);
  });

  it("creates a mapped QaseCase from a bug", () => {
    const bug = createBug("Payment button frozen", "critical", "p0");
    const tc = createCaseFromBug(55, bug);
    expect(tc.id).toBe(55);
    expect(tc.title).toBe("Payment button frozen");
    expect(tc.severity).toBe("critical");
    expect(tc.priority).toBe("high");
    expect(tc.type).toBe("regression");
  });
});
