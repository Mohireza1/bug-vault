import { StatsService, call, type StatsSnapshot, errorMessage } from "../ipc";
import { pluginsStore } from "./plugins.svelte";

export const STATS_PLUGIN_ID = "qa-stats";

export type StatsEvent =
  | "bug_logged"
  | "bug_closed"
  | "critical_bug_closed"
  | "bug_linked"
  | "screenshot_added"
  | "case_executed"
  | "case_reset"
  | "clean_sweep"
  | "release_shipped";

export interface XpFloat {
  id: number;
  amount: number;
  label: string;
}

export interface BadgeToast {
  id: number;
  badgeId: string;
  sprite: string;
  name: string;
  description: string;
}

export interface LevelUpToast {
  id: number;
  level: number;
  title: string;
}

export interface QuestToast {
  id: number;
  kind: "quest" | "chapter" | "daily";
  title: string;
  detail: string;
  xp: number;
}

const EVENT_META: Record<StatsEvent, { xp: number; label: string }> = {
  bug_logged: { xp: 10, label: "Bug logged" },
  bug_closed: { xp: 15, label: "Bug squashed" },
  critical_bug_closed: { xp: 35, label: "Critical squashed" },
  bug_linked: { xp: 10, label: "Case linked" },
  screenshot_added: { xp: 5, label: "Screenshot" },
  case_executed: { xp: 5, label: "Case run" },
  case_reset: { xp: -5, label: "Case reset" },
  clean_sweep: { xp: 40, label: "Clean sweep!" },
  release_shipped: { xp: 100, label: "Release shipped!" },
};

class StatsStore {
  snapshot = $state<StatsSnapshot | null>(null);
  modalOpen = $state(false);
  hasUnreadBadge = $state(false);
  celebrating = $state(false);
  celebrationTitle = $state("");
  loading = $state(false);
  error = $state<string | null>(null);

  // Live animated feedback queues.
  xpFloats = $state<XpFloat[]>([]);
  badgeToast = $state<BadgeToast | null>(null);
  levelUpToast = $state<LevelUpToast | null>(null);
  questToast = $state<QuestToast | null>(null);
  pulseTick = $state(0);

  private nextId = 1;
  private badgeTimer: ReturnType<typeof setTimeout> | null = null;
  private levelTimer: ReturnType<typeof setTimeout> | null = null;
  private questTimer: ReturnType<typeof setTimeout> | null = null;
  private recordChain: Promise<void> = Promise.resolve();
  private loadInFlight: Promise<void> | null = null;

  get enabled(): boolean {
    return pluginsStore.isEnabled(STATS_PLUGIN_ID);
  }

  async load(): Promise<void> {
    if (!this.enabled) return;
    if (this.loadInFlight) return this.loadInFlight;
    this.loading = true;
    this.error = null;
    const p = call(StatsService.GetSnapshot())
      .then((snap) => {
        this.snapshot = snap;
      })
      .catch((e) => {
        this.error = errorMessage(e);
      })
      .finally(() => {
        this.loading = false;
        this.loadInFlight = null;
      });
    this.loadInFlight = p;
    return p;
  }

  async openModal(): Promise<void> {
    this.modalOpen = true;
    this.hasUnreadBadge = false;
    await this.load();
  }

  closeModal(): void {
    this.modalOpen = false;
  }

  dismissBadgeToast(): void {
    if (this.badgeTimer) {
      clearTimeout(this.badgeTimer);
      this.badgeTimer = null;
    }
    this.badgeToast = null;
  }

  dismissLevelUpToast(): void {
    if (this.levelTimer) {
      clearTimeout(this.levelTimer);
      this.levelTimer = null;
    }
    this.levelUpToast = null;
  }

  dismissQuestToast(): void {
    if (this.questTimer) {
      clearTimeout(this.questTimer);
      this.questTimer = null;
    }
    this.questToast = null;
  }

  private showQuestToast(toast: Omit<QuestToast, "id">): void {
    if (this.questTimer) clearTimeout(this.questTimer);
    this.questToast = { id: this.nextId++, ...toast };
    this.questTimer = setTimeout(() => {
      this.questToast = null;
    }, 4500);
  }

