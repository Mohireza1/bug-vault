import { beforeEach, describe, expect, it, vi } from "vitest";
import { FileKind, VaultService, type FileContent } from "../ipc";
import { editorStore } from "./editor.svelte";

function makeFile(relPath: string, text: string): FileContent {
  return {
    relPath,
    name: relPath.split("/").pop() ?? relPath,
    kind: FileKind.KindMarkdown,
    size: text.length,
    text,
    dataUrl: "",
    mimeType: "text/markdown",
  };
}

describe("editorStore external file updates", () => {
  beforeEach(() => {
    editorStore.close();
    vi.restoreAllMocks();
    vi.spyOn(VaultService, "WatchFiles").mockResolvedValue();
  });

  it("reloads a clean open file asynchronously and bumps externalVersion", async () => {
    const readSpy = vi
      .spyOn(VaultService, "ReadFile")
      .mockResolvedValueOnce(makeFile("notes.md", "initial"))
      .mockResolvedValueOnce(makeFile("notes.md", "from external tool"));

    await editorStore.open("notes.md");
    const prevVersion = editorStore.externalVersion;
    expect(editorStore.draftText).toBe("initial");

    await editorStore.handleExternalChange("notes.md", false);

    expect(readSpy).toHaveBeenCalledTimes(2);
    expect(editorStore.draftText).toBe("from external tool");
    expect(editorStore.dirty).toBe(false);
    expect(editorStore.externalConflict).toBeNull();
    expect(editorStore.externalVersion).toBe(prevVersion + 1);
  });

  it("preserves unsaved edits and sets externalConflict when dirty", async () => {
    vi.spyOn(VaultService, "ReadFile")
      .mockResolvedValueOnce(makeFile("notes.md", "initial"))
      .mockResolvedValueOnce(makeFile("notes.md", "external version"));

    await editorStore.open("notes.md");
    editorStore.updateText("my local unsaved edit");

    await editorStore.handleExternalChange("notes.md", false);

    expect(editorStore.draftText).toBe("my local unsaved edit");
    expect(editorStore.dirty).toBe(true);
    expect(editorStore.externalConflict).toContain("changed on disk");

    await editorStore.reloadCurrent();
    expect(editorStore.draftText).toBe("external version");
    expect(editorStore.dirty).toBe(false);
    expect(editorStore.externalConflict).toBeNull();
  });

  it("reports external deletion without closing the tab", async () => {
    vi.spyOn(VaultService, "ReadFile").mockResolvedValueOnce(makeFile("notes.md", "initial"));

    await editorStore.open("notes.md");
    await editorStore.handleExternalChange("notes.md", true);

    expect(editorStore.file?.relPath).toBe("notes.md");
    expect(editorStore.externalConflict).toContain("removed externally");
  });
});
