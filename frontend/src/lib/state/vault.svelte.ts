import {
  VaultService,
  call,
  type SourceNode,
  type TreeNode,
  type VaultEntry,
  type VaultProtocol,
  type VaultSource,
  type VaultState,
  type VaultTemplate,
} from "../ipc";

/**
 * Reactive store (Svelte 5 runes) for the active project vault, recent vaults,
 * templates, linked source directories, and in-app file tree.
 */
class VaultStore {
  activePath = $state("");
  defaultParent = $state("");
  vaults = $state<VaultEntry[]>([]);
  templates = $state<VaultTemplate[]>([]);
  protocols = $state<VaultProtocol[]>([]);
  tree = $state<TreeNode[]>([]);
  sources = $state<SourceNode[]>([]);
  selectedPath = $state<string | null>(null);
  skipAutoOpen = false;
  expanded = $state<Record<string, boolean>>({});
  clipboard = $state<{ path: string; mode: "copy" | "cut" } | null>(null);
  sourcesCopied = $state(false);

  loading = $state(true);
  busy = $state(false);
  error = $state<string | null>(null);
  newModalOpen = $state(false);

  private copiedTimer: ReturnType<typeof setTimeout> | null = null;
  private beforeVaultChange: (() => Promise<boolean>) | null = null;
  private onRenameEntry: ((oldRel: string, newRel: string) => void) | null = null;
  private onDeletePrefix: ((prefix: string) => string | null) | null = null;
  private refreshInFlight = false;
  private refreshQueued = false;
  private stateSeq = 0;

  activeVault = $derived(this.vaults.find((v) => v.path === this.activePath) ?? null);

  setBeforeVaultChange(fn: (() => Promise<boolean>) | null): void {
    this.beforeVaultChange = fn;
  }

  setTabHandlers(
    onRename: ((oldRel: string, newRel: string) => void) | null,
    onDeletePrefix: ((prefix: string) => string | null) | null,
  ): void {
    this.onRenameEntry = onRename;
    this.onDeletePrefix = onDeletePrefix;
  }

  private async flushBeforeChange(): Promise<boolean> {
    if (!this.beforeVaultChange) return true;
    return this.beforeVaultChange();
  }

  private applyState(s: VaultState): void {
    this.stateSeq++;
    const switched = this.activePath !== s.activePath;
    this.activePath = s.activePath;
    this.defaultParent = s.defaultParent;
    this.vaults = s.vaults ?? [];
    this.templates = s.templates ?? [];
    this.protocols = s.protocols ?? [];
    this.tree = s.tree ?? [];
    this.sources = s.sources ?? [];
    if (switched) {
      this.selectedPath = null;
      this.expanded = {};
      this.clipboard = null;
    }
  }

  async load(): Promise<void> {
    this.loading = true;
    this.error = null;
    try {
      const s = await call(VaultService.State());
      this.applyState(s);
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    } finally {
      this.loading = false;
    }
  }

  async pickFolder(title: string, startDir = ""): Promise<string> {
    try {
      return await call(VaultService.PickFolder(title, startDir));
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return "";
    }
  }

  async pickFile(title: string, startDir = ""): Promise<string> {
    try {
      return await call(VaultService.PickFile(title, startDir));
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return "";
    }
  }

