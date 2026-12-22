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
  class="relative inline-flex items-center gap-1 rounded px-1 py-0.5 hover:bg-hover hover:text-text"
  title="QA Stats & Badges"
  aria-label="Open QA Stats and Badges"
>
  <PixelSprite name="trophy" size={14} class="text-accent" />
  {#if statsStore.snapshot && statsStore.snapshot.currentStreak > 0}
    <span class="hidden items-center gap-0.5 font-mono text-[10px] text-h3 @[200px]:inline-flex">
      <PixelSprite name="on-a-roll" size={10} />
      {statsStore.snapshot.currentStreak}d
    </span>
  {/if}
  {#if statsStore.hasUnreadBadge}
    <span class="absolute top-0.5 right-0.5 h-1.5 w-1.5 rounded-full bg-h2" aria-hidden="true"
    ></span>
  {/if}
</button>
