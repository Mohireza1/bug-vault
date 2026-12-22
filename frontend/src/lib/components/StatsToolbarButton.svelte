<script lang="ts">
  import { statsStore } from "../state/stats.svelte";
  import PixelSprite from "./PixelSprite.svelte";

  $effect(() => {
    void statsStore.load();
  });
</script>

<button
  type="button"
  onclick={() => void statsStore.openModal()}
  class="relative flex h-7 w-7 shrink-0 items-center justify-center rounded text-subtle transition-colors hover:bg-hover hover:text-text"
  title={statsStore.snapshot && statsStore.snapshot.currentStreak > 0
    ? `QA Stats & Badges · ${statsStore.snapshot.currentStreak}d streak`
    : "QA Stats & Badges"}
  aria-label="Open QA Stats and Badges"
>
  <PixelSprite name="trophy" size={14} class="text-accent" />
  {#if statsStore.hasUnreadBadge}
    <span
      class="absolute top-1 right-1 h-1.5 w-1.5 rounded-full bg-h2 ring-2 ring-sidebar"
      aria-hidden="true"
    ></span>
  {/if}
</button>
