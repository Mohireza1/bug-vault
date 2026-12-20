<script lang="ts">
  import { VaultService, call, type FileContent } from "../ipc";
  import { editorStore } from "../state/editor.svelte";
  import TextEditor from "./TextEditor.svelte";

  interface Props {
    file: FileContent;
  }

  let { file }: Props = $props();

  let mode = $state<"preview" | "code">("preview");
  let openError = $state<string | null>(null);

  function buildPreviewBaseHref(relPath: string): string {
    const normalized = relPath.replaceAll("\\", "/");
    const lastSlash = normalized.lastIndexOf("/");
    const dir = lastSlash >= 0 ? normalized.slice(0, lastSlash) : "";
    const encoded = dir
      .split("/")
      .filter((p) => p.length > 0)
      .map((p) => encodeURIComponent(p))
      .join("/");
    return `${window.location.origin}/__preview__/${encoded ? encoded + "/" : ""}`;
  }

  const previewSrcDoc = $derived.by(() => {
    const html = editorStore.draftText;
    // Respect an explicit <base> tag if the document already defines one.
    if (/<base\b/i.test(html)) return html;
    const baseTag = `<base href="${buildPreviewBaseHref(file.relPath)}">`;
    if (/<head\b[^>]*>/i.test(html)) {
      return html.replace(/<head\b[^>]*>/i, (match) => `${match}${baseTag}`);
    }
    if (/<html\b[^>]*>/i.test(html)) {
      return html.replace(/<html\b[^>]*>/i, (match) => `${match}<head>${baseTag}</head>`);
    }
    return `<!doctype html><html><head>${baseTag}</head><body>${html}</body></html>`;
  });

  async function openExternal(): Promise<void> {
    openError = null;
    try {
      if (editorStore.dirty) {
        const ok = await editorStore.saveNow();
        if (!ok) {
          openError = editorStore.saveError ?? "Failed to save before opening.";
          return;
        }
      }
      await call(VaultService.OpenInBrowser(file.relPath));
    } catch (e) {
      openError = e instanceof Error ? e.message : String(e);
    }
  }
</script>

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  <!-- Compact toolbar -->
  <div
    class="flex shrink-0 items-center justify-between gap-2 border-b border-border bg-sidebar/60 px-4 py-1.5"
  >
    <div class="flex items-center gap-2">
      <span
        class="inline-flex items-center gap-1.5 rounded border border-border bg-surface px-2 py-0.5 font-mono text-[11px] font-medium text-h3"
      >
        <svg
          class="h-3 w-3 shrink-0"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m18 16 4-4-4-4M6 8l-4 4 4 4M14.5 4l-5 16" />
        </svg>
        HTML
      </span>
      {#if openError}
        <span class="text-[11.5px] text-danger" role="alert">{openError}</span>
      {/if}
    </div>

    <div class="flex shrink-0 items-center gap-1.5">
      <button
        type="button"
        onclick={() => void openExternal()}
        class="inline-flex h-6 items-center gap-1 rounded border border-border bg-surface px-2 text-[11.5px] text-muted transition-colors hover:bg-hover hover:text-text"
        title="Open in browser"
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
          <path d="M15 3h6v6" />
          <path d="M10 14 21 3" />
          <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
        </svg>
        Open
      </button>

      <div
        class="flex shrink-0 items-center rounded border border-border bg-bg p-0.5 text-[11px]"
        role="group"
        aria-label="HTML view mode"
      >
        <button
          type="button"
          onclick={() => (mode = "preview")}
          aria-pressed={mode === "preview"}
          class="inline-flex items-center gap-1 rounded-sm px-2 py-0.5 transition-colors {mode ===
          'preview'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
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
            <path d="M2 12s3-7 10-7 10 7 10 7-3 7-10 7-10-7-10-7Z" />
            <circle cx="12" cy="12" r="3" />
          </svg>
          Preview
        </button>
        <button
          type="button"
          onclick={() => (mode = "code")}
          aria-pressed={mode === "code"}
          class="inline-flex items-center gap-1 rounded-sm px-2 py-0.5 transition-colors {mode ===
          'code'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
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
            <path d="m8 9-4 3 4 3M16 9l4 3-4 3M14 5l-4 14" />
          </svg>
          Code
        </button>
      </div>
    </div>
  </div>

  {#if mode === "preview"}
    <iframe
      title={file.name}
      srcdoc={previewSrcDoc}
      sandbox="allow-scripts allow-forms allow-modals allow-popups"
      referrerpolicy="no-referrer"
      class="min-h-0 flex-1 border-0 bg-white"
    ></iframe>
  {:else}
    <TextEditor />
  {/if}
</div>
