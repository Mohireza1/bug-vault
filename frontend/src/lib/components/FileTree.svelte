<script lang="ts">
  import { onMount } from "svelte";
  import { uiStore } from "../state/ui.svelte";
  import { vaultStore } from "../state/vault.svelte";
  import { editorStore } from "../state/editor.svelte";
  import { standardsStore } from "../state/standards.svelte";
  import { QASE_STARTER_JSON } from "../editor/qase";
  import FileTreeNode from "./FileTreeNode.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";

  let pendingTreeRefresh = $state(false);
  let lastFocusRefreshAt = 0;

  onMount(() => {
    const silentRefresh = (): void => {
      if (document.visibilityState !== "visible") return;
      if (!vaultStore.activePath) return;
      const now = Date.now();
      if (now - lastFocusRefreshAt < 1000) return;
      lastFocusRefreshAt = now;
      if (creatingKind || pendingAction) {
        pendingTreeRefresh = true;
        return;
      }
      void vaultStore.refreshTree(true);
    };
    window.addEventListener("focus", silentRefresh);
    document.addEventListener("visibilitychange", silentRefresh);
    return () => {
      window.removeEventListener("focus", silentRefresh);
      document.removeEventListener("visibilitychange", silentRefresh);
    };
  });

  // Safety guard: if pendingAction targeted a node that isn't mounted (e.g. a
  // collapsed folder or source item), clear it on the next frame so it cannot
  // permanently block tree refreshes.
  $effect(() => {
    if (!pendingAction) return;
    const action = pendingAction;
    const id = requestAnimationFrame(() => {
      if (pendingAction === action) {
        pendingAction = null;
      }
    });
    return () => cancelAnimationFrame(id);
  });

  $effect(() => {
    if (!creatingKind && !pendingAction && pendingTreeRefresh && vaultStore.activePath) {
      pendingTreeRefresh = false;
      void vaultStore.refreshTree(true);
    }
  });

  let creatingKind = $state<"file" | "folder" | null>(null);
  let createPrefix = $state<string>("");
  let createExt = $state<string>("");
  let createStarter = $state<string>("");
  let createValue = $state("");
  let createInput = $state<HTMLInputElement | null>(null);
  let treeEl = $state<HTMLElement | null>(null);
  let quickAddMenu = $state<{ x: number; y: number } | null>(null);
  let resizingSources = $state(false);
  let resizeStartY = 0;
  let resizeStartHeight = 0;

  function startSourcesResize(e: MouseEvent): void {
    if (e.button !== 0) return;
    e.preventDefault();
    resizingSources = true;
    resizeStartY = e.clientY;
    resizeStartHeight = uiStore.sourcesHeight;
  }

  function handleSourcesMove(e: MouseEvent): void {
    if (!resizingSources) return;
    if ((e.buttons & 1) === 0) {
      resizingSources = false;
      return;
    }
    const scale = uiStore.scale || 1;
    const delta = (resizeStartY - e.clientY) / scale;
    uiStore.setSourcesHeight(resizeStartHeight + delta);
  }

  function stopSourcesResize(): void {
    resizingSources = false;
  }

  let pendingAction = $state<{
    path: string;
    kind: "rename" | "delete" | "create-file" | "create-folder";
  } | null>(null);

  let ctxMenu = $state<{
    x: number;
    y: number;
    path: string | null;
    isDir: boolean;
    area: "tree" | "sources";
  } | null>(null);

  const firstPath = $derived(vaultStore.tree[0]?.relPath ?? null);

  $effect(() => {
    if (creatingKind && createInput) {
      createInput.focus();
    }
  });

  function startCreate(kind: "file" | "folder", ext = "", prefix = "", starter = ""): void {
    createValue = "";
    createExt = ext;
    createPrefix = prefix;
    createStarter = starter;
    creatingKind = kind;
  }

  function openQuickAdd(e: MouseEvent): void {
    e.stopPropagation();
    if (quickAddMenu) {
      quickAddMenu = null;
      return;
    }
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    quickAddMenu = { x: rect.left, y: rect.bottom + 4 };
  }

  const PW_TS_STARTER = `import { test, expect } from '@playwright/test';

test.describe('Suite', () => {
  test('should work @smoke', async ({ page }) => {
    await page.goto('https://example.com');
    await expect(page).toHaveTitle(/Example/);
  });
});
`;

  const PW_PY_STARTER = `from playwright.sync_api import Page, expect


def test_example(page: Page) -> None:
    """Describe what this test verifies."""
    page.goto("https://example.com")
    expect(page).to_have_title("Example Domain")
`;

  const JMX_STARTER = `<?xml version="1.0" encoding="UTF-8"?>
<jmeterTestPlan version="1.2" properties="5.0" jmeter="5.6.3">
  <hashTree>
    <TestPlan testname="Load Test Plan" enabled="true"/>
    <hashTree>
      <ThreadGroup testname="Virtual Users" enabled="true">
        <stringProp name="ThreadGroup.num_threads">10</stringProp>
        <stringProp name="ThreadGroup.ramp_time">5</stringProp>
        <elementProp name="ThreadGroup.main_controller">
          <stringProp name="LoopController.loops">1</stringProp>
        </elementProp>
      </ThreadGroup>
      <hashTree>
        <HTTPSamplerProxy testname="Home Page" enabled="true">
          <stringProp name="HTTPSampler.protocol">https</stringProp>
          <stringProp name="HTTPSampler.domain">example.com</stringProp>
          <stringProp name="HTTPSampler.path">/</stringProp>
          <stringProp name="HTTPSampler.method">GET</stringProp>
        </HTTPSamplerProxy>
        <hashTree/>
      </hashTree>
    </hashTree>
  </hashTree>
</jmeterTestPlan>
`;

  const quickAddItems = $derived.by((): MenuItem[] => [
    {
      kind: "action",
      label: "Bug tracker",
      icon: "file",
      shortcut: ".bugs.md",
      onSelect: () => startCreate("file", ".bugs.md", "", "# Bug Tracker\n"),
    },
    {
      kind: "action",
      label: "Task list",
      icon: "task",
      shortcut: ".tasks.md",
      onSelect: () => startCreate("file", ".tasks.md", "", "# Tasks\n"),
    },
    {
      kind: "action",
      label: "Test cases (Qase)",
      icon: "task",
      shortcut: ".cases.json",
      onSelect: () => startCreate("file", ".cases.json", "", QASE_STARTER_JSON),
    },
    {
      kind: "action",
      label: "Markdown note",
      icon: "file",
      shortcut: ".md",
      onSelect: () => startCreate("file", ".md"),
    },
    { kind: "separator" },
    {
      kind: "action",
      label: "Playwright (TS)",
      icon: "codeBlock",
      shortcut: ".spec.ts",
      onSelect: () => startCreate("file", ".spec.ts", "", PW_TS_STARTER),
    },
    {
      kind: "action",
      label: "Playwright (Python)",
      icon: "codeBlock",
      shortcut: "test_*.py",
      onSelect: () => startCreate("file", ".py", "test_", PW_PY_STARTER),
    },
    {
      kind: "action",
      label: "JMeter plan",
      icon: "codeBlock",
      shortcut: ".jmx",
      onSelect: () => startCreate("file", ".jmx", "", JMX_STARTER),
    },
    { kind: "separator" },
    {
      kind: "action",
      label: "TypeScript",
      icon: "code",
      shortcut: ".ts",
      onSelect: () => startCreate("file", ".ts"),
    },
    {
      kind: "action",
      label: "Python",
      icon: "code",
      shortcut: ".py",
      onSelect: () => startCreate("file", ".py"),
    },
    {
      kind: "action",
      label: "Plain text",
      icon: "text",
      shortcut: ".txt",
      onSelect: () => startCreate("file", ".txt"),
    },
    {
      kind: "action",
      label: "JSON",
      icon: "code",
      shortcut: ".json",
      onSelect: () => startCreate("file", ".json"),
    },
    {
      kind: "action",
      label: "YAML",
      icon: "code",
      shortcut: ".yml",
      onSelect: () => startCreate("file", ".yml"),
    },
  ]);

  async function commitCreate(): Promise<void> {
    const kind = creatingKind;
    const ext = createExt;
    const prefix = createPrefix;
    const starter = createStarter;
    if (!kind) return;
    let name = createValue.trim();
    creatingKind = null;
    createExt = "";
    createPrefix = "";
    createStarter = "";
    if (!name) return;
    if (kind === "file") {
      if (prefix && !name.startsWith(prefix)) {
        name = prefix + name;
      }
      if (ext && !name.toLowerCase().endsWith(ext.toLowerCase())) {
        name = name + ext;
      }
      await vaultStore.createFile(name, starter);
    } else {
      await vaultStore.createFolder(name);
    }
  }

  function handleCreateKey(e: KeyboardEvent): void {
    if (e.key === "Enter") {
      void commitCreate();
    } else if (e.key === "Escape") {
      creatingKind = null;
    }
  }

  function getVisibleItems(): HTMLButtonElement[] {
    if (!treeEl) return [];
    return Array.from(treeEl.querySelectorAll<HTMLButtonElement>("button[data-tree-path]"));
  }

  function focusItem(btn: HTMLButtonElement | undefined): void {
    if (!btn) return;
    const path = btn.dataset.treePath;
    if (path) {
      vaultStore.selectNode(path);
    }
    btn.focus();
  }

  function parentDirOf(relPath: string): string {
    const slash = relPath.lastIndexOf("/");
    return slash > 0 ? relPath.slice(0, slash) : "";
  }

  function handleTreeKey(e: KeyboardEvent): void {
    if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) return;

    const items = getVisibleItems();
    if (items.length === 0) return;

    const active = document.activeElement as HTMLButtonElement | null;
    const idx = active ? items.indexOf(active) : -1;
    const current = idx >= 0 ? items[idx] : undefined;
    const currentPath = current?.dataset.treePath;
    const isDir = current?.dataset.treeDir === "true";

    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      const key = e.key.toLowerCase();
      if (key === "c" && currentPath && !currentPath.startsWith("@src/")) {
        e.preventDefault();
        vaultStore.copyEntry(currentPath);
        return;
      }
      if (key === "x" && currentPath && !currentPath.startsWith("@src/")) {
        e.preventDefault();
        vaultStore.cutEntry(currentPath);
        return;
      }
      if (key === "v" && vaultStore.clipboard) {
        if (currentPath?.startsWith("@src/")) return;
        e.preventDefault();
        const destDir = !currentPath ? "" : isDir ? currentPath : parentDirOf(currentPath);
        void vaultStore.pasteEntry(destDir);
        return;
      }
    }

    switch (e.key) {
      case "ArrowDown":
        e.preventDefault();
        focusItem(items[Math.min(items.length - 1, idx + 1)]);
        break;
      case "ArrowUp":
        e.preventDefault();
        focusItem(items[Math.max(0, idx <= 0 ? 0 : idx - 1)]);
        break;
      case "Home":
        e.preventDefault();
        focusItem(items[0]);
        break;
      case "End":
        e.preventDefault();
        focusItem(items[items.length - 1]);
        break;
      case "ArrowRight":
        if (!currentPath || !isDir) return;
        e.preventDefault();
        if (!vaultStore.expanded[currentPath]) {
          vaultStore.toggleDir(currentPath);
        } else {
          focusItem(items[idx + 1]);
        }
        break;
      case "ArrowLeft": {
        if (!currentPath) return;
        e.preventDefault();
        if (isDir && vaultStore.expanded[currentPath]) {
          vaultStore.toggleDir(currentPath);
        } else {
          const slash = currentPath.lastIndexOf("/");
          if (slash > 0) {
            const parentPath = currentPath.slice(0, slash);
            const parentBtn = items.find((b) => b.dataset.treePath === parentPath);
            focusItem(parentBtn);
          }
        }
        break;
      }
      case "F2":
        if (!currentPath) return;
        e.preventDefault();
        pendingAction = { path: currentPath, kind: "rename" };
        break;
      case "Delete":
        if (!currentPath) return;
        e.preventDefault();
        pendingAction = { path: currentPath, kind: "delete" };
        break;
    }
  }

  function clearPendingAction(): void {
    pendingAction = null;
  }

  function handleTreeContextMenu(e: MouseEvent): void {
    if (!vaultStore.activePath) return;
    e.preventDefault();
    const target = (e.target as HTMLElement | null)?.closest<HTMLElement>("[data-tree-path]");
    const path = target?.dataset.treePath ?? null;
    const isDir = target?.dataset.treeDir === "true";
    if (path) {
      vaultStore.selectNode(path, false);
    }
    ctxMenu = { x: e.clientX, y: e.clientY, path, isDir, area: "tree" };
  }

  function handleSourcesContextMenu(e: MouseEvent): void {
    if (!vaultStore.activePath) return;
    e.preventDefault();
    const target = (e.target as HTMLElement | null)?.closest<HTMLElement>("[data-tree-path]");
    const path = target?.dataset.treePath ?? null;
    const isDir = target?.dataset.treeDir === "true";
    if (path) {
      vaultStore.selectNode(path, false);
    }
    ctxMenu = { x: e.clientX, y: e.clientY, path, isDir, area: "sources" };
  }

  function joinOsPath(base: string, rel: string): string {
    const sep = base.includes("\\") ? "\\" : "/";
    const cleanBase = base.replace(/[\\/]+$/, "");
    const cleanRel = rel.replace(/^[\\/]+/, "").replace(/[\\/]+/g, sep);
    return cleanRel ? `${cleanBase}${sep}${cleanRel}` : cleanBase;
  }

  function resolveFullPath(targetPath: string): string {
    if (targetPath.startsWith("@src/")) {
      const rest = targetPath.slice("@src/".length);
      const slash = rest.indexOf("/");
      const id = slash === -1 ? rest : rest.slice(0, slash);
      const sub = slash === -1 ? "" : rest.slice(slash + 1);
      const srcObj = vaultStore.sources.find((s) => s.id === id);
      if (srcObj) {
        return sub ? joinOsPath(srcObj.path, sub) : srcObj.path;
      }
      return targetPath;
    }
    return vaultStore.activePath ? joinOsPath(vaultStore.activePath, targetPath) : targetPath;
  }

  function copyPath(text: string): void {
    void navigator.clipboard.writeText(text).catch(() => {});
  }

  function sourceRootId(virtualPath: string): string | null {
    if (!virtualPath.startsWith("@src/")) return null;
    const rest = virtualPath.slice("@src/".length);
    if (!rest || rest.includes("/")) return null;
    return rest;
  }

  const treeMenuItems = $derived.by((): MenuItem[] => {
    const m = ctxMenu;
    if (!m) return [];
    if (!m.path) {
      if (m.area === "sources") {
        return [
          {
            kind: "action",
            label: "Link source file",
            icon: "file",
            onSelect: () => void vaultStore.addSourceFile(),
          },
          {
            kind: "action",
            label: "Link source folder",
            icon: "folder",
            onSelect: () => void vaultStore.addSource(),
          },
          { kind: "separator" },
          {
            kind: "action",
            label: "Copy all source paths",
            icon: "copy",
            disabled: vaultStore.sources.length === 0,
            onSelect: () => void vaultStore.copyAllSourcePaths(),
          },
          {
            kind: "action",
            label: "Expand all",
            icon: "folder",
            disabled: vaultStore.sources.length === 0,
            onSelect: () => vaultStore.expandAllSources(),
          },
          {
            kind: "action",
            label: "Collapse all",
            icon: "clear",
            disabled: vaultStore.sources.length === 0,
            onSelect: () => vaultStore.collapseAllSources(),
          },
          { kind: "separator" },
          {
            kind: "action",
            label: "Refresh",
            icon: "refresh",
            onSelect: () => void vaultStore.refreshTree(),
          },
        ];
      }
      return [
        { kind: "action", label: "New file", icon: "file", onSelect: () => startCreate("file") },
        {
          kind: "action",
          label: "New folder",
          icon: "folder",
          onSelect: () => startCreate("folder"),
        },
        ...(vaultStore.clipboard
          ? [
              { kind: "separator" as const },
              {
                kind: "action" as const,
                label: "Paste",
                icon: "paste" as const,
                shortcut: "Ctrl+V",
                onSelect: () => void vaultStore.pasteEntry(""),
              },
            ]
          : []),
        { kind: "separator" },
        {
          kind: "action",
          label: "Open in Explorer",
          icon: "folder",
          onSelect: () => void vaultStore.openInExplorer(""),
        },
        {
          kind: "action",
          label: "Select vault location…",
          icon: "folder",
          onSelect: () => void vaultStore.openExisting(),
        },
        {
          kind: "action",
          label: "Expand all",
          icon: "folder",
          disabled: vaultStore.tree.length === 0,
          onSelect: () => vaultStore.expandAllTree(),
        },
        {
          kind: "action",
          label: "Collapse all",
          icon: "clear",
          disabled: vaultStore.tree.length === 0,
          onSelect: () => vaultStore.collapseAllTree(),
        },
        { kind: "separator" },
        {
          kind: "action",
          label: "Refresh",
          icon: "refresh",
          onSelect: () => void vaultStore.refreshTree(),
        },
      ];
    }
    const targetPath = m.path;
    if (targetPath.startsWith("@src/")) {
      const rootId = sourceRootId(targetPath);
      const srcObj = rootId ? vaultStore.sources.find((s) => s.id === rootId) : null;
      const fullPath = resolveFullPath(targetPath);
      if (m.isDir) {
        const items: MenuItem[] = [
          {
            kind: "action",
            label: "Open in Explorer",
            icon: "folder",
            disabled: !!srcObj?.missing,
            onSelect: () => void vaultStore.openInExplorer(targetPath),
          },
          {
            kind: "action",
            label: "Copy path",
            icon: "copy",
            onSelect: () => copyPath(fullPath),
          },
          {
            kind: "action",
            label: "Refresh",
            icon: "refresh",
            onSelect: () => void vaultStore.refreshTree(),
          },
        ];
        if (rootId) {
          items.push(
            { kind: "separator" },
            {
              kind: "action",
              label: "Unlink source",
              icon: "trash",
              danger: true,
              onSelect: () => void vaultStore.removeSource(rootId),
            },
          );
        }
        return items;
      }
      const items: MenuItem[] = [
        {
          kind: "action",
          label: "Open",
          icon: "open",
          disabled: !!srcObj?.missing,
          onSelect: () => {
            vaultStore.selectNode(targetPath);
            standardsStore.viewOpen = false;
            void editorStore.open(targetPath);
          },
        },
        {
          kind: "action",
          label: "Open in Explorer",
          icon: "folder",
          disabled: !!srcObj?.missing,
          onSelect: () => void vaultStore.openInExplorer(targetPath),
        },
        { kind: "action", label: "Copy path", icon: "copy", onSelect: () => copyPath(fullPath) },
      ];
      if (rootId) {
        items.push(
          { kind: "separator" },
          {
            kind: "action",
            label: "Unlink source",
            icon: "trash",
            danger: true,
            onSelect: () => void vaultStore.removeSource(rootId),
          },
        );
      }
      return items;
    }
    if (m.isDir) {
      return [
        {
          kind: "action",
          label: "New file",
          icon: "file",
          onSelect: () => (pendingAction = { path: targetPath, kind: "create-file" }),
        },
        {
          kind: "action",
          label: "New folder",
          icon: "folder",
          onSelect: () => (pendingAction = { path: targetPath, kind: "create-folder" }),
        },
        { kind: "separator" },
        {
          kind: "action",
          label: "Cut",
          icon: "cut",
          shortcut: "Ctrl+X",
          onSelect: () => vaultStore.cutEntry(targetPath),
        },
        {
          kind: "action",
          label: "Copy",
          icon: "copy",
          shortcut: "Ctrl+C",
          onSelect: () => vaultStore.copyEntry(targetPath),
        },
        {
          kind: "action",
          label: "Paste",
          icon: "paste",
          shortcut: "Ctrl+V",
          disabled: !vaultStore.clipboard,
          onSelect: () => void vaultStore.pasteEntry(targetPath),
        },
        { kind: "separator" },
        {
          kind: "action",
          label: "Open in Explorer",
          icon: "folder",
          onSelect: () => void vaultStore.openInExplorer(targetPath),
        },
        {
          kind: "action",
          label: "Copy path",
          icon: "copy",
          onSelect: () => copyPath(resolveFullPath(targetPath)),
        },
        {
          kind: "action",
          label: "Copy relative path",
          icon: "copy",
          onSelect: () => copyPath(targetPath),
        },
        {
          kind: "action",
          label: "Add to sources",
          icon: "plus",
          onSelect: () => void vaultStore.addSource(resolveFullPath(targetPath)),
        },
        {
          kind: "action",
          label: "Add to .gitignore",
          icon: "ignore",
          onSelect: () => void vaultStore.addToGitignore(targetPath),
        },
        { kind: "separator" },
        {
          kind: "action",
          label: "Rename",
          icon: "rename",
          shortcut: "F2",
          onSelect: () => (pendingAction = { path: targetPath, kind: "rename" }),
        },
        {
          kind: "action",
          label: "Refresh",
          icon: "refresh",
          onSelect: () => void vaultStore.refreshTree(),
        },
        { kind: "separator" },
        {
          kind: "action",
          label: "Delete",
          icon: "trash",
          shortcut: "Del",
          danger: true,
          onSelect: () => (pendingAction = { path: targetPath, kind: "delete" }),
        },
      ];
    }
    return [
      {
        kind: "action",
        label: "Open",
        icon: "open",
        onSelect: () => {
          vaultStore.selectNode(targetPath);
          standardsStore.viewOpen = false;
          void editorStore.open(targetPath);
        },
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Cut",
        icon: "cut",
        shortcut: "Ctrl+X",
        onSelect: () => vaultStore.cutEntry(targetPath),
      },
      {
        kind: "action",
        label: "Copy",
        icon: "copy",
        shortcut: "Ctrl+C",
        onSelect: () => vaultStore.copyEntry(targetPath),
      },
      {
        kind: "action",
        label: "Paste",
        icon: "paste",
        shortcut: "Ctrl+V",
        disabled: !vaultStore.clipboard,
        onSelect: () => void vaultStore.pasteEntry(parentDirOf(targetPath)),
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Open in Explorer",
        icon: "folder",
        onSelect: () => void vaultStore.openInExplorer(targetPath),
      },
      {
        kind: "action",
        label: "Copy path",
        icon: "copy",
        onSelect: () => copyPath(resolveFullPath(targetPath)),
      },
      {
        kind: "action",
        label: "Copy relative path",
        icon: "copy",
        onSelect: () => copyPath(targetPath),
      },
      {
        kind: "action",
        label: "Add to sources",
        icon: "plus",
        onSelect: () => void vaultStore.addSource(resolveFullPath(targetPath)),
      },
      {
        kind: "action",
        label: "Add to .gitignore",
        icon: "ignore",
        onSelect: () => void vaultStore.addToGitignore(targetPath),
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Rename",
        icon: "rename",
        shortcut: "F2",
        onSelect: () => (pendingAction = { path: targetPath, kind: "rename" }),
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Delete",
        icon: "trash",
        shortcut: "Del",
        danger: true,
        onSelect: () => (pendingAction = { path: targetPath, kind: "delete" }),
      },
    ];
  });
