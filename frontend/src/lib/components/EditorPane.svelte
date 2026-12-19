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
    <!-- Slim file header bar -->
    <div
      class="flex h-[45px] shrink-0 items-center justify-between gap-3 border-b border-border bg-bg px-4"
    >
      <div class="flex min-w-0 items-center gap-2">
        <span class="truncate font-mono text-[12px] text-muted" data-selectable>
          {file.relPath}
        </span>
        <span
          class="h-1.5 w-1.5 shrink-0 rounded-full bg-accent transition-opacity duration-200 {editorStore.dirty
            ? 'opacity-100'
            : 'opacity-0'}"
          title={editorStore.dirty ? "Unsaved changes" : undefined}
          aria-hidden={!editorStore.dirty}
        ></span>
      </div>

      <div class="flex shrink-0 items-center gap-1.5">
        <span class="min-w-[46px] text-right text-[11px] text-subtle">
          {#if editorStore.saveError}
            <span class="text-danger">{editorStore.saveError}</span>
          {:else if editorStore.saving}
            Saving…
          {:else if editorStore.savedAt && !editorStore.dirty}
            Saved
          {/if}
        </span>

        <button
          type="button"
          onclick={() => editorStore.copyCurrent()}
          class="h-6 rounded border border-border bg-surface px-2 text-[11.5px] text-muted transition-colors hover:bg-hover hover:text-text"
          title={file.kind === "markdown" || file.kind === "bugs" || file.kind === "text"
            ? "Copy contents"
            : "Copy path"}
        >
          {editorStore.copied ? "Copied" : "Copy"}
        </button>

        {#if file.kind === "markdown" || file.kind === "bugs" || file.kind === "text"}
          <button
            type="button"
            onclick={() => editorStore.saveNow()}
            disabled={!editorStore.dirty || editorStore.saving}
            class="h-6 rounded border border-border bg-surface px-2 text-[11.5px] text-muted transition-colors hover:bg-hover hover:text-text disabled:opacity-40"
            title="Save (Ctrl+S)"
          >
            Save
          </button>
        {/if}
      </div>
    </div>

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
