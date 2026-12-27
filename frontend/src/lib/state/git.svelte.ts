import {
  GitService,
  call,
  type GitCloneResult,
  type GitCommitInfo,
  type GitConfig,
  type GitStatus,
} from "../ipc";

export type GitScope = "vault" | "repo";
export type GitSetupTab = "backup" | "restore";

class GitStore {
  status = $state<GitStatus | null>(null);
  commits = $state<GitCommitInfo[]>([]);
  cloneResult = $state<GitCloneResult | null>(null);
  config = $state<GitConfig>({
    defaultScope: "vault",
    remoteName: "origin",
    hasToken: false,
    maskedToken: "",
  });
  panelOpen = $state(false);
  setupTab = $state<GitSetupTab>("backup");
  loading = $state(false);
  busy = $state(false);
  error = $state<string | null>(null);
  notice = $state<string | null>(null);
  scope = $state<GitScope>("vault");

  private refreshTimer: ReturnType<typeof setTimeout> | null = null;
  private refreshSeq = 0;
  private lastSilentRefreshAt = 0;
  private silentInFlight = false;

  clear(): void {
    if (this.refreshTimer) {
      clearTimeout(this.refreshTimer);
      this.refreshTimer = null;
    }
    this.refreshSeq++;
    this.status = null;
    this.commits = [];
    this.cloneResult = null;
    this.error = null;
    this.notice = null;
    this.panelOpen = false;
  }

  scheduleRefresh(delayMs = 600): void {
    const now = Date.now();
    const minWait =
      !this.panelOpen && this.lastSilentRefreshAt > 0
        ? Math.max(0, 2500 - (now - this.lastSilentRefreshAt))
        : 0;
    const wait = Math.max(delayMs, minWait);
    if (this.refreshTimer) clearTimeout(this.refreshTimer);
    this.refreshTimer = setTimeout(() => {
      this.refreshTimer = null;
      if (this.busy) return;
      void this.refresh(this.panelOpen, true);
    }, wait);
  }

  async loadConfig(): Promise<void> {
    try {
      const cfg = await call(GitService.GetConfig());
      this.config = cfg;
      this.scope = cfg.defaultScope === "repo" ? "repo" : "vault";
    } catch {
      // Keep defaults if plugin is disabled or unavailable.
    }
  }

  async saveConfig(defaultScope: GitScope, remoteName: string, token = ""): Promise<boolean> {
    this.error = null;
    this.notice = null;
    try {
      const cfg = await call(GitService.SaveConfig(defaultScope, remoteName, token));
      this.config = cfg;
      this.scope = cfg.defaultScope === "repo" ? "repo" : "vault";
      this.notice = "Git settings saved.";
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async clearToken(): Promise<boolean> {
    this.error = null;
    try {
      this.config = await call(GitService.ClearToken());
      this.notice = "Token removed.";
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async loadCommits(): Promise<void> {
    if (!this.status?.isRepo) {
      this.commits = [];
      return;
    }
    try {
      this.commits = (await call(GitService.RecentCommits(5))) ?? [];
    } catch {
      this.commits = [];
    }
  }

  async refresh(includeCommits = this.panelOpen, silent = false): Promise<void> {
    if (silent) {
      if (this.busy || this.silentInFlight) return;
      const now = Date.now();
      const elapsed = now - this.lastSilentRefreshAt;
      if (!this.panelOpen && elapsed < 2500) {
        this.scheduleRefresh(2500 - elapsed);
        return;
      }
      this.lastSilentRefreshAt = now;
      this.silentInFlight = true;
    }
    const seq = ++this.refreshSeq;
    if (!silent) {
      this.loading = true;
      this.error = null;
    }
    try {
      if (includeCommits) {
        const [status, commits] = await Promise.all([
          call(GitService.Status()),
          call(GitService.RecentCommits(5)).catch(() => []),
        ]);
        if (seq !== this.refreshSeq) return;
        this.status = status;
        this.commits = status?.isRepo ? (commits ?? []) : [];
      } else {
        const status = await call(GitService.Status());
        if (seq !== this.refreshSeq) return;
        this.status = status;
      }
    } catch (e) {
      if (seq !== this.refreshSeq) return;
      if (!silent) {
        this.error = e instanceof Error ? e.message : String(e);
      }
    } finally {
      if (silent) {
        this.silentInFlight = false;
      } else if (seq === this.refreshSeq) {
        this.loading = false;
      }
    }
  }

  async openPanel(initialTab: GitSetupTab = "backup"): Promise<void> {
    this.setupTab = initialTab;
    this.panelOpen = true;
    this.notice = null;
    this.error = null;
    this.cloneResult = null;
    if (initialTab === "backup") {
      await Promise.all([this.loadConfig(), this.refresh(true)]);
    } else {
      await this.loadConfig();
    }
  }

  closePanel(): void {
    this.panelOpen = false;
  }

  async connect(
    target: "vault" | "parent",
    remoteUrl: string,
    createGitignore = true,
    syncNow = false,
    token = "",
  ): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    try {
      this.status = await call(GitService.Connect(target, remoteUrl, token, createGitignore));
      if (token.trim()) await this.loadConfig();
      if (syncNow) {
        const res = await call(GitService.Sync(this.scope, ""));
        this.status = res.status;
        this.notice = res.summary || "Connected & synced.";
      } else {
        this.notice = remoteUrl.trim()
          ? `Connected ${this.status.repoName} to remote.`
          : `Initialized Git repo in ${this.status.repoName}.`;
      }
      await this.loadCommits();
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async clone(url: string, targetDir: string, token = ""): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    this.cloneResult = null;
    try {
      const res = await call(GitService.Clone(url, targetDir, token));
      if (token.trim()) await this.loadConfig();
      this.cloneResult = res;
      this.notice = `Cloned ${res.repoName}. Pick a vault below to open it.`;
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async init(target: "vault" | "parent", createGitignore = true): Promise<boolean> {
    return this.connect(target, "", createGitignore, false);
  }

  async setRemote(name: string, url: string): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    try {
      this.status = await call(GitService.SetRemote(name, url));
      this.notice = "Remote updated.";
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async commit(message: string): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    let failed = false;
    try {
      this.status = await call(GitService.Commit(this.scope, message));
      this.notice = "Changes committed.";
      await this.loadCommits();
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      failed = true;
      return false;
    } finally {
      this.busy = false;
      if (failed) void this.refresh(this.panelOpen, true);
    }
  }

  async pull(): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    let failed = false;
    try {
      this.status = await call(GitService.Pull());
      this.notice = "Pulled latest changes.";
      await this.loadCommits();
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      failed = true;
      return false;
    } finally {
      this.busy = false;
      if (failed) void this.refresh(this.panelOpen, true);
    }
  }

  async push(): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    let failed = false;
    try {
      this.status = await call(GitService.Push());
      this.notice = "Pushed changes to remote.";
      await this.loadCommits();
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      failed = true;
      return false;
    } finally {
      this.busy = false;
      if (failed) void this.refresh(this.panelOpen, true);
    }
  }

  async sync(message: string): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    let failed = false;
    try {
      const res = await call(GitService.Sync(this.scope, message));
      this.status = res.status;
      this.notice = res.summary || "Synced.";
      await this.loadCommits();
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      failed = true;
      return false;
    } finally {
      this.busy = false;
      if (failed) void this.refresh(this.panelOpen, true);
    }
  }
}

export const gitStore = new GitStore();
