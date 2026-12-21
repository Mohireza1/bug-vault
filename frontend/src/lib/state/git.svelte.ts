import { GitService, call, type GitConfig, type GitStatus } from "../ipc";

export type GitScope = "vault" | "repo";

class GitStore {
  status = $state<GitStatus | null>(null);
  config = $state<GitConfig>({ defaultScope: "vault", remoteName: "origin" });
  panelOpen = $state(false);
  loading = $state(false);
  busy = $state(false);
  error = $state<string | null>(null);
  notice = $state<string | null>(null);
  scope = $state<GitScope>("vault");

  clear(): void {
    this.status = null;
    this.error = null;
    this.notice = null;
    this.panelOpen = false;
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

  async saveConfig(defaultScope: GitScope, remoteName: string): Promise<boolean> {
    this.error = null;
    this.notice = null;
    try {
      const cfg = await call(GitService.SaveConfig(defaultScope, remoteName));
      this.config = cfg;
      this.scope = cfg.defaultScope === "repo" ? "repo" : "vault";
      this.notice = "Git settings saved.";
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async refresh(): Promise<void> {
    this.loading = true;
    this.error = null;
    try {
      this.status = await call(GitService.Status());
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    } finally {
      this.loading = false;
    }
  }

  async openPanel(): Promise<void> {
    this.panelOpen = true;
    this.notice = null;
    await Promise.all([this.loadConfig(), this.refresh()]);
  }

  closePanel(): void {
    this.panelOpen = false;
  }

  async init(target: "vault" | "parent", createGitignore = true): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    try {
      this.status = await call(GitService.Init(target, createGitignore));
      this.notice =
        target === "parent"
          ? `Initialized shared Git repo in ${this.status.repoName}.`
          : `Initialized Git repo in ${this.status.repoName}.`;
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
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
    try {
      this.status = await call(GitService.Commit(this.scope, message));
      this.notice = "Changes committed.";
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async pull(): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    try {
      this.status = await call(GitService.Pull());
      this.notice = "Pulled latest changes.";
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async push(): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    try {
      this.status = await call(GitService.Push());
      this.notice = "Pushed changes to remote.";
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async sync(message: string): Promise<boolean> {
    this.busy = true;
    this.error = null;
    this.notice = null;
    try {
      const res = await call(GitService.Sync(this.scope, message));
      this.status = res.status;
      this.notice = res.summary || "Synced.";
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }
}

export const gitStore = new GitStore();
