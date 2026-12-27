<script lang="ts">
  import { gitStore } from "../state/git.svelte";

  interface Props {
    onClose: () => void;
  }

  let { onClose }: Props = $props();

  function openClone(): void {
    onClose();
    void gitStore.openPanel("restore");
  }
</script>

<button
  type="button"
  onclick={openClone}
  class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[12.5px] text-muted transition-colors hover:bg-hover hover:text-text"
  role="menuitem"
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
    <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
    <path d="m7 10 5 5 5-5M12 15V3" />
  </svg>
  <span>Clone from Git…</span>
</button>
