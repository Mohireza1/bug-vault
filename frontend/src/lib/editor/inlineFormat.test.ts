import { describe, expect, it } from "vitest";
import { escapeHtml, renderInlineMarkdown } from "./inlineFormat";

describe("inlineFormat", () => {
  it("escapes raw HTML to prevent XSS", () => {
    expect(escapeHtml('<script>"x"</script>')).toBe("&lt;script&gt;&quot;x&quot;&lt;/script&gt;");
    expect(renderInlineMarkdown("<img src=x onerror=alert(1)>")).not.toContain("<img");
  });

  it("renders bold, italic, strike, and code spans", () => {
    const html = renderInlineMarkdown("Crash in **Login** *modal* ~~old~~ `auth.ts`");
    expect(html).toContain("<strong");
    expect(html).toContain("Login");
    expect(html).toContain("<em");
    expect(html).toContain("modal");
    expect(html).toContain("<s ");
    expect(html).toContain("old");
    expect(html).toContain("<code");
    expect(html).toContain("auth.ts");
  });

  it("does not format markdown inside inline code", () => {
    const html = renderInlineMarkdown("`**literal**`");
    expect(html).toContain("**literal**");
    expect(html).not.toContain("<strong");
  });
});
