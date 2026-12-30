import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/svelte";

const parseTestFileMock = vi.fn();
const readRawTextMock = vi.fn();

vi.mock("../../../bindings/bug-vault/internal/services", () => ({
  AppService: {},
  VaultService: {
    ParseTestFile: (...args: unknown[]) => parseTestFileMock(...args),
    ReadRawText: (...args: unknown[]) => readRawTextMock(...args),
  },
}));

import { FileKind } from "../ipc";
import EditorPane, { preloadLazyEditors } from "./EditorPane.svelte";
import { editorStore } from "../state/editor.svelte";

describe("EditorPane", () => {
  beforeAll(async () => {
    await preloadLazyEditors();
  });

  beforeEach(() => {
    editorStore.close();
  });

  it("renders TextEditor for plain text files and tracks edits", async () => {
    editorStore.file = {
      relPath: "notes.txt",
      name: "notes.txt",
      kind: FileKind.KindText,
      size: 5,
      text: "hello",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = "hello";
    editorStore.dirty = false;

    render(EditorPane);
    const textarea = screen.getByLabelText("Text editor") as HTMLTextAreaElement;
    expect(textarea.value).toBe("hello");

    await fireEvent.input(textarea, { target: { value: "hello world" } });
    expect(editorStore.draftText).toBe("hello world");
    expect(editorStore.dirty).toBe(true);
  });

  it("renders MarkdownEditor with frontmatter properties and toggles source mode", async () => {
    editorStore.file = {
      relPath: "bugs/login.md",
      name: "login.md",
      kind: FileKind.KindMarkdown,
      size: 60,
      text: "---\ntitle: Login crash\nseverity: high\n---\n\n# Steps\nOpen app\n",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = editorStore.file.text;

    render(EditorPane);
    expect(screen.getByText("Properties")).toBeTruthy();
    expect((screen.getByLabelText("title") as HTMLInputElement).value).toBe("Login crash");

    await fireEvent.click(screen.getByRole("button", { name: "Source" }));
    expect(screen.getByLabelText("Markdown source")).toBeTruthy();
  });

  it("opens and closes the custom editor context menu on right-click", async () => {
    editorStore.file = {
      relPath: "bugs/menu.md",
      name: "menu.md",
      kind: FileKind.KindMarkdown,
      size: 20,
      text: "Hello world",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = editorStore.file.text;

    render(EditorPane);
    const editor = screen.getByLabelText("Markdown editor");
    await fireEvent.contextMenu(editor, { clientX: 120, clientY: 120 });
    expect(screen.getByRole("menu", { name: "Editor actions" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Format" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Insert" })).toBeTruthy();

    await fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("menu", { name: "Editor actions" })).toBeNull();
  });

  it("inserts and edits links via the inline link popover", async () => {
    editorStore.file = {
      relPath: "bugs/links.md",
      name: "links.md",
      kind: FileKind.KindMarkdown,
      size: 20,
      text: "",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = "";

    const { container } = render(EditorPane);
    const mdEditor = screen.getByLabelText("Markdown editor");
    mdEditor.focus();
    await fireEvent.contextMenu(mdEditor, { clientX: 120, clientY: 120 });
    await fireEvent.click(screen.getByRole("menuitem", { name: "Insert" }));
    await fireEvent.click(screen.getByRole("menuitem", { name: /Link/ }));
    expect(screen.getByRole("dialog", { name: "Insert link" })).toBeTruthy();

    await fireEvent.input(screen.getByLabelText("URL"), { target: { value: "example.com" } });
    await fireEvent.input(screen.getByLabelText("Text"), { target: { value: "Example Site" } });
    await fireEvent.click(screen.getByRole("button", { name: "Insert" }));

    const anchor = container.querySelector("a");
    expect(anchor?.getAttribute("href")).toBe("https://example.com");
    expect(anchor?.textContent).toBe("Example Site");
    expect(editorStore.draftText).toContain("[Example Site](https://example.com)");

    // Reject unsafe schemes like javascript:.
    await fireEvent.contextMenu(mdEditor, { clientX: 120, clientY: 120 });
    await fireEvent.click(screen.getByRole("menuitem", { name: "Insert" }));
    await fireEvent.click(screen.getByRole("menuitem", { name: /Link/ }));
    await fireEvent.input(screen.getByLabelText("URL"), {
      target: { value: "javascript:alert(1)" },
    });
    await fireEvent.click(
      within(screen.getByRole("dialog", { name: "Edit link" })).getByRole("button", {
        name: "Save",
      }),
    );
    expect(screen.getByRole("alert").textContent).toContain("Only http, https");
  });

  it("highlights fenced code blocks with lowlight tokens", () => {
    editorStore.file = {
      relPath: "bugs/code.md",
      name: "code.md",
      kind: FileKind.KindMarkdown,
      size: 60,
      text: "```ts\nconst answer = 42;\n```\n",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = editorStore.file.text;

    const { container } = render(EditorPane);
    expect(container.querySelector("pre code .hljs-keyword")?.textContent).toBe("const");
    expect(container.querySelector("pre code .hljs-number")?.textContent).toBe("42");
  });

  it("renders ImageViewer for image files", () => {
    editorStore.file = {
      relPath: "attachments/shot.png",
      name: "shot.png",
      kind: FileKind.KindImage,
      size: 2048,
      text: "",
      dataUrl: "data:image/png;base64,iVBORw0KGgo=",
      mimeType: "image/png",
    };

    render(EditorPane);
    const img = screen.getByAltText("shot.png") as HTMLImageElement;
    expect(img.src).toContain("data:image/png;base64,");
    expect(screen.getByText("2.0 KB")).toBeTruthy();
  });

  it("renders TestDashboard (no code editor) for Playwright test files", async () => {
    parseTestFileMock.mockResolvedValue({
      relPath: "tests/checkout.spec.ts",
      name: "checkout.spec.ts",
      language: "ts",
      total: 2,
      skipped: 1,
      tags: ["@smoke"],
      tests: [],
      suites: [
        {
          name: "Checkout",
          line: 3,
          suites: [],
          tests: [
            {
              id: "1",
              title: "adds item to cart",
              description: "Updates cart badge.",
              tags: ["@smoke"],
              steps: ["Open product", "Click add"],
              state: "not_run",
              skipReason: "",
              only: false,
              line: 5,
            },
            {
              id: "2",
              title: "pays with card",
              description: "",
              tags: [],
              steps: [],
              state: "skipped",
              skipReason: "needs card",
              only: false,
              line: 10,
            },
          ],
        },
      ],
    });

    editorStore.file = {
      relPath: "tests/checkout.spec.ts",
      name: "checkout.spec.ts",
      kind: FileKind.KindTest,
      size: 120,
      text: "",
      dataUrl: "",
      mimeType: "",
    };

    render(EditorPane);
    expect(await screen.findByText("Playwright · TS")).toBeTruthy();
    expect(screen.getByText("Checkout")).toBeTruthy();
    expect(screen.getByText("adds item to cart")).toBeTruthy();
    expect(screen.getByText("Updates cart badge.")).toBeTruthy();
    expect(screen.getByText("Open product")).toBeTruthy();
    expect(screen.getByText(/skipped: needs card/)).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "Filters" }));
    await fireEvent.click(screen.getByRole("button", { name: "Skipped" }));
    expect(screen.queryByText("adds item to cart")).toBeNull();
    expect(screen.getByText("pays with card")).toBeTruthy();

    readRawTextMock.mockResolvedValue("test('adds item to cart', async () => {});\n");
    await fireEvent.click(screen.getByRole("button", { name: "Source" }));
    expect(await screen.findByLabelText("Text editor")).toBeTruthy();
    expect(readRawTextMock).toHaveBeenCalledWith("tests/checkout.spec.ts");
  });

  it("shows binary metadata for binary files", () => {
    editorStore.file = {
      relPath: "archive.zip",
      name: "archive.zip",
      kind: FileKind.KindBinary,
      size: 4096,
      text: "",
      dataUrl: "",
      mimeType: "",
    };

    render(EditorPane);
    expect(screen.getByText(/Binary file/)).toBeTruthy();
    expect(screen.getByText(/4.0 KB/)).toBeTruthy();
  });

  it("renders BugTracker, adds bugs with timestamps, updates severity/priority, and completes", async () => {
    editorStore.file = {
      relPath: "bugs/tracker.bugs.md",
      name: "tracker.bugs.md",
      kind: FileKind.KindBugs,
      size: 20,
      text: "# Bug Tracker\n",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = editorStore.file.text;

    render(EditorPane);
    await fireEvent.input(screen.getByLabelText("New bug title"), {
      target: { value: "Save button freezes" },
    });
    await fireEvent.click(screen.getByRole("button", { name: "Add" }));

    expect(screen.getByText("Save button freezes")).toBeTruthy();
    expect(editorStore.draftText).toMatch(
      /\[severity:: medium\] \[priority:: p2\] \[created:: \d{4}-\d{2}-\d{2} \d{2}:\d{2}(:\d{2})?\]/,
    );

    // Update severity & priority using the hover pickers.
    // Click the severity badge to expand inline picker, then click critical.
    await fireEvent.click(
      screen.getByRole("button", { name: "Severity medium for Save button freezes" }),
    );
    await fireEvent.click(
      screen
        .getByRole("group", { name: "Set severity for Save button freezes" })
        .querySelector("button")!,
    );
    expect(editorStore.draftText).toContain("[severity:: critical]");

    // Click the priority badge to expand inline picker, then click P1.
    await fireEvent.click(
      screen.getByRole("button", { name: "Priority p2 for Save button freezes" }),
    );
    const p1Btn = screen
      .getByRole("group", { name: "Set priority for Save button freezes" })
      .querySelectorAll("button")[1]!;
    await fireEvent.click(p1Btn);
    expect(editorStore.draftText).toContain("[priority:: p1]");

    // Mark completed -> auto completed timestamp added.
    await fireEvent.click(screen.getByLabelText("Mark Save button freezes completed"));
    expect(editorStore.draftText).toMatch(/\[completed:: \d{4}-\d{2}-\d{2} \d{2}:\d{2}(:\d{2})?\]/);

    await fireEvent.click(screen.getByRole("button", { name: "Filters" }));
    await fireEvent.click(screen.getByRole("button", { name: /Done \(1\)/ }));
    expect(screen.getByText("Save button freezes")).toBeTruthy();
  });

  it("supports inline formatting, pill selectors, and bulk selection copy", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.assign(navigator, { clipboard: { writeText } });

    const d = new Date();
    const todayStr = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;

    editorStore.file = {
      relPath: "bugs/qol.bugs.md",
      name: "qol.bugs.md",
      kind: FileKind.KindBugs,
      size: 120,
      text:
        "- [ ] **Crash** in `auth.ts` [severity:: high] [priority:: p1] [created:: 2026-12-19 10:00]\n" +
        "- [ ] Second bug [severity:: low] [priority:: p3] [created:: 2026-12-19 10:05]\n" +
        `- [ ] Third bug [severity:: low] [priority:: p3] [created:: ${todayStr} 09:00]\n`,
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = editorStore.file.text;

    const { container } = render(EditorPane);
    expect(container.querySelector("strong")?.textContent).toBe("Crash");
    expect(container.querySelector("code")?.textContent).toBe("auth.ts");

    // Stationary click on card 1 (even if a synthetic mouseenter hits card 0) must select ONLY 1.
    const cards = container.querySelectorAll("article");
    await fireEvent.mouseDown(cards[1]!, { button: 0, buttons: 1, clientY: 140 });
    await fireEvent.mouseEnter(cards[0]!, { buttons: 1, clientY: 140 });
    await fireEvent.mouseUp(window);
    expect(screen.getByText("1 selected")).toBeTruthy();
    await fireEvent.click(screen.getByRole("button", { name: "Clear" }));

    // Drag-select 0 -> 2 -> back to 1: card 2 must deselect.
    await fireEvent.mouseDown(cards[0]!, { button: 0, buttons: 1, clientY: 100 });
    await fireEvent.mouseEnter(cards[2]!, { buttons: 1, clientY: 180 });
    expect(screen.getByText("3 selected")).toBeTruthy();
    await fireEvent.mouseEnter(cards[1]!, { buttons: 1, clientY: 140 });
    await fireEvent.mouseUp(window);

    expect(screen.getByText("2 selected")).toBeTruthy();
    await fireEvent.click(screen.getByRole("button", { name: "Copy selected" }));
    expect(writeText).toHaveBeenCalledTimes(1);
    expect(writeText.mock.calls[0]?.[0]).toContain("**Crash** in `auth.ts`");
    expect(writeText.mock.calls[0]?.[0]).toContain("Second bug");
    expect(writeText.mock.calls[0]?.[0]).not.toContain("Third bug");
    expect(screen.queryByText("2 selected")).toBeNull();

    // Open Filters popover and use custom DatePicker to filter by Added date.
    await fireEvent.click(screen.getByRole("button", { name: "Filters" }));
    await fireEvent.click(screen.getByRole("button", { name: "Filter by added date" }));
    await fireEvent.click(screen.getByRole("button", { name: "Today" }));
    expect(container.querySelectorAll("article").length).toBe(1);
    await fireEvent.click(screen.getByRole("button", { name: "Clear Filter by added date" }));
    expect(container.querySelectorAll("article").length).toBe(3);
    await fireEvent.keyDown(window, { key: "Escape" });

    // Re-select 2 bugs, then Bulk Delete opens guard dialog and removes selected bugs on confirm.
    const refreshedCards = container.querySelectorAll("article");
    await fireEvent.mouseDown(refreshedCards[0]!, { button: 0, buttons: 1, clientY: 100 });
    await fireEvent.mouseEnter(refreshedCards[1]!, { buttons: 1, clientY: 140 });
    await fireEvent.mouseUp(window);
    expect(screen.getByText("2 selected")).toBeTruthy();
    await fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    const dlg = screen.getByRole("dialog");
    expect(dlg.textContent).toContain("Delete 2 selected bugs?");
    await fireEvent.click(within(dlg).getByRole("button", { name: "Delete" }));
    expect(container.querySelectorAll("article").length).toBe(1);
    expect(editorStore.draftText).toContain("Third bug");
    expect(editorStore.draftText).not.toContain("Second bug");
  });

  it("renders QaseCasesEditor, expands a case, adds a step, and toggles Source mode", async () => {
    const qaseDoc = JSON.stringify({
      suites: [
        {
          id: 10,
          title: "Auth",
          description: "",
          preconditions: "",
          suites: [
            {
              id: 11,
              title: "OAuth",
              description: "",
              preconditions: "",
              suites: [],
              cases: [
                {
                  id: 102,
                  title: "Google SSO",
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
                  steps: [],
                  tags: [],
                  params: [],
                  is_muted: "no",
                },
              ],
            },
          ],
          cases: [
            {
              id: 101,
              title: "Login works",
              description: null,
              preconditions: "User exists",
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
                  action: "Open login",
                  expected_result: "Form visible",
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

    editorStore.file = {
      relPath: "tests/auth.cases.json",
      name: "auth.cases.json",
      kind: FileKind.KindCases,
      size: qaseDoc.length,
      text: qaseDoc,
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = qaseDoc;

    render(EditorPane);
    expect(screen.getByText("Qase · 2")).toBeTruthy();
    expect(screen.getByText("Google SSO")).toBeTruthy();
    await fireEvent.click(screen.getByRole("button", { name: "Cases" }));
    await fireEvent.click(screen.getByRole("button", { name: /#101\s+Login works/ }));
    await fireEvent.click(screen.getByRole("button", { name: "+ Step" }));
    expect(editorStore.draftText).toContain('"position": 2');

    // Keyboard-first: Ctrl+Enter inside a step adds step 3 without clicking.
    await fireEvent.keyDown(screen.getByLabelText("Step 2 action"), {
      key: "Enter",
      ctrlKey: true,
    });
    expect(editorStore.draftText).toContain('"position": 3');

    await fireEvent.click(screen.getByRole("button", { name: "JSON" }));
    expect(screen.getByLabelText("Text editor")).toBeTruthy();
  });

  it("opens Qase Preview mode, expands steps inline, and runs cases step-by-step in the right panel", async () => {
    localStorage.clear();
    const qaseDoc = JSON.stringify({
      suites: [
        {
          id: 1,
          title: "Checkout",
          description: "",
          preconditions: "",
          suites: [],
          cases: [
            {
              id: 201,
              title: "Card payment succeeds",
              description: null,
              preconditions: "User is logged in",
              postconditions: null,
              priority: "high",
              severity: "critical",
              type: "functional",
              behavior: "positive",
              automation: "is-not-automated",
              status: "actual",
              is_flaky: "no",
              layer: "e2e",
              milestone: null,
              custom_fields: [],
              steps_type: "classic",
              steps: [
                {
                  position: 1,
                  action: "Enter test card",
                  expected_result: "Card accepted",
                  data: "4242...",
                  steps: [],
                },
              ],
              tags: [],
              params: [],
              is_muted: "no",
            },
            {
              id: 202,
              title: "Promo code applied",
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
              layer: "e2e",
              milestone: null,
              custom_fields: [],
              steps_type: "classic",
              steps: [],
              tags: [],
              params: [],
              is_muted: "no",
            },
          ],
        },
      ],
    });

    editorStore.file = {
      relPath: "tests/checkout.cases.json",
      name: "checkout.cases.json",
      kind: FileKind.KindCases,
      size: qaseDoc.length,
      text: qaseDoc,
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = qaseDoc;

    render(EditorPane);
    await fireEvent.click(screen.getByRole("button", { name: "Run" }));

    // Collapsed by default: step action not visible yet.
    expect(screen.queryByText("Enter test card")).toBeNull();

    // Expand case inline.
    await fireEvent.click(screen.getByRole("button", { name: /^#201\s+Card payment succeeds$/ }));
    expect(screen.getByText("Enter test card")).toBeTruthy();

    // Open right-hand runner wizard on #201.
    await fireEvent.click(screen.getByRole("button", { name: "Run this case" }));
    const runner = screen.getByRole("complementary", { name: "Test case runner" });
    expect(within(runner).getByText("1 / 2")).toBeTruthy();

    // Mark step 1 passed -> derives case #201 as Passed.
    const stepGroup = within(runner).getByRole("group", { name: "Step 1 status" });
    await fireEvent.click(within(stepGroup).getByRole("button", { name: "Passed" }));
    expect(screen.getByText("1/2 run")).toBeTruthy();

    // Mark overall Failed -> stays on #201 so the user can enter actual behavior / attach screenshots.
    const caseGroup = within(runner).getByRole("group", { name: "Case run status" });
    await fireEvent.click(within(caseGroup).getByRole("button", { name: "Failed" }));
    expect(within(runner).getByText("1 / 2")).toBeTruthy();
    expect(screen.getByText("1 failed")).toBeTruthy();
    expect(within(runner).getByLabelText("Actual behavior / failure note")).toBeTruthy();

    // Mark overall Passed with auto-next -> advances to case #202.
    await fireEvent.click(within(caseGroup).getByRole("button", { name: "Passed" }));
    expect(within(runner).getByText("2 / 2")).toBeTruthy();

    // Source JSON stays pure Qase schema (no run status injected).
    expect(editorStore.draftText).not.toContain('"failed"');
  });

  it("renders TaskTracker, adds a task with priority and subtask, and toggles completion", async () => {
    editorStore.file = {
      relPath: "tasks/sprint.tasks.md",
      name: "sprint.tasks.md",
      kind: FileKind.KindTasks,
      size: 16,
      text: "# Sprint Tasks\n",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = "# Sprint Tasks\n";

    render(EditorPane);
    await fireEvent.input(screen.getByLabelText("New task title"), {
      target: { value: "Verify release notes" },
    });
    const pGroup = screen.getByRole("group", { name: "New task priority" });
    await fireEvent.click(within(pGroup).getByRole("button", { name: "p1" }));
    await fireEvent.click(screen.getByRole("button", { name: "Add" }));
    expect(editorStore.draftText).toContain("- [ ] Verify release notes [priority:: p1]");

    await fireEvent.input(screen.getByLabelText("Add subtask to Verify release notes"), {
      target: { value: "Check Persian RTL" },
    });
    await fireEvent.submit(
      screen.getByLabelText("Add subtask to Verify release notes").closest("form")!,
    );
    expect(editorStore.draftText).toContain("\t- [ ] Check Persian RTL");

    await fireEvent.click(screen.getByLabelText("Mark Verify release notes completed"));
    expect(editorStore.draftText).toContain("- [x] Verify release notes");
  });

  it("renders HtmlViewer with Preview/Code toggle and Open button", async () => {
    editorStore.file = {
      relPath: "reports/summary.html",
      name: "summary.html",
      kind: FileKind.KindHTML,
      size: 40,
      text: "<h1>Hello Report</h1>",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = editorStore.file.text;

    const { container } = render(EditorPane);
    const iframe = container.querySelector("iframe");
    const srcdoc = iframe?.getAttribute("srcdoc") ?? "";
    expect(srcdoc).toContain("/__preview__/reports/");
    expect(srcdoc).toContain("<h1>Hello Report</h1>");
    expect(iframe?.getAttribute("sandbox")).toBe(
      "allow-scripts allow-forms allow-modals allow-popups",
    );
    expect(iframe?.getAttribute("referrerpolicy")).toBe("no-referrer");
    expect(screen.getByRole("button", { name: "Open" })).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "Code" }));
    expect(screen.getByLabelText("Text editor")).toBeTruthy();
  });

  it("handles tab rename and prefix-scoped close without wiping unrelated tabs", () => {
    editorStore.tabs = [
      {
        relPath: "bugs/a.md",
        name: "a.md",
        kind: FileKind.KindMarkdown,
        file: {
          relPath: "bugs/a.md",
          name: "a.md",
          kind: FileKind.KindMarkdown,
          size: 1,
          text: "a",
          dataUrl: "",
          mimeType: "",
        },
        draftText: "a",
        dirty: false,
      },
      {
        relPath: "notes/b.md",
        name: "b.md",
        kind: FileKind.KindMarkdown,
        file: {
          relPath: "notes/b.md",
          name: "b.md",
          kind: FileKind.KindMarkdown,
          size: 1,
          text: "b",
          dataUrl: "",
          mimeType: "",
        },
        draftText: "b",
        dirty: false,
      },
    ];
    editorStore.file = editorStore.tabs[0]!.file;

    editorStore.handleRename("bugs/a.md", "bugs/a-renamed.md");
    expect(editorStore.file?.relPath).toBe("bugs/a-renamed.md");
    expect(editorStore.tabs[0]?.relPath).toBe("bugs/a-renamed.md");

    const fallback = editorStore.closeByPrefix("bugs/a-renamed.md");
    expect(fallback).toBe("notes/b.md");
    expect(editorStore.tabs).toHaveLength(1);
    expect(editorStore.file?.relPath).toBe("notes/b.md");
  });

  it("applies explicit dir=rtl to Persian bullet lists and dir=ltr to English lists", () => {
    editorStore.file = {
      relPath: "notes/rtl.md",
      name: "rtl.md",
      kind: FileKind.KindMarkdown,
      size: 64,
      text: "- مورد اول\n- مورد دوم\n\nEnglish section\n\n- English item\n",
      dataUrl: "",
      mimeType: "",
    };
    editorStore.draftText = editorStore.file.text;

    const { container } = render(EditorPane);
    const lists = container.querySelectorAll(".bv-editor ul");
    expect(lists).toHaveLength(2);
    expect(lists[0]?.getAttribute("dir")).toBe("rtl");
    expect(lists[0]?.querySelector("li")?.getAttribute("dir")).toBe("rtl");
    expect(lists[0]?.querySelector("p")?.getAttribute("dir")).toBe("rtl");
    expect(lists[1]?.getAttribute("dir")).toBe("ltr");
    expect(lists[1]?.querySelector("li")?.getAttribute("dir")).toBe("ltr");
  });
});