  async createVault(
    parentDir: string,
    name: string,
    templateId: string,
    protocolId = "",
    sources: VaultSource[] = [],
  ): Promise<boolean> {
    if (!(await this.flushBeforeChange())) return false;
    this.busy = true;
    this.error = null;
    try {
      const s = await call(
        VaultService.CreateVault(parentDir, name, templateId, protocolId, sources),
      );
      this.applyState(s);
      this.newModalOpen = false;
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async saveProtocol(protocol: VaultProtocol): Promise<boolean> {
    this.error = null;
    try {
      this.protocols = (await call(VaultService.SaveProtocol(protocol))) ?? [];
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async deleteProtocol(id: string): Promise<boolean> {
    this.error = null;
    try {
      this.protocols = (await call(VaultService.DeleteProtocol(id))) ?? [];
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async addSource(dirPath?: string, displayName = ""): Promise<boolean> {
    const target = dirPath?.trim() || (await this.pickFolder("Add Source Folder", ""));
    if (!target) return false;
    this.error = null;
    try {
      const s = await call(VaultService.AddSource(target, displayName));
      this.applyState(s);
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async addSourceFile(): Promise<boolean> {
    const target = await this.pickFile("Add Source File", "");
    if (!target) return false;
    return this.addSource(target, "");
  }

  async removeSource(id: string): Promise<void> {
    this.error = null;
    try {
      const s = await call(VaultService.RemoveSource(id));
      const prefix = `@src/${id}`;
      const fallback = this.onDeletePrefix ? this.onDeletePrefix(prefix) : null;
      if (
        this.selectedPath &&
        (this.selectedPath === prefix || this.selectedPath.startsWith(prefix + "/"))
      ) {
        this.selectedPath = fallback;
      }
      this.applyState(s);
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    }
  }

  async copyAllSourcePaths(): Promise<void> {
    if (this.sources.length === 0) return;
    const text = this.sources.map((s) => s.path).join("\n");
    try {
      await navigator.clipboard.writeText(text);
      this.sourcesCopied = true;
      if (this.copiedTimer) clearTimeout(this.copiedTimer);
      this.copiedTimer = setTimeout(() => {
        this.sourcesCopied = false;
      }, 1500);
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    }
  }

  async openExisting(): Promise<boolean> {
    const dir = await this.pickFolder("Open Vault Folder", this.defaultParent);
    if (!dir) return false;
    return this.switchVault(dir);
  }

  async switchVault(path: string): Promise<boolean> {
    if (path !== this.activePath && !(await this.flushBeforeChange())) return false;
    this.busy = true;
    this.error = null;
    try {
      const s = await call(VaultService.OpenVault(path));
      this.applyState(s);
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    } finally {
      this.busy = false;
    }
  }

  async removeVault(path: string): Promise<void> {
    if (path === this.activePath && !(await this.flushBeforeChange())) return;
    this.error = null;
    try {
      const s = await call(VaultService.RemoveVault(path));
      this.applyState(s);
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    }
  }

  async refreshTree(silent = false): Promise<void> {
    if (!this.activePath) return;
    if (this.refreshInFlight) {
      this.refreshQueued = true;
      return;
    }
    const seq = this.stateSeq;
    const startedVault = this.activePath;
    this.refreshInFlight = true;
    if (!silent) this.error = null;
    try {
      const s = await call(VaultService.TreeAndSources());
      // Discard stale refresh responses if any mutation or vault switch occurred in flight.
      if (seq !== this.stateSeq || this.activePath !== startedVault) return;
      if (s.activePath !== startedVault) return;
      this.tree = s.tree ?? [];
      this.sources = s.sources ?? [];
    } catch (e) {
      if (!silent && seq === this.stateSeq) {
        this.error = e instanceof Error ? e.message : String(e);
      }
    } finally {
      this.refreshInFlight = false;
      if (this.refreshQueued) {
        this.refreshQueued = false;
        if (this.activePath) {
          void this.refreshTree(true);
        }
      }
    }
  }

  async createFile(relPath: string, initialContent = ""): Promise<boolean> {
    this.stateSeq++;
    this.error = null;
    try {
      this.tree = (await call(VaultService.CreateFile(relPath))) ?? [];
      if (initialContent) {
        await call(VaultService.WriteFile(relPath, initialContent));
      }
      this.selectedPath = relPath;
      this.expandParents(relPath);
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async createFolder(relPath: string): Promise<boolean> {
    this.stateSeq++;
    this.error = null;
    try {
      this.tree = (await call(VaultService.CreateFolder(relPath))) ?? [];
      this.expanded[relPath] = true;
      this.expandParents(relPath);
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  private remapPathState(oldRel: string, newRel: string): void {
    this.onRenameEntry?.(oldRel, newRel);

    if (this.selectedPath === oldRel) {
      this.selectedPath = newRel;
    } else if (this.selectedPath && this.selectedPath.startsWith(oldRel + "/")) {
      this.selectedPath = newRel + this.selectedPath.slice(oldRel.length);
    }

    const nextExpanded: Record<string, boolean> = {};
    for (const [k, v] of Object.entries(this.expanded)) {
      if (k === oldRel) {
        nextExpanded[newRel] = v;
      } else if (k.startsWith(oldRel + "/")) {
        nextExpanded[newRel + k.slice(oldRel.length)] = v;
      } else {
        nextExpanded[k] = v;
      }
    }
    this.expanded = nextExpanded;

    if (this.clipboard) {
      if (this.clipboard.path === oldRel) {
        this.clipboard = { ...this.clipboard, path: newRel };
      } else if (this.clipboard.path.startsWith(oldRel + "/")) {
        this.clipboard = {
          ...this.clipboard,
          path: newRel + this.clipboard.path.slice(oldRel.length),
        };
      }
    }
  }

  async renameEntry(oldRel: string, newName: string): Promise<boolean> {
    this.stateSeq++;
    this.error = null;
    try {
      this.tree = (await call(VaultService.RenameEntry(oldRel, newName))) ?? [];
      const parts = oldRel.split("/");
      parts[parts.length - 1] = newName.trim();
      const newRel = parts.join("/");
      this.remapPathState(oldRel, newRel);
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async deleteEntry(relPath: string): Promise<boolean> {
    this.stateSeq++;
    this.error = null;
    try {
      this.tree = (await call(VaultService.DeleteEntry(relPath))) ?? [];
      const fallback = this.onDeletePrefix ? this.onDeletePrefix(relPath) : null;
      if (
        this.selectedPath === relPath ||
        (this.selectedPath && this.selectedPath.startsWith(relPath + "/"))
      ) {
        this.selectedPath = fallback;
      }
      if (
        this.clipboard &&
        (this.clipboard.path === relPath || this.clipboard.path.startsWith(relPath + "/"))
      ) {
        this.clipboard = null;
      }
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  copyEntry(relPath: string): void {
    if (!relPath || relPath.startsWith("@src/")) return;
    this.clipboard = { path: relPath, mode: "copy" };
  }

  cutEntry(relPath: string): void {
    if (!relPath || relPath.startsWith("@src/")) return;
    this.clipboard = { path: relPath, mode: "cut" };
  }

  clearClipboard(): void {
    this.clipboard = null;
  }

  async pasteEntry(destDirRel: string): Promise<boolean> {
    const clip = this.clipboard;
    if (!clip) return false;
    if (destDirRel.startsWith("@src/")) return false;
    this.stateSeq++;
    this.error = null;
    try {
      if (clip.mode === "copy") {
        const res = await call(VaultService.CopyEntry(clip.path, destDirRel));
        this.tree = res.tree ?? [];
        this.selectedPath = res.relPath;
        this.expandParents(res.relPath);
        return true;
      }
      const res = await call(VaultService.MoveEntry(clip.path, destDirRel));
      this.tree = res.tree ?? [];
      this.clipboard = null;
      this.remapPathState(clip.path, res.relPath);
      this.expandParents(res.relPath);
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  async addToGitignore(relPath: string): Promise<boolean> {
    if (!relPath || relPath.startsWith("@src/")) return false;
    this.error = null;
    try {
      const added = await call(VaultService.AddToGitignore(relPath));
      if (added) {
        await this.refreshTree(true);
      }
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }

  toggleDir(relPath: string): void {
    this.expanded[relPath] = !this.expanded[relPath];
  }

  private collectDirPaths(nodes: TreeNode[], out: string[]): void {
    for (const node of nodes) {
      if (node.isDir) {
        out.push(node.relPath);
        if (node.children) this.collectDirPaths(node.children, out);
      }
    }
  }

  expandAllTree(): void {
    const dirs: string[] = [];
    this.collectDirPaths(this.tree, dirs);
    const next: Record<string, boolean> = { ...this.expanded };
    for (const d of dirs) next[d] = true;
    this.expanded = next;
  }

  collapseAllTree(): void {
    const next: Record<string, boolean> = {};
    for (const [k, v] of Object.entries(this.expanded)) {
      if (k.startsWith("@src/")) next[k] = v;
    }
    this.expanded = next;
  }

  expandAllSources(): void {
    const next: Record<string, boolean> = { ...this.expanded };
    for (const src of this.sources) {
      if (!src.isDir) continue;
      next[`@src/${src.id}`] = true;
      const dirs: string[] = [];
      if (src.children) this.collectDirPaths(src.children, dirs);
      for (const d of dirs) next[d] = true;
    }
    this.expanded = next;
  }

  collapseAllSources(): void {
    const next: Record<string, boolean> = {};
    for (const [k, v] of Object.entries(this.expanded)) {
      if (!k.startsWith("@src/")) next[k] = v;
    }
    this.expanded = next;
  }

  async openInExplorer(relPath: string): Promise<void> {
    try {
      await call(VaultService.OpenInExplorer(relPath));
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    }
  }

  selectNode(relPath: string, autoOpen = true): void {
    this.skipAutoOpen = !autoOpen;
    this.selectedPath = relPath;
  }

  clearError(): void {
    this.error = null;
  }

  private expandParents(relPath: string): void {
    const parts = relPath.split("/");
    for (let i = 1; i < parts.length; i++) {
      this.expanded[parts.slice(0, i).join("/")] = true;
    }
  }
}

export const vaultStore = new VaultStore();
