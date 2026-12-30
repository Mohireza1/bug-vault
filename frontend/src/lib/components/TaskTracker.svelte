<script lang="ts">
  import { onDestroy } from "svelte";
  import { flip } from "svelte/animate";
  import {
    TASK_PRIORITIES,
    createSubtask,
    createTask,
    dueState,
    formatTaskBlock,
    parseTaskFile,
    serializeTaskFile,
    toggleSubtaskDone,
    toggleTaskDone,
    type TaskEntry,
    type TaskPriority,
  } from "../editor/tasks";
  import { renderInlineMarkdown, wrapInputSelection } from "../editor/inlineFormat";
  import { findVerticalDropIndex, moveItem } from "../editor/reorder";
  import { editorStore } from "../state/editor.svelte";
  import { uiStore } from "../state/ui.svelte";
  import ContextMenu, { type MenuItem } from "./ContextMenu.svelte";
  import DatePicker from "./DatePicker.svelte";
  import FilterPopover from "./FilterPopover.svelte";

  const initial = parseTaskFile(editorStore.draftText);
  let lastExternalVersion = editorStore.externalVersion;

  let headerLines = $state<string[]>(initial.headerLines);
  let trailingLines = $state<string[]>(initial.trailingLines);
  let tasks = $state<TaskEntry[]>(initial.tasks);

  $effect(() => {
    const version = editorStore.externalVersion;
    if (version === lastExternalVersion) return;
    lastExternalVersion = version;
    resetDrag(false);
    const parsed = parseTaskFile(editorStore.draftText);
    headerLines = parsed.headerLines;
    trailingLines = parsed.trailingLines;
    tasks = parsed.tasks;
    editingId = null;
    confirmingDeleteId = null;
  });
  let mode = $state<"tracker" | "source">("tracker");
  let statusFilter = $state<"open" | "done" | "all">("open");
  let dueFilter = $state("");

  let newTitle = $state("");
  let newTitleInput = $state<HTMLInputElement | null>(null);
  let newPriority = $state<TaskPriority>("p2");
  let newDue = $state("");
  let taskCtxMenu = $state<{ x: number; y: number; taskId: string | null } | null>(null);

  function handleTaskListContextMenu(e: MouseEvent): void {
    if (e.shiftKey) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest("input, textarea, select")) return;
    e.preventDefault();
    const card = target?.closest<HTMLElement>("[data-task-id]");
    taskCtxMenu = { x: e.clientX, y: e.clientY, taskId: card?.dataset.taskId ?? null };
  }

  const taskCtxMenuItems = $derived.by((): MenuItem[] => {
    const m = taskCtxMenu;
    if (!m) return [];
    if (!m.taskId) {
      return [
        {
          kind: "action",
          label: "Add new task",
          icon: "file",
          onSelect: () => newTitleInput?.focus(),
        },
        {
          kind: "action",
          label: "Copy open tasks",
          icon: "copy",
          disabled: openCount === 0,
          onSelect: () => void copyOpen(),
        },
        { kind: "separator" },
        {
          kind: "action",
          label: "Switch to Source",
          icon: "code",
          onSelect: () => switchMode("source"),
        },
      ];
    }
    const task = tasks.find((t) => t.id === m.taskId);
    if (!task) return [];
    return [
      {
        kind: "action",
        label: "Edit task",
        icon: "rename",
        onSelect: () => startEdit(task),
      },
      {
        kind: "action",
        label: task.done ? "Reopen task" : "Mark complete",
        icon: "task",
        onSelect: () => toggleTask(task.id),
      },
      { kind: "separator" },
      {
        kind: "submenu",
        label: `Priority (${task.priority.toUpperCase()})`,
        icon: "format",
        items: TASK_PRIORITIES.map((p) => ({
          kind: "action",
          label: p.toUpperCase() + (task.priority === p ? " ✓" : ""),
          onSelect: () => setPriority(task.id, p),
        })),
      },
      {
        kind: "action",
        label: "Copy task",
        icon: "copy",
        onSelect: () => void navigator.clipboard.writeText(formatTaskBlock(task)).catch(() => {}),
      },
      { kind: "separator" },
      {
        kind: "action",
        label: "Delete task",
        icon: "trash",
        danger: true,
        onSelect: () => (confirmingDeleteId = task.id),
      },
    ];
  });

  let editingId = $state<string | null>(null);
  let editValue = $state("");
  let editInput = $state<HTMLInputElement | null>(null);
  let confirmingDeleteId = $state<string | null>(null);
  let subtaskDrafts = $state<Record<string, string>>({});
  let completingIds = $state<Record<string, boolean>>({});
  // eslint-disable-next-line svelte/prefer-svelte-reactivity
  const completingTimers = new Map<string, ReturnType<typeof setTimeout>>();

  let taskListEl = $state<HTMLDivElement | null>(null);
  let dragTaskId = $state<string | null>(null);
  let dragOriginTasks: TaskEntry[] | null = null;
  let dragPointer = $state<{ x: number; y: number } | null>(null);
  let dragGrabOffset = $state({ x: 24, y: 18 });
  let dragCardWidth = $state(420);

  const draggedTask = $derived(
    dragTaskId ? (tasks.find((t) => t.id === dragTaskId) ?? null) : null,
  );

  let copied = $state(false);
  let copiedTimer: ReturnType<typeof setTimeout> | null = null;

  onDestroy(() => {
    if (copiedTimer) clearTimeout(copiedTimer);
    for (const t of completingTimers.values()) clearTimeout(t);
    completingTimers.clear();
  });

  const openCount = $derived(tasks.filter((t) => !t.done).length);
  const doneCount = $derived(tasks.filter((t) => t.done).length);
  const pct = $derived(tasks.length > 0 ? Math.round((doneCount / tasks.length) * 100) : 0);

  const visibleTasks = $derived(
    tasks.filter((t) => {
      if (statusFilter === "open" && t.done && !completingIds[t.id]) return false;
      if (statusFilter === "done" && !t.done) return false;
      if (dueFilter && (t.due ?? "") !== dueFilter) return false;
      return true;
    }),
  );

  const activeFilterCount = $derived(
    (statusFilter !== "open" ? 1 : 0) + (dueFilter !== "" ? 1 : 0),
  );

  function resetFilters(): void {
    statusFilter = "open";
    dueFilter = "";
  }

  $effect(() => {
    if (editingId && editInput) {
      editInput.focus();
      editInput.select();
    }
  });

  function commit(): void {
    editorStore.updateText(serializeTaskFile(headerLines, tasks, trailingLines));
  }

  function addTask(e: SubmitEvent): void {
    e.preventDefault();
    const title = newTitle.trim();
    if (!title) return;
    tasks = [createTask(title, newPriority, newDue || null), ...tasks];
    if (statusFilter === "done") statusFilter = "open";
    newTitle = "";
    newDue = "";
    commit();
  }

  function toggleTask(id: string): void {
    const before = tasks.find((t) => t.id === id);
    if (before && !before.done && statusFilter === "open" && uiStore.microAnimated) {
      completingIds = { ...completingIds, [id]: true };
      const prev = completingTimers.get(id);
      if (prev) clearTimeout(prev);
      completingTimers.set(
        id,
        setTimeout(() => {
          completingTimers.delete(id);
          const next = { ...completingIds };
          delete next[id];
          completingIds = next;
        }, 230),
      );
    }
    tasks = tasks.map((t) => (t.id === id ? toggleTaskDone(t) : t));
    commit();
  }

  function setPriority(id: string, priority: TaskPriority): void {
    tasks = tasks.map((t) => (t.id === id ? { ...t, priority } : t));
    commit();
  }

  function setDue(id: string, due: string): void {
    tasks = tasks.map((t) => (t.id === id ? { ...t, due: due.trim() || null } : t));
    commit();
  }

  function startEdit(task: TaskEntry): void {
    editingId = task.id;
    editValue = task.title;
  }

  function commitEdit(id: string): void {
    if (editingId !== id) return;
    const next = editValue.trim();
    editingId = null;
    if (!next) return;
    tasks = tasks.map((t) => (t.id === id ? { ...t, title: next } : t));
    commit();
  }

  function removeTask(id: string): void {
    confirmingDeleteId = null;
    delete subtaskDrafts[id];
    tasks = tasks.filter((t) => t.id !== id);
    commit();
  }

  function addSubtask(taskId: string, e: SubmitEvent): void {
    e.preventDefault();
    const title = (subtaskDrafts[taskId] ?? "").trim();
    if (!title) return;
    tasks = tasks.map((t) =>
      t.id === taskId ? { ...t, subtasks: [...t.subtasks, createSubtask(title)] } : t,
    );
    subtaskDrafts[taskId] = "";
    commit();
  }

  function toggleSub(taskId: string, subId: string): void {
    tasks = tasks.map((t) =>
      t.id === taskId
        ? { ...t, subtasks: t.subtasks.map((s) => (s.id === subId ? toggleSubtaskDone(s) : s)) }
        : t,
    );
    commit();
  }

  function removeSub(taskId: string, subId: string): void {
    tasks = tasks.map((t) =>
      t.id === taskId ? { ...t, subtasks: t.subtasks.filter((s) => s.id !== subId) } : t,
    );
    commit();
  }

  function resetDrag(revert = false): void {
    if (revert && dragOriginTasks) {
      tasks = dragOriginTasks;
    }
    dragTaskId = null;
    dragOriginTasks = null;
    dragPointer = null;
  }

  function startTaskDrag(e: PointerEvent, id: string): void {
    if (e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    const card = (e.currentTarget as HTMLElement | null)?.closest<HTMLElement>("[data-task-id]");
    const rect = card?.getBoundingClientRect();
    const scale = uiStore.scale || 1;
    if (rect) {
      dragGrabOffset = {
        x: Math.min(rect.width / scale - 24, Math.max(12, (e.clientX - rect.left) / scale)),
        y: Math.min(rect.height / scale - 12, Math.max(10, (e.clientY - rect.top) / scale)),
      };
      dragCardWidth = Math.min(640, Math.max(260, rect.width / scale));
    } else {
      dragGrabOffset = { x: 24, y: 18 };
      dragCardWidth = 420;
    }
    dragOriginTasks = [...tasks];
    dragTaskId = id;
    dragPointer = { x: e.clientX, y: e.clientY };
  }

  function handleWindowPointerMove(e: PointerEvent): void {
    if (!dragTaskId) return;
    if ((e.buttons & 1) === 0) {
      finishTaskDrag();
      return;
    }
    dragPointer = { x: e.clientX, y: e.clientY };
    if (!taskListEl) return;
    const els = Array.from(taskListEl.querySelectorAll<HTMLElement>("[data-task-id]"));
    if (els.length < 2) return;
    const curVisIdx = els.findIndex((el) => el.dataset.taskId === dragTaskId);
    if (curVisIdx === -1) return;
    const targetVisIdx = findVerticalDropIndex(els, e.clientY, curVisIdx);
    if (targetVisIdx === -1 || targetVisIdx === curVisIdx) return;
    const targetId = els[targetVisIdx]?.dataset.taskId;
    if (!targetId || targetId === dragTaskId) return;
    const fromIdx = tasks.findIndex((t) => t.id === dragTaskId);
    const toIdx = tasks.findIndex((t) => t.id === targetId);
    if (fromIdx === -1 || toIdx === -1 || fromIdx === toIdx) return;
    tasks = moveItem(tasks, fromIdx, toIdx);
  }

  function finishTaskDrag(): void {
    if (!dragTaskId) return;
    const origin = dragOriginTasks;
    resetDrag(false);
    if (!origin) return;
    const changed = origin.length !== tasks.length || origin.some((t, i) => tasks[i]?.id !== t.id);
    if (changed) {
      commit();
    }
  }

  function handleWindowKeyDown(e: KeyboardEvent): void {
    if (e.key === "Escape" && dragTaskId) {
      e.preventDefault();
      resetDrag(true);
    }
  }

  function handleFormatShortcut(e: KeyboardEvent, onChange: (value: string) => void): void {
    const mod = e.ctrlKey || e.metaKey;
    if (!mod) return;
    const marker =
      e.key.toLowerCase() === "b"
        ? "**"
        : e.key.toLowerCase() === "i"
          ? "*"
          : e.key === "`"
            ? "`"
            : null;
    if (!marker) return;
    e.preventDefault();
    const input = e.currentTarget as HTMLInputElement;
    const res = wrapInputSelection(input, marker);
    onChange(res.value);
    queueMicrotask(() => input.setSelectionRange(res.start, res.end));
  }

  function switchMode(next: "tracker" | "source"): void {
    if (next === mode) return;
    if (next === "tracker") {
      const parsed = parseTaskFile(editorStore.draftText);
      headerLines = parsed.headerLines;
      trailingLines = parsed.trailingLines;
      tasks = parsed.tasks;
      editingId = null;
      confirmingDeleteId = null;
      subtaskDrafts = {};
      resetDrag();
    }
    mode = next;
  }

  async function copyOpen(): Promise<void> {
    const text = tasks
      .filter((t) => !t.done)
      .map(formatTaskBlock)
      .join("\n");
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      copied = true;
      if (copiedTimer) clearTimeout(copiedTimer);
      copiedTimer = setTimeout(() => (copied = false), 1500);
    } catch {
      // Clipboard may be unavailable.
    }
  }

  function priorityClass(p: TaskPriority): string {
    switch (p) {
      case "p0":
        return "bg-danger/20 text-danger";
      case "p1":
        return "bg-h3/20 text-h3";
      case "p2":
        return "bg-italic/20 text-italic";
      case "p3":
        return "bg-surface text-muted";
    }
  }

  function dueClass(due: string | null, done: boolean): string {
    const st = dueState(due, done);
    if (st === "overdue") return "bg-danger/15 text-danger";
    if (st === "today") return "bg-h3/15 text-h3";
    return "bg-surface text-subtle";
  }
