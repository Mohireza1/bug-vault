<script lang="ts">
  import { editorStore } from "../state/editor.svelte";
  import MarkdownEditor from "./MarkdownEditor.svelte";
  import BugTracker from "./BugTracker.svelte";
  import TextEditor from "./TextEditor.svelte";
  import ImageViewer from "./ImageViewer.svelte";
  import TestDashboard from "./TestDashboard.svelte";

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }
</script>

{#if editorStore.loading}
  <div class="flex h-full items-center justify-center text-[12.5px] text-subtle">Loading…</div>
{:else if editorStore.saveError && !editorStore.file}
  <div class="flex h-full items-center justify-center p-8 text-[12.5px] text-danger">
    {editorStore.saveError}
  </div>
{:else if editorStore.file}
  {@const file = editorStore.file}
  <div class="flex min-h-0 flex-1 flex-col">
    {#if editorStore.saveError}
      <div
        class="shrink-0 border-b border-danger/30 bg-danger/10 px-4 py-1 text-[11.5px] text-danger"
        role="alert"
      >
        {editorStore.saveError}
      </div>
    {/if}

    {#key file.relPath}
      {#if file.kind === "markdown"}
        <MarkdownEditor />
      {:else if file.kind === "bugs"}
        <BugTracker />
      {:else if file.kind === "text"}
        <TextEditor />
      {:else if file.kind === "image"}
        <ImageViewer {file} />
      {:else if file.kind === "test"}
        <TestDashboard relPath={file.relPath} />
      {:else}
        <div class="flex h-full flex-col items-center justify-center gap-1.5 p-8 text-center">
          <div class="text-[13px] font-medium text-text">{file.name}</div>
          <div class="font-mono text-[11.5px] text-subtle">
            Binary file · {formatBytes(file.size)}
          </div>
        </div>
      {/if}
    {/key}
  </div>
{/if}
