<script lang="ts">
  import { standardsStore } from "../state/standards.svelte";

  let newItemTitle = $state("");
  let subtaskDrafts = $state<Record<string, string>>({});

  let dragItemIdx = $state<number | null>(null);
  let dropItemIdx = $state<number | null>(null);
  let dragItemArmedId = $state<string | null>(null);
  let dragSub = $state<{ itemId: string; subIdx: number } | null>(null);
  let dropSub = $state<{ itemId: string; subIdx: number } | null>(null);
  let dragSubArmedId = $state<string | null>(null);

  function resetDrag(): void {
    dragItemIdx = null;
    dropItemIdx = null;
    dragItemArmedId = null;
    dragSub = null;
    dropSub = null;
    dragSubArmedId = null;
  }

  function clearArmed(): void {
    dragItemArmedId = null;
    dragSubArmedId = null;
  }

  function onItemDragStart(e: DragEvent, index: number): void {
    dragSub = null;
    dropSub = null;
    dragItemIdx = index;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", `std:${index}`);
    }
  }

  function onItemDragOver(e: DragEvent, index: number): void {
    if (dragItemIdx === null) return;
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    dropItemIdx = index;
  }

  function onItemDrop(e: DragEvent, index: number): void {
    if (dragItemIdx === null) return;
    e.preventDefault();
    const from = dragItemIdx;
    resetDrag();
    if (from !== index) {
      void standardsStore.reorderItems(from, index);
    }
  }

  function onSubDragStart(e: DragEvent, itemId: string, subIdx: number): void {
    e.stopPropagation();
    dragItemIdx = null;
    dropItemIdx = null;
    dragSub = { itemId, subIdx };
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", `sub:${itemId}:${subIdx}`);
    }
  }

  function onSubDragOver(e: DragEvent, itemId: string, subIdx: number): void {
    if (!dragSub || dragSub.itemId !== itemId) return;
    e.preventDefault();
    e.stopPropagation();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
    dropSub = { itemId, subIdx };
  }

  function onSubDrop(e: DragEvent, itemId: string, subIdx: number): void {
    if (!dragSub || dragSub.itemId !== itemId) return;
    e.preventDefault();
    e.stopPropagation();
    const from = dragSub.subIdx;
    resetDrag();
    if (from !== subIdx) {
      void standardsStore.reorderSubtasks(itemId, from, subIdx);
    }
  }

  const pct = $derived(
    standardsStore.totalCount > 0
      ? Math.round((standardsStore.doneCount / standardsStore.totalCount) * 100)
      : 0,
  );

  async function addItem(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const title = newItemTitle.trim();
    if (!title) return;
    if (await standardsStore.addItem(title)) {
      newItemTitle = "";
    }
  }

  async function addSubtask(itemId: string, e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const title = (subtaskDrafts[itemId] ?? "").trim();
    if (!title) return;
    if (await standardsStore.addSubtask(itemId, title)) {
      subtaskDrafts[itemId] = "";
    }
  }
</script>

