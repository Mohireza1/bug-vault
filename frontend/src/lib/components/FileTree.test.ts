import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";
import { tick } from "svelte";

vi.mock("../../../bindings/bug-vault/internal/services", () => ({
  AppService: {},
  VaultService: {},
}));

import FileTree from "./FileTree.svelte";
import { vaultStore } from "../state/vault.svelte";

describe("FileTree", () => {
  beforeEach(() => {
    vaultStore.activePath = "C:\\Projects\\alpha";
    vaultStore.selectedPath = null;
    vaultStore.expanded = { bugs: true };
    vaultStore.tree = [
      {
        name: "bugs",
        relPath: "bugs",
        isDir: true,
        children: [{ name: "login.md", relPath: "bugs/login.md", isDir: false, children: [] }],
      },
      { name: "README.md", relPath: "README.md", isDir: false, children: [] },
    ];
  });

  it("renders ARIA tree structure and navigates with arrow keys", async () => {
    render(FileTree);

    const tree = screen.getByRole("tree", { name: "Vault files" });
    expect(tree).toBeTruthy();

    const bugsItem = screen.getByRole("treeitem", { name: "bugs" });
    const loginItem = screen.getByRole("treeitem", { name: "login.md" });

    bugsItem.focus();
    expect(bugsItem.getAttribute("aria-expanded")).toBe("true");

    await fireEvent.keyDown(bugsItem, { key: "ArrowDown" });
    expect(document.activeElement).toBe(loginItem);
    expect(vaultStore.selectedPath).toBe("bugs/login.md");

    await fireEvent.keyDown(loginItem, { key: "ArrowLeft" });
    expect(document.activeElement).toBe(bugsItem);

    await fireEvent.keyDown(bugsItem, { key: "ArrowLeft" });
    expect(vaultStore.expanded.bugs).toBe(false);
  });

  it("renames the focused item with F2", async () => {
    const renameSpy = vi.spyOn(vaultStore, "renameEntry").mockResolvedValue(true);
    render(FileTree);

    const loginItem = screen.getByRole("treeitem", { name: "login.md" });
    loginItem.focus();
    await fireEvent.keyDown(loginItem, { key: "F2" });
    await tick();

    const input = screen.getByLabelText("Rename login.md");
    await fireEvent.input(input, { target: { value: "auth.md" } });
    await fireEvent.keyDown(input, { key: "Enter" });

    expect(renameSpy).toHaveBeenCalledWith("bugs/login.md", "auth.md");
    renameSpy.mockRestore();
  });

  it("confirms and deletes the focused item with Delete", async () => {
    const deleteSpy = vi.spyOn(vaultStore, "deleteEntry").mockResolvedValue(true);
    render(FileTree);

    const readmeItem = screen.getByRole("treeitem", { name: "README.md" });
    readmeItem.focus();
    await fireEvent.keyDown(readmeItem, { key: "Delete" });
    await tick();

    await fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    expect(deleteSpy).toHaveBeenCalledWith("README.md");
    deleteSpy.mockRestore();
  });

  it("opens context menu on right-click for folders and files", async () => {
    render(FileTree);

    const bugsItem = screen.getByRole("treeitem", { name: "bugs" });
    await fireEvent.contextMenu(bugsItem, { clientX: 80, clientY: 100 });
    const folderMenu = screen.getByRole("menu", { name: "File tree actions" });
    expect(folderMenu).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /New file/ })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /New folder/ })).toBeTruthy();

    await fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("menu", { name: "File tree actions" })).toBeNull();

    const readmeItem = screen.getByRole("treeitem", { name: "README.md" });
    await fireEvent.contextMenu(readmeItem, { clientX: 80, clientY: 140 });
    expect(screen.getByRole("menuitem", { name: /^Open$/ })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /Open in Explorer/ })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /Copy path/ })).toBeTruthy();
  });

  it("renders linked sources and copies all source paths in bulk", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.assign(navigator, { clipboard: { writeText } });

    vaultStore.sources = [
      { id: "web", name: "web", path: "C:\\repos\\web", isDir: true, missing: false, children: [] },
      { id: "api", name: "api", path: "D:\\repos\\api", isDir: true, missing: false, children: [] },
    ];

    render(FileTree);
    expect(screen.getByRole("treeitem", { name: "web" })).toBeTruthy();
    expect(screen.getByRole("treeitem", { name: "api" })).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "Copy all source paths" }));
    expect(writeText).toHaveBeenCalledWith("C:\\repos\\web\nD:\\repos\\api");

    vaultStore.sources = [];
  });

  it("quick-adds supported file types with auto-appended extension", async () => {
    const createSpy = vi.spyOn(vaultStore, "createFile").mockResolvedValue(true);
    render(FileTree);

    await fireEvent.click(screen.getByRole("button", { name: "New file" }));
    expect(screen.getByRole("menu", { name: "New file type" })).toBeTruthy();
    await fireEvent.click(screen.getByRole("menuitem", { name: /Bug tracker/ }));

    const input = screen.getByLabelText("New file name");
    await fireEvent.input(input, { target: { value: "checkout" } });
    await fireEvent.keyDown(input, { key: "Enter" });

    expect(createSpy).toHaveBeenCalledWith("checkout.bugs.md", "# Bug Tracker\n");
    createSpy.mockRestore();
  });

  it("quick-adds Playwright (Python) with test_ prefix and .py extension", async () => {
    const createSpy = vi.spyOn(vaultStore, "createFile").mockResolvedValue(true);
    render(FileTree);

    await fireEvent.click(screen.getByRole("button", { name: "New file" }));
    await fireEvent.click(screen.getByRole("menuitem", { name: /Playwright \(Python\)/ }));

    const input = screen.getByLabelText("New file name");
    await fireEvent.input(input, { target: { value: "login" } });
    await fireEvent.keyDown(input, { key: "Enter" });

    expect(createSpy).toHaveBeenCalledWith(
      "test_login.py",
      expect.stringContaining("def test_example"),
    );
    createSpy.mockRestore();
  });

  it("resizes the Sources panel with keyboard controls", async () => {
    render(FileTree);
    const handle = screen.getByRole("button", { name: "Resize sources panel" });
    expect(handle).toBeTruthy();
    await fireEvent.keyDown(handle, { key: "ArrowUp" });
    await fireEvent.keyDown(handle, { key: "ArrowDown" });
  });
});
