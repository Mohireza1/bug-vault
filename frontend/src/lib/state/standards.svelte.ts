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

  async load(): Promise<void> {
    this.loading = true;
    this.error = null;
    try {
      const [items, readiness] = await Promise.all([
        call(VaultService.GetStandards()),
        call(VaultService.ProjectReadiness()),
      ]);
      this.items = items ?? [];
      this.readiness = readiness;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    } finally {
      this.loading = false;
    }
  }

  async refreshReadiness(): Promise<void> {
    try {
      this.readiness = await call(VaultService.ProjectReadiness());
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    }
  }

  clear(): void {
    this.items = [];
    this.readiness = null;
    this.viewOpen = false;
    this.finishModalOpen = false;
    this.error = null;
  }

  async openFinishModal(): Promise<void> {
    await this.load();
    this.finishModalOpen = true;
  }

  private async persist(next: StandardItem[]): Promise<void> {
    this.error = null;
    try {
      const saved = await call(VaultService.SaveStandards(next));
      this.items = saved ?? [];
      this.readiness = await call(VaultService.ProjectReadiness());
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    }
  }

  async toggleItem(id: string): Promise<void> {
    const target = this.items.find((i) => i.id === id);
    if (!target) return;
    // Enforcement: parent items with subtasks cannot be manually checked until
    // every subtask is complete.
    if ((target.subtasks ?? []).length > 0 && !target.done) {
      const allDone = (target.subtasks ?? []).every((s) => s.done);
      if (!allDone) return;
    }
    const next = this.items.map((i) => (i.id === id ? { ...i, done: !i.done } : i));
    await this.persist(next);
  }

  async toggleSubtask(itemId: string, subId: string): Promise<void> {
    const next = this.items.map((i) => {
      if (i.id !== itemId) return i;
      const subs = (i.subtasks ?? []).map((s) => (s.id === subId ? { ...s, done: !s.done } : s));
      const allDone = subs.length > 0 && subs.every((s) => s.done);
      return { ...i, subtasks: subs, done: allDone };
    });
    await this.persist(next);
  }

  async addItem(title: string): Promise<void> {
    const trimmed = title.trim();
    if (!trimmed) return;
    const next: StandardItem[] = [
      ...this.items,
      { id: uid("std"), title: trimmed, done: false, subtasks: [] },
    ];
    await this.persist(next);
  }

  async removeItem(id: string): Promise<void> {
    const next = this.items.filter((i) => i.id !== id);
    await this.persist(next);
  }

  async addSubtask(itemId: string, title: string): Promise<void> {
    const trimmed = title.trim();
    if (!trimmed) return;
    const next = this.items.map((i) => {
      if (i.id !== itemId) return i;
      const subs = [...(i.subtasks ?? []), { id: uid("sub"), title: trimmed, done: false }];
      return { ...i, subtasks: subs, done: false };
    });
    await this.persist(next);
  }

  async removeSubtask(itemId: string, subId: string): Promise<void> {
    const next = this.items.map((i) => {
      if (i.id !== itemId) return i;
      const subs = (i.subtasks ?? []).filter((s) => s.id !== subId);
      const done = subs.length > 0 ? subs.every((s) => s.done) : i.done;
      return { ...i, subtasks: subs, done };
    });
    await this.persist(next);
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
