<script lang="ts">
  import { onMount } from "svelte";
  import { editorStore } from "../state/editor.svelte";

  interface Props {
    paths: readonly string[];
    onRemove?: (path: string) => void;
  }

  let { paths, onRemove }: Props = $props();

  let urls = $state<Record<string, string>>({});
  let failed = $state<Record<string, boolean>>({});
  let previewPath = $state<string | null>(null);

  $effect(() => {
    let cancelled = false;
    const active: Record<string, true> = Object.create(null);
    for (const p of paths) {
      if (p) active[p] = true;
    }
    // Prune cached base64 strings for removed paths.
    for (const key of Object.keys(urls)) {
      if (!active[key]) delete urls[key];
    }
    for (const key of Object.keys(failed)) {
      if (!active[key]) delete failed[key];
    }

    for (const p of paths) {
      if (!p || urls[p] || failed[p]) continue;
      void editorStore.loadImageDataUrl(p).then((url) => {
        if (cancelled) return;
        if (url) {
          urls[p] = url;
        } else {
          failed[p] = true;
        }
      });
    }
    return () => {
      cancelled = true;
    };
  });

  function shortName(p: string): string {
    const parts = p.split("/");
    return parts[parts.length - 1] ?? p;
  }

  function handleKeydown(e: KeyboardEvent): void {
    if (previewPath && e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      e.stopImmediatePropagation();
      previewPath = null;
    }
  }

  onMount(() => {
    // Capture phase ensures lightbox Escape always runs before parent popovers/panels.
    window.addEventListener("keydown", handleKeydown, true);
    return () => {
      window.removeEventListener("keydown", handleKeydown, true);
    };
  });
</script>

{#if paths.length > 0}
  <div class="flex flex-wrap items-center gap-1.5">
    {#each paths as path (path)}
      {@const src = urls[path]}
      <div
        class="group/chip relative flex h-9 items-center gap-1.5 overflow-hidden rounded border border-border bg-bg pr-1.5 pl-0.5 text-[10.5px] text-muted"
      >
        <button
          type="button"
          onclick={() => (previewPath = path)}
          title="Preview {shortName(path)}"
          aria-label="Preview {shortName(path)}"
          class="flex h-full items-center gap-1.5 focus:outline-none"
        >
          {#if src}
            <img {src} alt={shortName(path)} class="h-8 w-8 rounded-sm object-cover" />
          {:else}
            <span
              class="flex h-8 w-8 items-center justify-center rounded-sm bg-surface text-subtle"
              aria-hidden="true"
            >
              <svg
                class="h-3.5 w-3.5"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.7"
                stroke-linecap="round"
                stroke-linejoin="round"
              >
                <rect x="3" y="3" width="18" height="18" rx="2" />
                <circle cx="8.5" cy="8.5" r="1.5" />
                <path d="m21 15-5-5L5 21" />
              </svg>
            </span>
          {/if}
          <span class="max-w-[96px] truncate font-mono text-[10px]">{shortName(path)}</span>
        </button>

        {#if onRemove}
          <button
            type="button"
            onclick={() => onRemove(path)}
            title="Remove {shortName(path)}"
            aria-label="Remove {shortName(path)}"
            class="flex h-4 w-4 items-center justify-center rounded text-subtle hover:bg-hover hover:text-danger"
          >
            ×
          </button>
        {/if}
      </div>
    {/each}
  </div>
{/if}

{#if previewPath}
  {@const previewUrl = urls[previewPath]}
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-6"
    role="dialog"
    aria-modal="true"
    aria-label="Attachment preview"
  >
    <button
      type="button"
      aria-label="Close preview backdrop"
      onclick={() => (previewPath = null)}
      class="absolute inset-0 cursor-default bg-transparent"
    ></button>
    <div
      class="relative z-10 flex max-h-full max-w-full flex-col gap-2 overflow-hidden rounded-lg border border-border bg-sidebar p-3 shadow-2xl"
    >
      <div class="flex shrink-0 items-center justify-between gap-4">
        <span class="truncate font-mono text-[11.5px] text-muted">{previewPath}</span>
        <button
          type="button"
          onclick={() => (previewPath = null)}
          aria-label="Close preview"
          class="flex h-6 w-6 items-center justify-center rounded text-subtle hover:bg-hover hover:text-text"
        >
          ×
        </button>
      </div>
      {#if previewUrl}
        <img
          src={previewUrl}
          alt={shortName(previewPath)}
          class="max-h-full min-h-0 max-w-full shrink rounded border border-border object-contain"
        />
      {:else if failed[previewPath]}
        <p class="px-8 py-6 text-[12px] text-danger">Image unavailable or removed from disk.</p>
      {:else}
        <p class="px-8 py-6 text-[12px] text-subtle">Loading image…</p>
      {/if}
    </div>
  </div>
{/if}
