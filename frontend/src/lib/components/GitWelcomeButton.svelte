<script lang="ts">
  import { gitStore } from "../state/git.svelte";
</script>

<button
  type="button"
  onclick={() => void gitStore.openPanel("restore")}
  class="inline-flex h-8 items-center gap-1.5 rounded border border-border bg-surface px-3 text-[12.5px] text-accent transition-colors hover:bg-hover"
  title="Clone an existing Git backup repository"
>
  <svg
    class="h-3.5 w-3.5"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
    <path d="m7 10 5 5 5-5M12 15V3" />
  </svg>
  Clone
</button>
