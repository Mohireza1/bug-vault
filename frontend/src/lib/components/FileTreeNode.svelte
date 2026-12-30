<script lang="ts">
  import type { TreeNode } from "../ipc";
  import { vaultStore } from "../state/vault.svelte";
  import { editorStore } from "../state/editor.svelte";
  import { standardsStore } from "../state/standards.svelte";
  import FileIcon from "./FileIcon.svelte";
  import FileTreeNode from "./FileTreeNode.svelte";

  interface Props {
    node: TreeNode;
    depth: number;
    tabbablePath: string | null;
    readonly?: boolean;
    pendingAction: {
      path: string;
      kind: "rename" | "delete" | "create-file" | "create-folder";
    } | null;
    onActionConsumed: () => void;
  }

  let {
    node,
    depth,
    tabbablePath,
    readonly = false,
    pendingAction,
    onActionConsumed,
  }: Props = $props();

  let renaming = $state(false);
  let renameValue = $state("");
  let renameInput = $state<HTMLInputElement | null>(null);

  let creatingKind = $state<"file" | "folder" | null>(null);
  let createValue = $state("");
  let createInput = $state<HTMLInputElement | null>(null);

  let confirmingDelete = $state(false);

  const isExpanded = $derived(!!vaultStore.expanded[node.relPath]);
  const isSelected = $derived(vaultStore.selectedPath === node.relPath);
  const isCut = $derived(
    vaultStore.clipboard?.mode === "cut" && vaultStore.clipboard.path === node.relPath,
  );
  const isTabbable = $derived(tabbablePath === node.relPath);
  const children = $derived(node.children ?? []);
  const indentPx = $derived(8 + depth * 14);
  const lowerName = $derived(node.name.toLowerCase());
  const isBugFile = $derived(!node.isDir && lowerName.endsWith(".bugs.md"));
  const isTaskFile = $derived(!node.isDir && lowerName.endsWith(".tasks.md"));
  function countOpenCheckboxes(text: string, topLevelOnly: boolean): number {
    let count = 0;
    let inFence = false;
    const lines = text.split("\n");
    for (let i = 0; i < lines.length; i++) {
      const raw = lines[i]!;
      const trimmed = raw.trimStart();
      if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
        inFence = !inFence;
        continue;
      }
      if (inFence) continue;
      if (topLevelOnly && (raw.startsWith(" ") || raw.startsWith("\t"))) continue;
      if (
        (trimmed.startsWith("- [ ] ") ||
          trimmed.startsWith("* [ ] ") ||
          trimmed.startsWith("+ [ ] ")) &&
        trimmed.length > 6
      ) {
        count++;
      }
    }
    return count;
  }

  const openCount = $derived.by(() => {
    if (!isBugFile && !isTaskFile) return 0;
    if (editorStore.file?.relPath === node.relPath) {
      return countOpenCheckboxes(editorStore.draftText, isTaskFile);
    }
    return node.openCount ?? 0;
  });

  $effect(() => {
    if (pendingAction && pendingAction.path === node.relPath) {
      if (pendingAction.kind === "rename") {
        confirmingDelete = false;
        renameValue = node.name;
        renaming = true;
      } else if (pendingAction.kind === "delete") {
        confirmingDelete = true;
      } else if (node.isDir) {
        confirmingDelete = false;
        if (!vaultStore.expanded[node.relPath]) {
          vaultStore.toggleDir(node.relPath);
        }
        createValue = "";
        creatingKind = pendingAction.kind === "create-file" ? "file" : "folder";
      }
      onActionConsumed();
    }
  });

  $effect(() => {
    if (renaming && renameInput) {
      renameInput.focus();
      renameInput.select();
    }
  });

  $effect(() => {
    if (creatingKind && createInput) {
      createInput.focus();
    }
  });

  function handlePrimaryClick(): void {
    if (renaming) return;
    vaultStore.selectNode(node.relPath);
    if (node.isDir) {
      vaultStore.toggleDir(node.relPath);
    } else {
      standardsStore.viewOpen = false;
      void editorStore.open(node.relPath);
    }
  }

  function startRename(e: MouseEvent): void {
    e.stopPropagation();
    confirmingDelete = false;
    renameValue = node.name;
    renaming = true;
  }

  async function commitRename(): Promise<void> {
    if (!renaming) return;
    const next = renameValue.trim();
    renaming = false;
    if (!next || next === node.name) return;
    await vaultStore.renameEntry(node.relPath, next);
  }

  function handleRenameKey(e: KeyboardEvent): void {
    if (e.key === "Enter") {
      void commitRename();
    } else if (e.key === "Escape") {
      renaming = false;
    }
  }

  function startCreate(e: MouseEvent, kind: "file" | "folder"): void {
    e.stopPropagation();
    confirmingDelete = false;
    if (!isExpanded) {
      vaultStore.toggleDir(node.relPath);
    }
    createValue = "";
    creatingKind = kind;
  }

  async function commitCreate(): Promise<void> {
    const kind = creatingKind;
    if (!kind) return;
    const name = createValue.trim();
    creatingKind = null;
    if (!name) return;
    const rel = `${node.relPath}/${name}`;
    if (kind === "file") {
      await vaultStore.createFile(rel);
    } else {
      await vaultStore.createFolder(rel);
    }
  }

  function handleCreateKey(e: KeyboardEvent): void {
    if (e.key === "Enter") {
      void commitCreate();
    } else if (e.key === "Escape") {
      creatingKind = null;
    }
  }

  function askDelete(e: MouseEvent): void {
    e.stopPropagation();
    confirmingDelete = true;
  }

  async function confirmDelete(e: MouseEvent): Promise<void> {
    e.stopPropagation();
    confirmingDelete = false;
    await vaultStore.deleteEntry(node.relPath);
  }

  function cancelDelete(e: MouseEvent): void {
    e.stopPropagation();
    confirmingDelete = false;
  }