</script>

<svelte:window
  onmousemove={handleSourcesMove}
  onmouseup={stopSourcesResize}
  onblur={stopSourcesResize}
/>

<div class="flex min-h-0 flex-1 flex-col {resizingSources ? 'cursor-row-resize' : ''}">
  <div class="flex items-center justify-between px-3 pt-2.5 pb-1">
    <span class="text-[11px] font-medium text-subtle">Explorer</span>
    <div class="flex items-center gap-0.5">
      <button
        type="button"
        onclick={openQuickAdd}
        class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text disabled:opacity-40"
        title="New file"
        aria-label="New file"
        aria-haspopup="menu"
        disabled={!vaultStore.activePath}
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z" />
          <path d="M14 2v6h6M12 12v6M9 15h6" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => startCreate("folder")}
        class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text disabled:opacity-40"
        title="New folder"
        aria-label="New folder"
        disabled={!vaultStore.activePath}
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
          <path d="M12 11v4M10 13h4" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => vaultStore.expandAllTree()}
        class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text disabled:opacity-40"
        title="Expand all folders"
        aria-label="Expand all folders"
        disabled={!vaultStore.activePath || vaultStore.tree.length === 0}
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m7 15 5 5 5-5" />
          <path d="m7 9 5-5 5 5" />
        </svg>
      </button>
      <button
        type="button"
        onclick={() => vaultStore.collapseAllTree()}
        class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text disabled:opacity-40"
        title="Collapse all folders"
        aria-label="Collapse all folders"
        disabled={!vaultStore.activePath || vaultStore.tree.length === 0}
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m7 20 5-5 5 5" />
          <path d="m7 4 5 5 5-5" />
        </svg>
      </button>
    </div>
  </div>

  <div
    bind:this={treeEl}
    role="tree"
    aria-label="Vault files"
    tabindex="-1"
    onkeydown={handleTreeKey}
    oncontextmenu={handleTreeContextMenu}
    class="min-h-0 flex-1 overflow-y-auto px-1.5 pb-2"
  >
    {#if creatingKind}
      <div class="px-1.5 py-0.5">
        <input
          bind:this={createInput}
          bind:value={createValue}
          onblur={commitCreate}
          onkeydown={handleCreateKey}
          placeholder={creatingKind === "file"
            ? createExt
              ? `${createPrefix}name${createExt}`
              : "note.md"
            : "folder"}
          class="h-5 w-full rounded border border-accent bg-bg px-1.5 text-[12.5px] text-text outline-none"
          aria-label="New {creatingKind} name"
        />
      </div>
    {/if}

    {#if !vaultStore.activePath}
      <p class="px-2 py-3 text-[12px] text-subtle">No vault open.</p>
    {:else if vaultStore.tree.length === 0 && !creatingKind}
      <p class="px-2 py-3 text-[12px] text-subtle">Empty vault.</p>
    {:else}
      {#each vaultStore.tree as node (node.relPath)}
        <FileTreeNode
          {node}
          depth={0}
          tabbablePath={vaultStore.selectedPath ?? firstPath}
          {pendingAction}
          onActionConsumed={clearPendingAction}
        />
      {/each}
    {/if}
  </div>

  {#if vaultStore.activePath}
    {#if !uiStore.sourcesCollapsed}
      <!-- Draggable & keyboard-accessible Sources panel divider -->
      <button
        type="button"
        aria-label="Resize sources panel"
        onmousedown={startSourcesResize}
        onkeydown={(e) => {
          if (e.key === "ArrowUp") {
            e.preventDefault();
            uiStore.setSourcesHeight(uiStore.sourcesHeight + 16);
          } else if (e.key === "ArrowDown") {
            e.preventDefault();
            uiStore.setSourcesHeight(uiStore.sourcesHeight - 16);
          }
        }}
        class="h-1 shrink-0 cursor-row-resize border-t border-border bg-transparent p-0 transition-colors hover:bg-accent/50 {resizingSources
          ? 'bg-accent'
          : ''}"
      ></button>
    {/if}

    <div
      class="flex min-h-0 shrink-0 flex-col px-1.5 pt-1 pb-1.5 {uiStore.sourcesCollapsed
        ? 'border-t border-border'
        : 'max-h-[50%]'}"
      style={uiStore.sourcesCollapsed ? undefined : `height: ${uiStore.sourcesHeight}px`}
      oncontextmenu={handleSourcesContextMenu}
      role="region"
      aria-label="Sources"
    >
      <div
        class="flex shrink-0 items-center justify-between px-1.5 {uiStore.sourcesCollapsed
          ? ''
          : 'pb-1'}"
      >
        <button
          type="button"
          onclick={() => uiStore.toggleSourcesCollapsed()}
          aria-expanded={!uiStore.sourcesCollapsed}
          class="flex min-w-0 flex-1 items-center gap-1 rounded py-0.5 text-left text-[11px] font-medium text-subtle transition-colors hover:text-text"
        >
          <svg
            class="h-3 w-3 shrink-0 transition-transform {uiStore.sourcesCollapsed
              ? ''
              : 'rotate-90'}"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="m9 18 6-6-6-6" />
          </svg>
          <span>Sources</span>
        </button>
        <div class="flex items-center gap-0.5">
          {#if !uiStore.sourcesCollapsed}
            <button
              type="button"
              onclick={() => vaultStore.expandAllSources()}
              disabled={vaultStore.sources.length === 0}
              class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text disabled:opacity-35"
              title="Expand all sources"
              aria-label="Expand all sources"
            >
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.6"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="m7 15 5 5 5-5" />
                <path d="m7 9 5-5 5 5" />
              </svg>
            </button>
            <button
              type="button"
              onclick={() => vaultStore.collapseAllSources()}
              disabled={vaultStore.sources.length === 0}
              class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text disabled:opacity-35"
              title="Collapse all sources"
              aria-label="Collapse all sources"
            >
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.6"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="m7 20 5-5 5 5" />
                <path d="m7 4 5 5 5-5" />
              </svg>
            </button>
          {/if}
          <button
            type="button"
            onclick={() => void vaultStore.copyAllSourcePaths()}
            disabled={vaultStore.sources.length === 0}
            class="rounded p-1 transition-colors hover:bg-hover disabled:opacity-35 {vaultStore.sourcesCopied
              ? 'text-h2'
              : 'text-subtle hover:text-text'}"
            title={vaultStore.sourcesCopied ? "Copied all source paths" : "Copy all source paths"}
            aria-label="Copy all source paths"
          >
            {#if vaultStore.sourcesCopied}
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M20 6 9 17l-5-5" />
              </svg>
            {:else}
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.6"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <rect x="9" y="9" width="13" height="13" rx="2" />
                <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
              </svg>
            {/if}
          </button>
          <button
            type="button"
            onclick={() => void vaultStore.addSourceFile()}
            class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text"
            title="Link source file"
            aria-label="Link source file"
          >
            <svg
              class="h-3.5 w-3.5"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.6"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z" />
              <path d="M14 2v4a2 2 0 0 0 2 2h4" />
            </svg>
          </button>
          <button
            type="button"
            onclick={() => void vaultStore.addSource()}
            class="rounded p-1 text-subtle transition-colors hover:bg-hover hover:text-text"
            title="Link source folder"
            aria-label="Link source folder"
          >
            <svg
              class="h-3.5 w-3.5"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="1.6"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path
                d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"
              />
            </svg>
          </button>
        </div>
      </div>

      {#if !uiStore.sourcesCollapsed}
        <div class="min-h-0 flex-1 overflow-y-auto">
          {#if vaultStore.sources.length === 0}
            <p class="px-2 py-1 text-[11.5px] text-subtle">No linked sources.</p>
          {:else}
            {#each vaultStore.sources as src (src.id)}
              {@const key = `@src/${src.id}`}
              {@const isOpen = !!vaultStore.expanded[key]}
              <div role="none">
                <div
                  class="group flex h-[26px] items-center gap-1 rounded pr-2 text-[12.5px] transition-colors {vaultStore.selectedPath ===
                  key
                    ? 'bg-surface text-text'
                    : 'text-muted hover:bg-hover/80 hover:text-text'}"
                  title={src.path}
                >
                  <button
                    type="button"
                    role="treeitem"
                    aria-selected={vaultStore.selectedPath === key}
                    aria-expanded={src.isDir ? isOpen : undefined}
                    aria-level={1}
                    tabindex={-1}
                    data-tree-path={key}
                    data-tree-dir={src.isDir ? "true" : "false"}
                    onclick={() => {
                      if (src.isDir) {
                        vaultStore.toggleDir(key);
                      } else {
                        vaultStore.selectNode(key);
                        standardsStore.viewOpen = false;
                        void editorStore.open(key);
                      }
                    }}
                    class="flex h-full min-w-0 flex-1 items-center gap-1.5 pl-2 text-left"
                  >
                    {#if src.isDir}
                      <svg
                        class="h-3 w-3 shrink-0 text-subtle transition-transform {isOpen
                          ? 'rotate-90'
                          : ''}"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        aria-hidden="true"
                      >
                        <path d="m9 18 6-6-6-6" />
                      </svg>
                      <svg
                        class="h-3.5 w-3.5 shrink-0 {src.missing ? 'text-danger' : 'text-h2'}"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="1.6"
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        aria-hidden="true"
                      >
                        <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
                        <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
                      </svg>
                    {:else}
                      <svg
                        class="ml-4 h-3.5 w-3.5 shrink-0 {src.missing
                          ? 'text-danger'
                          : 'text-accent'}"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="1.6"
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        aria-hidden="true"
                      >
                        <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z" />
                        <path d="M14 2v4a2 2 0 0 0 2 2h4" />
                      </svg>
                    {/if}
                    <span class="truncate">{src.name}</span>
                    {#if src.missing}
                      <span class="shrink-0 text-[10px] text-danger">(missing)</span>
                    {/if}
                  </button>

                  <div
                    class="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100"
                  >
                    <button
                      type="button"
                      onclick={() => copyPath(src.path)}
                      class="rounded p-0.5 text-subtle hover:bg-border hover:text-text"
                      title="Copy source path"
                      aria-label="Copy path for {src.name}"
                    >
                      <svg
                        class="h-3 w-3"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="1.7"
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        aria-hidden="true"
                      >
                        <rect x="9" y="9" width="13" height="13" rx="2" />
                        <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
                      </svg>
                    </button>
                    <button
                      type="button"
                      onclick={() => void vaultStore.removeSource(src.id)}
                      class="rounded p-0.5 text-subtle hover:bg-danger/15 hover:text-danger"
                      title="Unlink source"
                      aria-label="Unlink {src.name}"
                    >
                      <svg
                        class="h-3 w-3"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="1.8"
                        stroke-linecap="round"
                        aria-hidden="true"
                      >
                        <path d="M18 6 6 18M6 6l12 12" />
                      </svg>
                    </button>
                  </div>
                </div>

                {#if isOpen && !src.missing}
                  <div role="group">
                    {#each src.children ?? [] as child (child.relPath)}
                      <FileTreeNode
                        node={child}
                        depth={1}
                        tabbablePath={vaultStore.selectedPath ?? firstPath}
                        readonly={true}
                        {pendingAction}
                        onActionConsumed={clearPendingAction}
                      />
                    {/each}
                  </div>
                {/if}
              </div>
            {/each}
          {/if}
        </div>
      {/if}
    </div>
  {/if}
</div>

{#if ctxMenu}
  <ContextMenu
    x={ctxMenu.x}
    y={ctxMenu.y}
    label="File tree actions"
    items={treeMenuItems}
    onClose={() => (ctxMenu = null)}
  />
{/if}

{#if quickAddMenu}
  <ContextMenu
    x={quickAddMenu.x}
    y={quickAddMenu.y}
    label="New file type"
    items={quickAddItems}
    onClose={() => (quickAddMenu = null)}
  />
{/if}
