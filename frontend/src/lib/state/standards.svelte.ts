import { VaultService, call, type ProjectReadiness, type StandardItem } from "../ipc";

let uidCounter = 1;
function uid(prefix: string): string {
  return `${prefix}-${Date.now()}-${uidCounter++}`;
}

/**
 * Reactive store for the active vault's release standards checklist and
 * live Finish Project readiness gate.
 */
class StandardsStore {
  items = $state<StandardItem[]>([]);
  readiness = $state<ProjectReadiness | null>(null);
  viewOpen = $state(false);
  finishModalOpen = $state(false);
  loading = $state(false);
  busy = $state(false);
  error = $state<string | null>(null);

  doneCount = $derived(this.items.filter((i) => i.done).length);
  totalCount = $derived(this.items.length);

  private loadSeq = 0;
  private persistChain: Promise<void> = Promise.resolve();

  async load(): Promise<void> {
    const seq = ++this.loadSeq;
    this.loading = true;
    this.error = null;
    try {
      const [items, readiness] = await Promise.all([
        call(VaultService.GetStandards()),
        call(VaultService.ProjectReadiness()),
      ]);
      if (seq !== this.loadSeq) return;
      this.items = items ?? [];
      this.readiness = readiness;
    } catch (e) {
      if (seq !== this.loadSeq) return;
      this.error = e instanceof Error ? e.message : String(e);
    } finally {
      if (seq === this.loadSeq) {
        this.loading = false;
      }
    }
  }

  async refreshReadiness(): Promise<void> {
    const seq = this.loadSeq;
    try {
      const next = await call(VaultService.ProjectReadiness());
      if (seq === this.loadSeq) this.readiness = next;
    } catch (e) {
      if (seq === this.loadSeq) this.error = e instanceof Error ? e.message : String(e);
    }
  }

  clear(): void {
    this.loadSeq++;
    this.items = [];
    this.readiness = null;
    this.viewOpen = false;
    this.finishModalOpen = false;
    this.loading = false;
    this.error = null;
  }

  async openFinishModal(): Promise<void> {
    await this.load();
    this.finishModalOpen = true;
  }

  private persist(updater: (current: StandardItem[]) => StandardItem[]): Promise<boolean> {
    const seq = this.loadSeq;
    let ok = false;
    const task = this.persistChain.then(async () => {
      if (seq !== this.loadSeq) return;
      this.error = null;
      const next = updater(this.items);
      try {
        const saved = await call(VaultService.SaveStandards(next));
        if (seq !== this.loadSeq) return;
        this.items = saved ?? [];
        const readiness = await call(VaultService.ProjectReadiness());
        if (seq !== this.loadSeq) return;
        this.readiness = readiness;
        ok = true;
      } catch (e) {
        if (seq !== this.loadSeq) return;
        this.error = e instanceof Error ? e.message : String(e);
        ok = false;
      }
    });
    this.persistChain = task;
    return task.then(() => ok);
  }

  async toggleItem(id: string): Promise<void> {
    const target = this.items.find((i) => i.id === id);
    if (!target) return;
    if ((target.subtasks ?? []).length > 0 && !target.done) {
      const allDone = (target.subtasks ?? []).every((s) => s.done);
      if (!allDone) return;
    }
    await this.persist((current) =>
      current.map((i) => (i.id === id ? { ...i, done: !i.done } : i)),
    );
  }

  async toggleSubtask(itemId: string, subId: string): Promise<void> {
    await this.persist((current) =>
      current.map((i) => {
        if (i.id !== itemId) return i;
        const subs = (i.subtasks ?? []).map((s) => (s.id === subId ? { ...s, done: !s.done } : s));
        const allDone = subs.length > 0 && subs.every((s) => s.done);
        return { ...i, subtasks: subs, done: allDone };
      }),
    );
  }

  async addItem(title: string): Promise<boolean> {
    const trimmed = title.trim();
    if (!trimmed) return false;
    return this.persist((current) => [
      ...current,
      { id: uid("std"), title: trimmed, done: false, subtasks: [] },
    ]);
  }

  async removeItem(id: string): Promise<void> {
    await this.persist((current) => current.filter((i) => i.id !== id));
  }

  async addSubtask(itemId: string, title: string): Promise<boolean> {
    const trimmed = title.trim();
    if (!trimmed) return false;
    return this.persist((current) =>
      current.map((i) => {
        if (i.id !== itemId) return i;
        const subs = [...(i.subtasks ?? []), { id: uid("sub"), title: trimmed, done: false }];
        return { ...i, subtasks: subs, done: false };
      }),
    );
  }

  async removeSubtask(itemId: string, subId: string): Promise<void> {
    await this.persist((current) =>
      current.map((i) => {
        if (i.id !== itemId) return i;
        const subs = (i.subtasks ?? []).filter((s) => s.id !== subId);
        const done = subs.length > 0 ? subs.every((s) => s.done) : i.done;
        return { ...i, subtasks: subs, done };
      }),
    );
  }

  async reorderItems(fromIndex: number, toIndex: number): Promise<void> {
    if (fromIndex === toIndex) return;
    await this.persist((current) => {
      if (
        fromIndex < 0 ||
        toIndex < 0 ||
        fromIndex >= current.length ||
        toIndex >= current.length
      ) {
        return current;
      }
      const next = [...current];
      const [moved] = next.splice(fromIndex, 1);
      if (moved) next.splice(toIndex, 0, moved);
      return next;
    });
  }

  async reorderSubtasks(itemId: string, fromIndex: number, toIndex: number): Promise<void> {
    if (fromIndex === toIndex) return;
    await this.persist((current) =>
      current.map((i) => {
        if (i.id !== itemId) return i;
        const subs = [...(i.subtasks ?? [])];
        if (fromIndex < 0 || toIndex < 0 || fromIndex >= subs.length || toIndex >= subs.length) {
          return i;
        }
        const [moved] = subs.splice(fromIndex, 1);
        if (moved) subs.splice(toIndex, 0, moved);
        return { ...i, subtasks: subs };
      }),
    );
  }

  async finishProject(): Promise<boolean> {
    this.busy = true;
    this.error = null;
    try {
      this.readiness = await call(VaultService.FinishProject());
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async reopenProject(): Promise<void> {
    this.busy = true;
    this.error = null;
    try {
      this.readiness = await call(VaultService.ReopenProject());
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    } finally {
      this.busy = false;
    }
  }
}

export const standardsStore = new StandardsStore();