</script>

<div role="none">
  <div
    data-tree-path={node.relPath}
    data-tree-dir={node.isDir ? "true" : "false"}
    class="group flex h-[26px] items-center gap-1 rounded pr-1.5 text-[12.5px] transition-colors {isCut
      ? 'opacity-50'
      : ''} {isSelected ? 'bg-surface text-text' : 'text-muted hover:bg-hover/80 hover:text-text'}"
  >
    {#if renaming}
      <input
        bind:this={renameInput}
        bind:value={renameValue}
        onblur={commitRename}
        onkeydown={handleRenameKey}
        style="margin-left: {indentPx}px"
        class="h-5 w-full rounded border border-accent bg-bg px-1.5 text-[12.5px] text-text outline-none"
        aria-label="Rename {node.name}"
      />
    {:else}
      <button
        type="button"
        role="treeitem"
        aria-selected={isSelected}
        aria-expanded={node.isDir ? isExpanded : undefined}
        aria-level={depth + 1}
        tabindex={isTabbable ? 0 : -1}
        data-tree-path={node.relPath}
        data-tree-dir={node.isDir ? "true" : "false"}
        onclick={handlePrimaryClick}
        style="padding-left: {indentPx}px"
        class="flex h-full min-w-0 flex-1 items-center gap-1.5 rounded text-left"
      >
        {#if node.isDir}
          <svg
            class="h-3 w-3 shrink-0 text-subtle transition-transform {isExpanded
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
            class="h-3.5 w-3.5 shrink-0 text-muted"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            {#if isExpanded}
              <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v1H5l-2 9V7Z" />
              <path d="m5 10 2 9h12l2-9H5Z" />
            {:else}
              <path
                d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z"
              />
            {/if}
          </svg>
        {:else}
          <span class="w-3 shrink-0"></span>
          <FileIcon name={node.name} />
        {/if}
        <span dir="auto" class="truncate">{node.name}</span>
        {#if openCount > 0}
          <span
            class="bv-anim-menu ml-auto shrink-0 rounded-full px-1.5 py-px font-mono text-[10px] leading-tight font-medium tabular-nums {isBugFile
              ? 'bg-danger/15 text-danger'
              : 'bg-accent/15 text-accent'}"
            title="{openCount} open {isBugFile
              ? openCount === 1
                ? 'bug'
                : 'bugs'
              : openCount === 1
                ? 'task'
                : 'tasks'}"
          >
            {openCount}
          </span>
        {/if}
      </button>

      {#if confirmingDelete}
        <div class="flex shrink-0 items-center gap-0.5">
          <button
            type="button"
            onclick={confirmDelete}
            class="rounded bg-danger/20 px-1.5 py-0.5 text-[11px] font-medium text-danger hover:bg-danger/30"
          >
            Delete
          </button>
          <button
            type="button"
            onclick={cancelDelete}
            class="rounded px-1 py-0.5 text-[11px] text-muted hover:bg-border hover:text-text"
          >
            Cancel
          </button>
        </div>
      {:else if !readonly}
        <div
          class="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100"
        >
          {#if node.isDir}
            <button
              type="button"
              onclick={(e) => startCreate(e, "file")}
              class="rounded p-0.5 text-subtle hover:bg-border hover:text-text"
              title="New file"
              aria-label="New file in {node.name}"
            >
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.75"
                stroke-linecap="round"
                aria-hidden="true"
              >
                <path d="M12 5v14M5 12h14" />
              </svg>
            </button>
            <button
              type="button"
              onclick={(e) => startCreate(e, "folder")}
              class="rounded p-0.5 text-subtle hover:bg-border hover:text-text"
              title="New folder"
              aria-label="New folder in {node.name}"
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
                  d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z"
                />
                <path d="M12 11v4M10 13h4" />
              </svg>
            </button>
          {/if}
          <button
            type="button"
            onclick={startRename}
            class="rounded p-0.5 text-subtle hover:bg-border hover:text-text"
            title="Rename (F2)"
            aria-label="Rename {node.name}"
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
              <path d="M12 20h9" />
              <path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4Z" />
            </svg>
          </button>
          <button
            type="button"
            onclick={askDelete}
            class="rounded p-0.5 text-subtle hover:bg-danger/15 hover:text-danger"
            title="Delete (Del)"
            aria-label="Delete {node.name}"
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
              <path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6" />
            </svg>
          </button>
        </div>
      {/if}
    {/if}
  </div>

  {#if node.isDir && isExpanded}
    <div role="group">
      {#if creatingKind}
        <div class="py-0.5 pr-1.5" style="padding-left: {indentPx + 20}px">
          <input
            bind:this={createInput}
            bind:value={createValue}
            onblur={commitCreate}
            onkeydown={handleCreateKey}
            placeholder={creatingKind === "file" ? "bug.md" : "folder"}
            class="h-5 w-full rounded border border-accent bg-bg px-1.5 text-[12.5px] text-text outline-none"
            aria-label="New {creatingKind} name"
          />
        </div>
      {/if}
      {#each children as child (child.relPath)}
        <FileTreeNode
          node={child}
          depth={depth + 1}
          {tabbablePath}
          {readonly}
          {pendingAction}
          {onActionConsumed}
        />
      {/each}
    </div>
  {/if}
</div>
