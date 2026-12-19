<script lang="ts">
  import type { FileContent } from "../ipc";

  interface Props {
    file: FileContent;
  }

  let { file }: Props = $props();
  let naturalSize = $state<{ w: number; h: number } | null>(null);

  function handleLoad(e: Event): void {
    const img = e.currentTarget as HTMLImageElement;
    naturalSize = { w: img.naturalWidth, h: img.naturalHeight };
  }

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }
</script>

<div class="flex min-h-0 flex-1 flex-col items-center justify-center overflow-auto bg-bg p-6">
  <img
    src={file.dataUrl}
    alt={file.name}
    onload={handleLoad}
    class="max-h-full max-w-full rounded-md border border-border object-contain"
  />
  <div class="mt-3 flex items-center gap-3 font-mono text-[11px] text-subtle">
    {#if naturalSize}
      <span>{naturalSize.w} × {naturalSize.h}</span>
    {/if}
    <span>{formatBytes(file.size)}</span>
  </div>
</div>
