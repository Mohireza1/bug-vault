import { describe, expect, it } from "vitest";
import {
  compareTimestamps,
  createBug,
  formatTimestamp,
  parseBugFile,
  serializeBugFile,
  toggleBugDone,
} from "./bugs";

describe("bugs parser & enforcement", () => {
  const t1 = new Date(2026, 11, 19, 10, 55, 12);
  const t2 = new Date(2026, 11, 19, 12, 30, 45);

  it("formats timestamps as YYYY-MM-DD HH:mm:ss and compares same-minute entries accurately", () => {
    expect(formatTimestamp(t1)).toBe("2026-12-19 10:55:12");
    expect(compareTimestamps("2026-12-19 10:55:05", "2026-12-19 10:55:40")).toBeLessThan(0);
    expect(compareTimestamps("2026-12-19 10:55", "2026-12-19 10:55:01")).toBeLessThan(0);
  });

  it("creates bugs with enforced defaults and auto created timestamp", () => {
    const bug = createBug("  Crash on empty save  ", "high", "p1", t1);
    expect(bug.done).toBe(false);
    expect(bug.title).toBe("Crash on empty save");
    expect(bug.severity).toBe("high");
    expect(bug.priority).toBe("p1");
    expect(bug.created).toBe("2026-12-19 10:55:12");
    expect(bug.completed).toBeNull();
  });

  it("auto-stamps and clears completed timestamp on toggle", () => {
    const open = createBug("Bug A", "medium", "p2", t1);
    const done = toggleBugDone(open, t2);
    expect(done.done).toBe(true);
    expect(done.completed).toBe("2026-12-19 12:30:45");

    const reopened = toggleBugDone(done, t2);
    expect(reopened.done).toBe(false);
    expect(reopened.completed).toBeNull();
  });

  it("enforces missing fields when parsing Obsidian task lines", () => {
    const raw = "# Login Bugs\n\n- [ ] Plain task without metadata\n";
    const parsed = parseBugFile(raw, t1);
    expect(parsed.headerLines).toEqual(["# Login Bugs"]);
    expect(parsed.bugs).toHaveLength(1);
    expect(parsed.bugs[0]?.severity).toBe("medium");
    expect(parsed.bugs[0]?.priority).toBe("p2");
    expect(parsed.bugs[0]?.created).toBe("2026-12-19 10:55:12");
  });

  it("round-trips full bug entries cleanly", () => {
    const raw =
      "# Checkout\n\n" +
      "- [ ] Discount ignores coupon [severity:: high] [priority:: p1] [created:: 2026-12-19 10:55]\n" +
      "- [x] Alignment glitch [severity:: low] [priority:: p3] [created:: 2026-12-18 09:00] [completed:: 2026-12-19 12:30]\n";
    const parsed = parseBugFile(raw, t1);
    expect(serializeBugFile(parsed.headerLines, parsed.bugs)).toBe(raw);
  });

  it("preserves unknown fields, backtick-quoted metadata, and trailing lines", () => {
    const raw =
      "# Login\n\n" +
      "- [ ] Example `[priority:: p0]` fails [severity:: high] [priority:: p1] [created:: 2026-12-19 10:55] [owner:: alice]\n\n" +
      "## Notes\nKeep this note.\n";
    const parsed = parseBugFile(raw, t1);
    expect(parsed.bugs[0]?.priority).toBe("p1");
    expect(parsed.bugs[0]?.title).toContain("`[priority:: p0]`");
    expect(parsed.bugs[0]?.extras).toEqual([{ key: "owner", value: "alice" }]);
    expect(serializeBugFile(parsed.headerLines, parsed.bugs, parsed.trailingLines)).toBe(raw);
  });
});