</script>

<svelte:window
  onpointermove={handleWindowPointerMove}
  onpointerup={finishTaskDrag}
  onpointercancel={() => resetDrag(true)}
  onblur={() => resetDrag(true)}
  onkeydown={handleWindowKeyDown}
/>

<div class="flex min-h-0 flex-1 flex-col bg-bg">
  <!-- Compact header bar -->
  <div
    class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-sidebar/60 px-4 py-1.5"
  >
    <div class="flex items-center gap-2">
      <span
        class="inline-flex h-6 w-6 items-center justify-center rounded border border-border bg-surface text-h2"
        title="Task tracker"
        aria-hidden="true"
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
        >
          <path d="m9 11 3 3L22 4" />
          <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
        </svg>
      </span>
      <FilterPopover activeCount={activeFilterCount} onReset={resetFilters}>
        <div>
          <span class="mb-1.5 block text-[11px] font-medium text-subtle">Status</span>
          <div
            class="grid grid-cols-3 gap-1 rounded-md border border-border bg-bg p-0.5 text-[11px]"
            role="group"
            aria-label="Task filter"
          >
            <button
              type="button"
              onclick={() => (statusFilter = "open")}
              aria-pressed={statusFilter === "open"}
              class="rounded-sm px-2 py-1 {statusFilter === 'open'
                ? 'bg-surface text-text'
                : 'text-subtle hover:text-text'}"
            >
              Open ({openCount})
            </button>
            <button
              type="button"
              onclick={() => (statusFilter = "done")}
              aria-pressed={statusFilter === "done"}
              class="rounded-sm px-2 py-1 {statusFilter === 'done'
                ? 'bg-surface text-h2'
                : 'text-subtle hover:text-text'}"
            >
              Done ({doneCount})
            </button>
            <button
              type="button"
              onclick={() => (statusFilter = "all")}
              aria-pressed={statusFilter === "all"}
              class="rounded-sm px-2 py-1 {statusFilter === 'all'
                ? 'bg-surface text-text'
                : 'text-subtle hover:text-text'}"
            >
              All
            </button>
          </div>
        </div>
        <div>
          <span class="mb-1 block text-[11px] font-medium text-subtle">Due date</span>
          <DatePicker
            bind:value={dueFilter}
            placeholder="Any date"
            ariaLabel="Filter by due date"
            class="w-full"
          />
        </div>
      </FilterPopover>
      {#if tasks.length > 0}
        <div class="hidden items-center gap-2 sm:flex">
          <div class="h-1.5 w-20 overflow-hidden rounded-full bg-surface">
            <div
              class="h-full transition-all duration-200 {pct === 100 ? 'bg-h2' : 'bg-accent'}"
              style="width: {pct}%"
            ></div>
          </div>
          <span class="font-mono text-[11px] whitespace-nowrap text-subtle tabular-nums">
            {doneCount}/{tasks.length}
          </span>
        </div>
      {/if}
    </div>

    <div class="flex items-center gap-1.5">
      <button
        type="button"
        onclick={() => void copyOpen()}
        disabled={openCount === 0 || mode === "source"}
        title={copied ? "Copied open tasks" : "Copy open tasks"}
        aria-label={copied ? "Copied open tasks" : "Copy open tasks"}
        class="inline-flex h-6 w-6 items-center justify-center rounded border border-border bg-surface hover:bg-hover disabled:opacity-40 {copied
          ? 'text-h2'
          : 'text-muted hover:text-text'}"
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
          {#if copied}
            <path d="M20 6 9 17l-5-5" />
          {:else}
            <rect x="9" y="9" width="13" height="13" rx="2" />
            <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
          {/if}
        </svg>
      </button>
      <div
        class="flex items-center rounded border border-border bg-bg p-0.5 text-[11px]"
        role="group"
        aria-label="Task tracker mode"
      >
        <button
          type="button"
          onclick={() => switchMode("tracker")}
          aria-pressed={mode === "tracker"}
          class="rounded-sm px-2 py-0.5 {mode === 'tracker'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
          Tasks
        </button>
        <button
          type="button"
          onclick={() => switchMode("source")}
          aria-pressed={mode === "source"}
          class="rounded-sm px-2 py-0.5 {mode === 'source'
            ? 'bg-surface text-text'
            : 'text-subtle hover:text-text'}"
        >
          Source
        </button>
      </div>
    </div>
  </div>

  {#if mode === "source"}
    <textarea
      value={editorStore.draftText}
      oninput={(e) => editorStore.updateText((e.currentTarget as HTMLTextAreaElement).value)}
      dir="auto"
      spellcheck="false"
      aria-label="Task tracker source"
      class="min-h-0 flex-1 resize-none bg-bg px-6 py-4 font-mono text-[13px] leading-relaxed text-text outline-none selection:bg-accent/25"
    ></textarea>
  {:else}
    <!-- Quick add form -->
    <form onsubmit={addTask} class="shrink-0 space-y-2 border-b border-border/70 bg-bg px-4 py-2.5">
      <div class="flex items-center gap-2">
        <input
          bind:this={newTitleInput}
          bind:value={newTitle}
          dir="auto"
          onkeydown={(e) => handleFormatShortcut(e, (v) => (newTitle = v))}
          placeholder="Add a task… (supports **bold**, *italic*, `code`)"
          aria-label="New task title"
          class="h-8 min-w-0 flex-1 rounded border border-border bg-sidebar px-2.5 text-[13px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
        />
        <DatePicker
          bind:value={newDue}
          placeholder="Due date"
          ariaLabel="New task due date"
          align="end"
          class="w-[132px] shrink-0"
        />
        <button
          type="submit"
          class="h-8 shrink-0 rounded bg-accent px-3 text-[12.5px] font-medium text-bg transition-opacity hover:opacity-90"
        >
          Add
        </button>
      </div>

      <div class="flex items-center gap-1" role="group" aria-label="New task priority">
        <span class="mr-0.5 font-mono text-[10px] text-subtle">priority</span>
        {#each TASK_PRIORITIES as p (p)}
          <button
            type="button"
            onclick={() => (newPriority = p)}
            aria-pressed={newPriority === p}
            class="rounded px-1.5 py-0.5 font-mono text-[10.5px] uppercase transition-colors {newPriority ===
            p
              ? priorityClass(p)
              : 'bg-sidebar text-subtle hover:bg-hover hover:text-text'}"
          >
            {p}
          </button>
        {/each}
      </div>
    </form>

    <!-- Task cards -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="min-h-0 flex-1 overflow-y-auto px-4 py-3" oncontextmenu={handleTaskListContextMenu}>
      {#if visibleTasks.length === 0}
        <div class="py-10 text-center text-[12.5px] text-subtle">
          {#if statusFilter === "open" && doneCount > 0}
            <p>
              All tasks completed.
              <button
                type="button"
                onclick={() => (statusFilter = "done")}
                class="ml-1 text-accent hover:underline"
              >
                View {doneCount} done
              </button>
            </p>
          {:else}
            <p>
              {statusFilter === "open"
                ? "No open tasks."
                : statusFilter === "done"
                  ? "No completed tasks yet."
                  : "No tasks yet."}
            </p>
          {/if}
        </div>
      {:else}
        <div
          bind:this={taskListEl}
          class="space-y-1.5 {dragTaskId ? 'cursor-grabbing select-none' : ''}"
        >
          {#each visibleTasks as task (task.id)}
            {@const isDragging = dragTaskId === task.id}
            {@const subDone = task.subtasks.filter((s) => s.done).length}
            <article
              animate:flip={{ duration: dragTaskId ? uiStore.flipDuration(140) : 0 }}
              data-task-id={task.id}
              class="group rounded-md border px-3 py-2.5 transition-colors {completingIds[task.id]
                ? 'bv-completing'
                : ''} {isDragging
                ? 'border-dashed border-accent/70 bg-accent/8 opacity-45'
                : 'border-border/80 bg-sidebar/40 hover:border-border hover:bg-sidebar/80'}"
            >
              <div class="flex items-start gap-2">
                <!-- Drag handle -->
                <span
                  role="presentation"
                  data-drag-handle
                  title="Drag to reorder"
                  onpointerdown={(e) => startTaskDrag(e, task.id)}
                  class="mt-0.5 -ml-1 flex h-5 w-3.5 shrink-0 cursor-grab items-center justify-center rounded text-subtle opacity-30 transition-opacity group-hover:opacity-100 hover:bg-hover hover:text-text active:cursor-grabbing"
                >
                  <svg
                    class="h-3.5 w-3.5"
                    viewBox="0 0 16 16"
                    fill="currentColor"
                    aria-hidden="true"
                  >
                    <circle cx="5.5" cy="3.5" r="1.2" />
                    <circle cx="10.5" cy="3.5" r="1.2" />
                    <circle cx="5.5" cy="8" r="1.2" />
                    <circle cx="10.5" cy="8" r="1.2" />
                    <circle cx="5.5" cy="12.5" r="1.2" />
                    <circle cx="10.5" cy="12.5" r="1.2" />
                  </svg>
                </span>

                <input
                  type="checkbox"
                  checked={task.done}
                  onchange={() => toggleTask(task.id)}
                  aria-label="Mark {task.title} {task.done ? 'open' : 'completed'}"
                  class="mt-1 h-4 w-4 shrink-0 accent-h2"
                />

                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-2">
                    {#if editingId === task.id}
                      <input
                        bind:this={editInput}
                        bind:value={editValue}
                        dir="auto"
                        onblur={() => commitEdit(task.id)}
                        onkeydown={(e) => {
                          handleFormatShortcut(e, (v) => (editValue = v));
                          if (e.key === "Enter" && !e.isComposing) commitEdit(task.id);
                          else if (e.key === "Escape") editingId = null;
                        }}
                        aria-label="Edit task title"
                        class="h-6 min-w-0 flex-1 rounded border border-accent bg-bg px-1.5 text-[13px] text-text outline-none"
                      />
                    {:else}
                      <button
                        type="button"
                        dir="auto"
                        onclick={() => startEdit(task)}
                        class="text-start text-[13.5px] leading-snug font-medium {task.done
                          ? 'text-subtle line-through'
                          : 'text-text'}"
                      >
                        <!-- eslint-disable-next-line svelte/no-at-html-tags -->
                        {@html renderInlineMarkdown(task.title)}
                      </button>
                    {/if}

                    <span
                      class="rounded px-1.5 py-0.5 font-mono text-[10px] font-medium uppercase {priorityClass(
                        task.priority,
                      )}"
                    >
                      {task.priority}
                    </span>

                    {#if task.due}
                      <span
                        class="rounded px-1.5 py-0.5 font-mono text-[10px] {dueClass(
                          task.due,
                          task.done,
                        )}"
                      >
                        {dueState(task.due, task.done) === "overdue"
                          ? "overdue · "
                          : dueState(task.due, task.done) === "today"
                            ? "today · "
                            : ""}due {task.due}
                      </span>
                    {/if}

                    {#if task.subtasks.length > 0}
                      <span class="font-mono text-[10.5px] text-subtle tabular-nums">
                        {subDone}/{task.subtasks.length}
                      </span>
                    {/if}
                  </div>

                  <!-- Subtasks -->
                  <div class="mt-2 space-y-1 pl-1">
                    {#each task.subtasks as sub (sub.id)}
                      <div class="group/sub flex items-center justify-between gap-2">
                        <label class="flex min-w-0 flex-1 cursor-pointer items-center gap-2">
                          <input
                            type="checkbox"
                            checked={sub.done}
                            onchange={() => toggleSub(task.id, sub.id)}
                            class="h-3.5 w-3.5 shrink-0 accent-h2"
                          />
                          <span
                            dir="auto"
                            class="truncate text-[12px] {sub.done
                              ? 'text-subtle line-through'
                              : 'text-muted'}"
                          >
                            {sub.title}
                          </span>
                        </label>
                        <button
                          type="button"
                          onclick={() => removeSub(task.id, sub.id)}
                          class="rounded px-1 text-[11px] text-subtle opacity-0 transition-opacity group-focus-within/sub:opacity-100 group-hover/sub:opacity-100 hover:bg-danger/15 hover:text-danger"
                          aria-label="Remove subtask {sub.title}"
                        >
                          ×
                        </button>
                      </div>
                    {/each}

                    <form
                      onsubmit={(e) => addSubtask(task.id, e)}
                      class="flex items-center gap-1.5"
                    >
                      <input
                        value={subtaskDrafts[task.id] ?? ""}
                        dir="auto"
                        oninput={(e) =>
                          (subtaskDrafts[task.id] = (e.currentTarget as HTMLInputElement).value)}
                        placeholder="+ Subtask…"
                        aria-label="Add subtask to {task.title}"
                        class="h-5 min-w-0 flex-1 rounded border border-transparent bg-transparent px-1 text-[11.5px] text-text placeholder:text-subtle/60 focus:border-border focus:bg-bg focus:outline-none"
                      />
                      {#if (subtaskDrafts[task.id] ?? "").trim()}
                        <button
                          type="submit"
                          class="h-5 rounded bg-surface px-1.5 text-[10.5px] text-text hover:bg-hover"
                        >
                          Add
                        </button>
                      {/if}
                    </form>
                  </div>

                  <!-- Hover controls & timestamps -->
                  <div class="mt-1.5 flex flex-wrap items-center justify-between gap-2">
                    <div
                      class="flex flex-wrap items-center gap-2 opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100"
                    >
                      <div
                        class="flex items-center gap-0.5"
                        role="group"
                        aria-label="Set priority for {task.title}"
                      >
                        {#each TASK_PRIORITIES as p (p)}
                          <button
                            type="button"
                            onclick={() => setPriority(task.id, p)}
                            aria-pressed={task.priority === p}
                            class="rounded px-1.5 py-0.5 font-mono text-[10px] uppercase transition-colors {task.priority ===
                            p
                              ? priorityClass(p)
                              : 'bg-bg text-subtle hover:bg-hover hover:text-text'}"
                          >
                            {p}
                          </button>
                        {/each}
                      </div>
                      <input
                        type="date"
                        value={task.due ?? ""}
                        onchange={(e) =>
                          setDue(task.id, (e.currentTarget as HTMLInputElement).value)}
                        aria-label="Due date for {task.title}"
                        class="h-5 rounded border border-border bg-bg px-1 font-mono text-[10px] text-muted focus:border-accent focus:outline-none"
                      />
                    </div>

                    <div
                      class="flex flex-wrap items-center gap-3 font-mono text-[10px] text-subtle"
                    >
                      <span>created {task.created}</span>
                      {#if task.completed}
                        <span class="text-h2">done {task.completed}</span>
                      {/if}
                    </div>
                  </div>
                </div>

                {#if confirmingDeleteId === task.id}
                  <div class="flex shrink-0 items-center gap-1">
                    <button
                      type="button"
                      onclick={() => removeTask(task.id)}
                      class="rounded bg-danger/20 px-1.5 py-0.5 text-[11px] font-medium text-danger hover:bg-danger/30"
                    >
                      Delete
                    </button>
                    <button
                      type="button"
                      onclick={() => (confirmingDeleteId = null)}
                      class="rounded px-1 py-0.5 text-[11px] text-muted hover:bg-border hover:text-text"
                    >
                      Cancel
                    </button>
                  </div>
                {:else}
                  <button
                    type="button"
                    onclick={() => (confirmingDeleteId = task.id)}
                    class="rounded p-1 text-subtle opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 hover:bg-danger/15 hover:text-danger"
                    title="Delete task"
                    aria-label="Delete {task.title}"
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
                {/if}
              </div>
            </article>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
</div>

{#if draggedTask && dragPointer}
  {@const scale = uiStore.scale || 1}
  {@const left = Math.max(8, dragPointer.x / scale - dragGrabOffset.x)}
  {@const top = Math.max(8, dragPointer.y / scale - dragGrabOffset.y)}
  <div
    class="pointer-events-none fixed z-50 flex items-center gap-2 rounded-md border border-accent/75 bg-surface px-3 py-2 shadow-xl ring-1 ring-accent/35"
    style="left: {left}px; top: {top}px; width: {dragCardWidth}px"
    aria-hidden="true"
  >
    <svg class="h-3.5 w-3.5 shrink-0 text-accent" viewBox="0 0 16 16" fill="currentColor">
      <circle cx="5.5" cy="3.5" r="1.2" />
      <circle cx="10.5" cy="3.5" r="1.2" />
      <circle cx="5.5" cy="8" r="1.2" />
      <circle cx="10.5" cy="8" r="1.2" />
      <circle cx="5.5" cy="12.5" r="1.2" />
      <circle cx="10.5" cy="12.5" r="1.2" />
    </svg>
    <span
      dir="auto"
      class="min-w-0 flex-1 truncate text-[13px] font-medium text-text {draggedTask.done
        ? 'line-through opacity-70'
        : ''}"
    >
      {draggedTask.title}
    </span>
    <span
      class="shrink-0 rounded px-1.5 py-0.5 font-mono text-[10px] font-medium uppercase {priorityClass(
        draggedTask.priority,
      )}"
    >
      {draggedTask.priority}
    </span>
  </div>
{/if}

{#if taskCtxMenu && taskCtxMenuItems.length > 0}
  <ContextMenu
    x={taskCtxMenu.x}
    y={taskCtxMenu.y}
    items={taskCtxMenuItems}
    label={taskCtxMenu.taskId ? "Task actions" : "Task tracker actions"}
    onClose={() => (taskCtxMenu = null)}
  />
{/if}
