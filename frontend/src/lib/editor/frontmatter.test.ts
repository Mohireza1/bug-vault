import { describe, expect, it } from "vitest";
import { parseFrontmatter, serializeFrontmatter } from "./frontmatter";

describe("frontmatter", () => {
  it("splits YAML frontmatter from body", () => {
    const raw = `---\ntitle: Login crash\nseverity: high\ntags: [auth, ui]\n---\n\n# Steps\n1. Open app\n`;
    const parsed = parseFrontmatter(raw);
    expect(parsed.hasFrontmatter).toBe(true);
    expect(parsed.fields).toEqual([
      { key: "title", value: "Login crash" },
      { key: "severity", value: "high" },
      { key: "tags", value: "[auth, ui]" },
    ]);
    expect(parsed.body).toBe("\n# Steps\n1. Open app\n");
  });

  it("leaves plain markdown untouched", () => {
    const raw = "# Just a heading\n\nSome text.";
    const parsed = parseFrontmatter(raw);
    expect(parsed.hasFrontmatter).toBe(false);
    expect(parsed.fields).toEqual([]);
    expect(parsed.body).toBe(raw);
    expect(serializeFrontmatter(false, [], raw)).toBe(raw);
  });

  it("serializes edited fields back cleanly", () => {
    const out = serializeFrontmatter(
      true,
      [
        { key: "title", value: "Checkout 500" },
        { key: "app_version", value: "" },
      ],
      "# Actual\nFails.",
    );
    expect(out).toBe("---\ntitle: Checkout 500\napp_version:\n---\n\n# Actual\nFails.");
  });

  it("preserves complex YAML frontmatter verbatim", () => {
    const raw = "---\n# comment\ntags:\n  - auth\n  - ui\n---\n\nBody text.";
    const parsed = parseFrontmatter(raw);
    expect(parsed.hasFrontmatter).toBe(true);
    expect(parsed.rawOnly).toBe(true);
    expect(
      serializeFrontmatter(parsed.hasFrontmatter, parsed.fields, parsed.body, parsed.rawBlock),
    ).toBe(raw);
  });
});