  private pushXpFloat(event: StatsEvent, actualGain?: number): void {
    const meta = EVENT_META[event];
    const id = this.nextId++;
    const amount =
      event === "case_reset"
        ? actualGain !== undefined
          ? actualGain
          : meta.xp
        : actualGain && actualGain > 0
          ? actualGain
          : meta.xp;
    if (event === "case_reset" && amount === 0) return;
    this.xpFloats = [...this.xpFloats.slice(-3), { id, amount, label: meta.label }];
    this.pulseTick += 1;
    setTimeout(() => {
      this.xpFloats = this.xpFloats.filter((f) => f.id !== id);
    }, 1500);
  }

  record(event: StatsEvent): Promise<void> {
    if (!this.enabled) return Promise.resolve();
    const task = this.recordChain.then(async () => {
      if (!this.enabled) return;
      const prev = this.snapshot;
      try {
        const snap = await call(StatsService.RecordEvent(event));
        const gain = prev ? snap.xp - prev.xp : undefined;
        this.snapshot = snap;
        this.pushXpFloat(event, gain);

        if (prev && event !== "case_reset") {
          // Story chapter completion toast
          if (
            snap.story &&
            prev.story &&
            (snap.story.stage > prev.story.stage || (!prev.story.completed && snap.story.completed))
          ) {
            this.showQuestToast({
              kind: "chapter",
              title: `Chapter ${prev.story.stage} Complete`,
              detail: prev.story.title,
              xp: prev.story.rewardXp,
            });
          } else if (snap.story?.quests && prev.story?.quests) {
            // Individual story quest completion toast
            const prevDone = new Set(prev.story.quests.filter((q) => q.done).map((q) => q.id));
            const newlyDone = snap.story.quests.filter((q) => q.done && !prevDone.has(q.id));
            const q = newlyDone[0];
            if (q) {
              const extra = newlyDone.length - 1;
              this.showQuestToast({
                kind: "quest",
                title: extra > 0 ? `${q.title} (+${extra} more)` : q.title,
                detail: q.detail,
                xp: q.bonusXp,
              });
            }
          }

          // Daily quest completion toast
          if (snap.quests && prev.quests) {
            const prevDailyDone = new Set(prev.quests.filter((q) => q.done).map((q) => q.id));
            const newlyDaily = snap.quests.filter((q) => q.done && !prevDailyDone.has(q.id));
            const dq = newlyDaily[0];
            if (dq) {
              const extra = newlyDaily.length - 1;
              this.showQuestToast({
                kind: "daily",
                title: extra > 0 ? `${dq.title} (+${extra} more)` : dq.title,
                detail: dq.detail,
                xp: dq.bonusXp,
              });
            }
          }
        }

        if (prev && snap.level.level > prev.level.level) {
          if (this.levelTimer) clearTimeout(this.levelTimer);
          this.levelUpToast = {
            id: this.nextId++,
            level: snap.level.level,
            title: snap.level.title,
          };
          this.levelTimer = setTimeout(() => {
            this.levelUpToast = null;
          }, 4200);
        }

        const firstNew = snap.newBadges?.[0];
        if (firstNew) {
          this.hasUnreadBadge = true;
          const badge = snap.badges?.find((b) => b.id === firstNew);
          if (badge) {
            if (this.badgeTimer) clearTimeout(this.badgeTimer);
            const extra = (snap.newBadges?.length ?? 1) - 1;
            this.badgeToast = {
              id: this.nextId++,
              badgeId: badge.id,
              sprite: badge.sprite || badge.id,
              name: extra > 0 ? `${badge.name} (+${extra} more)` : badge.name,
              description: badge.description,
            };
            this.badgeTimer = setTimeout(() => {
              this.badgeToast = null;
            }, 4200);
          }
        }
      } catch {
        // Non-fatal: gamification never interrupts QA workflows.
      }
    });
    this.recordChain = task;
    return task;
  }

  reset(): Promise<void> {
    if (!this.enabled) return Promise.resolve();
    const task = this.recordChain.then(async () => {
      if (!this.enabled) return;
      this.error = null;
      try {
        this.snapshot = await call(StatsService.Reset());
        this.hasUnreadBadge = false;
        this.xpFloats = [];
        this.dismissBadgeToast();
        this.dismissLevelUpToast();
        this.dismissQuestToast();
      } catch (e) {
        this.error = errorMessage(e);
      }
    });
    this.recordChain = task;
    return task;
  }

  triggerCelebration(vaultName: string): void {
    if (!this.enabled) return;
    this.celebrationTitle = vaultName || "Release";
    this.celebrating = true;
    void this.record("release_shipped");
  }

  closeCelebration(): void {
    this.celebrating = false;
  }
}

export const statsStore = new StatsStore();