<svelte:window onpointerup={clearArmed} onpointercancel={clearArmed} onblur={clearArmed} />

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  <!-- Header -->
  <div
    class="flex h-[45px] shrink-0 items-center justify-between gap-3 border-b border-border bg-bg px-4"
  >
    <div class="flex min-w-0 items-center gap-3">
      <span class="text-[13px] font-semibold text-text">Release standards</span>
      <span class="font-mono text-[11.5px] text-muted">
        {standardsStore.doneCount}/{standardsStore.totalCount}
      </span>
      <div class="hidden h-1.5 w-24 overflow-hidden rounded-full bg-surface sm:block">
        <div
          class="h-full transition-all duration-200 {pct === 100 ? 'bg-h2' : 'bg-accent'}"
          style="width: {pct}%"
        ></div>
      </div>
    </div>

    <button
      type="button"
      onclick={() => void standardsStore.openFinishModal()}
      class="h-6 rounded border px-2.5 text-[11.5px] font-medium transition-colors {standardsStore
        .readiness?.finishedAt
        ? 'border-h2/40 bg-h2/15 text-h2'
        : standardsStore.readiness?.ready
          ? 'border-accent/50 bg-accent text-bg hover:opacity-90'
          : 'border-border bg-surface text-muted hover:bg-hover hover:text-text'}"
    >
      {standardsStore.readiness?.finishedAt ? "Finished" : "Finish project"}
    </button>
  </div>

  <!-- Checklist -->
  <div class="min-h-0 flex-1 overflow-y-auto px-5 py-4">
    <div class="mx-auto max-w-2xl space-y-2.5">
      {#if standardsStore.error}
        <p class="rounded border border-danger/30 bg-danger/10 px-3 py-2 text-[12px] text-danger">
          {standardsStore.error}
        </p>
      {/if}

      {#each standardsStore.items as item, itemIdx (item.id)}
        {@const subs = item.subtasks ?? []}
        {@const blocked = subs.length > 0 && !subs.every((s) => s.done)}
        {@const isDraggingItem = dragItemIdx === itemIdx}
        {@const isDropBeforeItem =
          dropItemIdx === itemIdx && dragItemIdx !== null && dragItemIdx > itemIdx}
        {@const isDropAfterItem =
          dropItemIdx === itemIdx && dragItemIdx !== null && dragItemIdx < itemIdx}
        <section
          draggable={dragItemArmedId === item.id}
          ondragstart={(e) => onItemDragStart(e, itemIdx)}
          ondragover={(e) => onItemDragOver(e, itemIdx)}
          ondrop={(e) => onItemDrop(e, itemIdx)}
          ondragend={resetDrag}
          class="group rounded-md border border-border/80 bg-sidebar/50 px-3.5 py-2.5 transition-opacity {isDraggingItem
            ? 'opacity-45'
            : ''} {isDropBeforeItem ? 'border-t-2 border-t-accent' : ''} {isDropAfterItem
            ? 'border-b-2 border-b-accent'
            : ''}"
          aria-label={item.title}
        >
          <div class="flex items-center justify-between gap-2">
            <span
              role="presentation"
              data-drag-handle
              title="Drag to reorder"
              onpointerdown={() => (dragItemArmedId = item.id)}
              onpointerup={() => (dragItemArmedId = null)}
              class="-ml-1.5 flex h-5 w-4 shrink-0 cursor-grab items-center justify-center rounded text-subtle opacity-40 transition-opacity group-hover:opacity-100 hover:bg-hover hover:text-text active:cursor-grabbing"
            >
              <svg class="h-3.5 w-3.5" viewBox="0 0 16 16" fill="currentColor">
                <circle cx="5.5" cy="3.5" r="1.2" />
                <circle cx="10.5" cy="3.5" r="1.2" />
                <circle cx="5.5" cy="8" r="1.2" />
                <circle cx="10.5" cy="8" r="1.2" />
                <circle cx="5.5" cy="12.5" r="1.2" />
                <circle cx="10.5" cy="12.5" r="1.2" />
              </svg>
            </span>
            <label
              class="flex min-w-0 flex-1 items-center gap-2.5 {blocked
                ? 'cursor-not-allowed'
                : 'cursor-pointer'}"
              title={blocked ? "Complete all subtasks first" : undefined}
            >
              <input
                type="checkbox"
                checked={item.done}
                disabled={blocked}
                onchange={() => void standardsStore.toggleItem(item.id)}
                class="h-4 w-4 shrink-0 accent-accent disabled:opacity-45"
              />
              <span
                dir="auto"
                class="truncate text-[13.5px] font-medium {item.done
                  ? 'text-subtle line-through'
                  : 'text-text'}"
              >
                {item.title}
              </span>
              {#if subs.length > 0}
                <span class="shrink-0 font-mono text-[10.5px] text-subtle">
                  {subs.filter((s) => s.done).length}/{subs.length}
                </span>
              {/if}
            </label>

            <button
              type="button"
              onclick={() => void standardsStore.removeItem(item.id)}
              class="rounded p-1 text-subtle opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-danger/15 hover:text-danger"
              title="Remove standard"
              aria-label="Remove {item.title}"
            >
              <svg
                class="h-3.5 w-3.5"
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

          <div class="mt-2 space-y-1 pl-6">
            {#each subs as sub, subIdx (sub.id)}
              {@const isDraggingSub = dragSub?.itemId === item.id && dragSub?.subIdx === subIdx}
              {@const isDropBeforeSub =
                dropSub?.itemId === item.id &&
                dropSub?.subIdx === subIdx &&
                dragSub !== null &&
                dragSub.itemId === item.id &&
                dragSub.subIdx > subIdx}
              {@const isDropAfterSub =
                dropSub?.itemId === item.id &&
                dropSub?.subIdx === subIdx &&
                dragSub !== null &&
                dragSub.itemId === item.id &&
                dragSub.subIdx < subIdx}
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div
                draggable={dragSubArmedId === sub.id}
                ondragstart={(e) => onSubDragStart(e, item.id, subIdx)}
                ondragover={(e) => onSubDragOver(e, item.id, subIdx)}
                ondrop={(e) => onSubDrop(e, item.id, subIdx)}
                ondragend={resetDrag}
                class="group/sub flex items-center justify-between gap-2 rounded transition-opacity {isDraggingSub
                  ? 'opacity-45'
                  : ''} {isDropBeforeSub ? 'border-t-2 border-t-accent' : ''} {isDropAfterSub
                  ? 'border-b-2 border-b-accent'
                  : ''}"
              >
                <span
                  role="presentation"
                  data-drag-handle
                  title="Drag to reorder subtask"
                  onpointerdown={(e) => {
                    e.stopPropagation();
                    dragSubArmedId = sub.id;
                  }}
                  onpointerup={() => (dragSubArmedId = null)}
                  class="-ml-1 flex h-4 w-3.5 shrink-0 cursor-grab items-center justify-center rounded text-subtle opacity-0 transition-opacity group-hover/sub:opacity-100 hover:bg-hover hover:text-text active:cursor-grabbing"
                >
                  <svg class="h-3 w-3" viewBox="0 0 16 16" fill="currentColor">
                    <circle cx="5.5" cy="4" r="1.2" />
                    <circle cx="10.5" cy="4" r="1.2" />
                    <circle cx="5.5" cy="8" r="1.2" />
                    <circle cx="10.5" cy="8" r="1.2" />
                    <circle cx="5.5" cy="12" r="1.2" />
                    <circle cx="10.5" cy="12" r="1.2" />
                  </svg>
                </span>
                <label class="flex min-w-0 flex-1 cursor-pointer items-center gap-2">
                  <input
                    type="checkbox"
                    checked={sub.done}
                    onchange={() => void standardsStore.toggleSubtask(item.id, sub.id)}
                    class="h-3.5 w-3.5 shrink-0 accent-accent"
                  />
                  <span
                    dir="auto"
                    class="truncate text-[12.5px] {sub.done
                      ? 'text-subtle line-through'
                      : 'text-muted'}"
                  >
                    {sub.title}
                  </span>
                </label>
                <button
                  type="button"
                  onclick={() => void standardsStore.removeSubtask(item.id, sub.id)}
                  class="rounded p-0.5 text-subtle opacity-0 transition-opacity group-focus-within/sub:opacity-100 group-hover/sub:opacity-100 hover:bg-danger/15 hover:text-danger"
                  title="Remove subtask"
                  aria-label="Remove subtask {sub.title}"
                >
                  <svg
                    class="h-3 w-3"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="1.8"
                    stroke-linecap="round"
                    aria-hidden="true"
                  >
                    <path d="M18 6 6 18M6 6l12 12" />
                  </svg>
                </button>
              </div>
            {/each}

            <form onsubmit={(e) => addSubtask(item.id, e)} class="flex items-center gap-1.5 pt-0.5">
              <input
                value={subtaskDrafts[item.id] ?? ""}
                oninput={(e) =>
                  (subtaskDrafts[item.id] = (e.currentTarget as HTMLInputElement).value)}
                placeholder="Add subtask…"
                aria-label="Add subtask to {item.title}"
                class="h-6 min-w-0 flex-1 rounded border border-transparent bg-transparent px-1.5 text-[12px] text-text placeholder:text-subtle/70 focus:border-border focus:bg-bg focus:outline-none"
              />
              {#if (subtaskDrafts[item.id] ?? "").trim()}
                <button
                  type="submit"
                  class="h-6 rounded bg-surface px-2 text-[11px] text-text hover:bg-hover"
                >
                  Add
                </button>
              {/if}
            </form>
          </div>
        </section>
      {/each}

      <!-- Add new standard -->
      <form onsubmit={addItem} class="flex items-center gap-2 pt-2">
        <input
          bind:value={newItemTitle}
          placeholder="Add standard…"
          aria-label="New standard title"
          class="h-8 min-w-0 flex-1 rounded border border-border bg-sidebar px-2.5 text-[12.5px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
        />
        <button
          type="submit"
          class="h-8 rounded border border-border bg-surface px-3 text-[12px] font-medium text-text hover:bg-hover"
        >
          Add
        </button>
      </form>
    </div>
  </div>
</div>
