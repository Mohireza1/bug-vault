import { VaultService, call, type FileContent, type FileKind } from "../ipc";
import { uiStore } from "./ui.svelte";
import { vaultStore } from "./vault.svelte";

const MAX_FILE_CACHE_ENTRIES = 30;
const MAX_FILE_CACHE_BYTES = 512 * 1024;
const MAX_IMAGE_CACHE_ENTRIES = 40;

export interface EditorTab {
  relPath: string;
  name: string;
  kind: FileKind;
  file: FileContent;
  draftText: string;
  dirty: boolean;
  externalConflict?: string | null;
}

/**
 * Manages open file tabs, the currently active file, dirty/saving state,
 * debounced auto-save, clipboard copy, and pasting screenshots into attachments/.
 */
class EditorStore {
  tabs = $state<EditorTab[]>([]);
  file = $state<FileContent | null>(null);
  draftText = $state("");
  dirty = $state(false);
  loading = $state(false);
  saving = $state(false);
  // Cross-file jump targets for two-way case <-> bug navigation.
  pendingCaseJump = $state<{ relPath: string; caseId: number } | null>(null);
  pendingBugJump = $state<{ relPath: string; caseId: number } | null>(null);
  // Bumped whenever a bug-tracker action updates test-runs.json on disk.
  runnerSyncVersion = $state(0);
  // Bumped per relPath whenever a file is saved or reloaded from disk.
  fileVersion = $state<Record<string, number>>({});

  async jumpToCase(relPath: string, caseId: number): Promise<void> {
    this.pendingCaseJump = { relPath, caseId };
    await this.open(relPath);
    if (this.file?.relPath === relPath) {
      vaultStore.selectNode(relPath, false);
    } else {
      this.pendingCaseJump = null;
    }
  }

  async jumpToBugForCase(relPath: string, caseId: number): Promise<void> {
    this.pendingBugJump = { relPath, caseId };
    await this.open(relPath);
    if (this.file?.relPath === relPath) {
      vaultStore.selectNode(relPath, false);
    } else {
      this.pendingBugJump = null;
    }
  }

  saveError = $state<string | null>(null);
  savedAt = $state<number | null>(null);
  copied = $state(false);
  externalVersion = $state(0);
  externalConflict = $state<string | null>(null);

  private saveTimer: ReturnType<typeof setTimeout> | null = null;
  private copiedTimer: ReturnType<typeof setTimeout> | null = null;
  private loadSeq = 0;
  private saveSeq = 0;
  private saveChain: Promise<unknown> = Promise.resolve();
  private pendingOpenPath: string | null = null;
  private reloadEpoch = 0;
  private reloadSeqs: Record<string, number> = Object.create(null);
  private fileCache: Record<string, FileContent> = Object.create(null);
  private fileCacheOrder: string[] = [];
  private imageCache: Record<string, string> = Object.create(null);
  private imageCacheOrder: string[] = [];
  private imageInFlight: Record<string, Promise<string | null> | undefined> = Object.create(null);
  private beforeFlushHandlers = new Set<() => void | Promise<void>>();

  registerBeforeFlush(fn: () => void | Promise<void>): () => void {
    this.beforeFlushHandlers.add(fn);
    return () => {
      this.beforeFlushHandlers.delete(fn);
    };
  }

  async flushBeforeVaultChange(): Promise<boolean> {
    for (const fn of Array.from(this.beforeFlushHandlers)) {
      await fn();
    }
    return this.saveNow();
  }

  private putCache(fc: FileContent): void {
    if (!fc.relPath) return;
    if (fc.text.length > MAX_FILE_CACHE_BYTES) {
      this.removeCache(fc.relPath);
      return;
    }
    this.fileCache[fc.relPath] = fc;
    const idx = this.fileCacheOrder.indexOf(fc.relPath);
    if (idx !== -1) this.fileCacheOrder.splice(idx, 1);
    this.fileCacheOrder.push(fc.relPath);
    while (this.fileCacheOrder.length > MAX_FILE_CACHE_ENTRIES) {
      const oldest = this.fileCacheOrder.shift();
      if (oldest) delete this.fileCache[oldest];
    }
  }

  private removeCache(relPath: string): void {
    delete this.fileCache[relPath];
    const idx = this.fileCacheOrder.indexOf(relPath);
    if (idx !== -1) this.fileCacheOrder.splice(idx, 1);
    delete this.imageCache[relPath];
    const imgIdx = this.imageCacheOrder.indexOf(relPath);
    if (imgIdx !== -1) this.imageCacheOrder.splice(imgIdx, 1);
  }

  clearClosedCache(): void {
    const openSet = new Set(this.tabs.map((t) => t.relPath));
    for (const key of Object.keys(this.fileCache)) {
      if (!openSet.has(key)) this.removeCache(key);
    }
    this.imageCache = Object.create(null);
    this.imageCacheOrder = [];
  }

  private clearCache(): void {
    this.fileCache = Object.create(null);
    this.fileCacheOrder = [];
    this.imageCache = Object.create(null);
    this.imageCacheOrder = [];
    this.imageInFlight = Object.create(null);
  }

  private bumpFileVersion(relPath: string): void {
    this.fileVersion[relPath] = (this.fileVersion[relPath] ?? 0) + 1;
  }

  private syncWatchList(): void {
    const paths = this.tabs.map((t) => t.relPath);
    try {
      void call(VaultService.WatchFiles(paths)).catch(() => {
        // Ignore in browser preview / tests when backend watcher is unavailable.
      });
    } catch {
      // Ignore synchronous mock/runtime errors.
    }
  }

  private syncActiveTab(): void {
    const current = this.file;
    if (!current) return;
    const idx = this.tabs.findIndex((t) => t.relPath === current.relPath);
    if (idx !== -1) {
      this.tabs[idx] = {
        ...this.tabs[idx]!,
        file: current,
        draftText: this.draftText,
        dirty: this.dirty,
      };
    }
  }

  async open(relPath: string): Promise<void> {
    if (this.file?.relPath === relPath && !this.saveError) return;
    if (this.pendingOpenPath === relPath) return;

    this.syncActiveTab();
    const existing = this.tabs.find((t) => t.relPath === relPath);
    if (existing) {
      const seq = ++this.loadSeq;
      if (this.dirty) {
        const ok = await this.saveNow();
        if (!ok || seq !== this.loadSeq) return;
      }
      const latest = this.tabs.find((t) => t.relPath === relPath) ?? existing;
      this.loading = false;
      this.saveError = null;
      this.file = latest.file;
      this.draftText = latest.draftText;
      this.dirty = latest.dirty;
      this.externalConflict = latest.externalConflict ?? null;
      this.savedAt = null;
      return;
    }

    const seq = ++this.loadSeq;
    this.pendingOpenPath = relPath;
    if (this.dirty) {
      const ok = await this.saveNow();
      if (!ok || seq !== this.loadSeq) {
        if (this.pendingOpenPath === relPath) this.pendingOpenPath = null;
        return;
      }
    }

    const cached = this.fileCache[relPath];
    if (cached) {
      this.file = cached;
      this.draftText = cached.text;
      this.dirty = false;
      this.loading = false;
      this.saveError = null;
      this.savedAt = null;
      this.externalConflict = null;
      const tab: EditorTab = {
        relPath: cached.relPath,
        name: cached.name,
        kind: cached.kind,
        file: cached,
        draftText: cached.text,
        dirty: false,
      };
      this.tabs = [...this.tabs, tab];
      this.syncWatchList();
      // Silently revalidate in the background in case the file changed while closed.
      const epoch = this.reloadEpoch;
      const rSeq = (this.reloadSeqs[relPath] = (this.reloadSeqs[relPath] ?? 0) + 1);
      void call(VaultService.ReadFile(relPath))
        .then((fresh) => {
          if (epoch !== this.reloadEpoch || rSeq !== this.reloadSeqs[relPath]) return;
          this.putCache(fresh);
          if (fresh.text === cached.text) return;
          const idx = this.tabs.findIndex((t) => t.relPath === relPath);
          if (idx === -1) return;
          const curTab = this.tabs[idx]!;
          if (curTab.dirty) {
            const msg = "File changed on disk while you have unsaved edits.";
            this.tabs[idx] = { ...curTab, externalConflict: msg };
            if (this.file?.relPath === relPath) {
              this.externalConflict = msg;
            }
            return;
          }
          this.tabs[idx] = {
            ...curTab,
            name: fresh.name,
            kind: fresh.kind,
            file: fresh,
            draftText: fresh.text,
            dirty: false,
            externalConflict: null,
          };
          this.bumpFileVersion(relPath);
          if (this.file?.relPath === relPath && !this.dirty) {
            this.file = fresh;
            this.draftText = fresh.text;
            this.externalVersion++;
          }
        })
        .catch(() => {
          // Keep cached view on transient read errors.
        });
      if (this.pendingOpenPath === relPath) this.pendingOpenPath = null;
      return;
    }

    this.loading = true;
    this.saveError = null;
    try {
      const fc = await call(VaultService.ReadFile(relPath));
      if (seq !== this.loadSeq) return;
      this.putCache(fc);
      this.file = fc;
      this.draftText = fc.text;
      this.dirty = false;
      this.savedAt = null;
      const idx = this.tabs.findIndex((t) => t.relPath === fc.relPath);
      const tab: EditorTab = {
        relPath: fc.relPath,
        name: fc.name,
        kind: fc.kind,
        file: fc,
        draftText: fc.text,
        dirty: false,
      };
      if (idx === -1) {
        this.tabs = [...this.tabs, tab];
      } else {
        this.tabs[idx] = tab;
      }
      this.externalConflict = null;
      this.syncWatchList();
    } catch (e) {
      if (seq !== this.loadSeq) return;
      this.saveError = e instanceof Error ? e.message : String(e);
    } finally {
      if (this.pendingOpenPath === relPath) {
        this.pendingOpenPath = null;
      }
      if (seq === this.loadSeq) {
        this.loading = false;
      }
    }
  }

  async closeTab(relPath: string): Promise<void> {
    const idx = this.tabs.findIndex((t) => t.relPath === relPath);
    if (idx === -1) return;

    const isActive = this.file?.relPath === relPath;
    if (isActive && this.dirty) {
      const ok = await this.saveNow();
      if (!ok) return;
    }

    const nextTabs = this.tabs.filter((t) => t.relPath !== relPath);
    this.tabs = nextTabs;
    this.syncWatchList();

    if (!isActive) return;

    if (nextTabs.length === 0) {
      this.loadSeq++;
      this.clearSaveTimer();
      this.file = null;
      this.draftText = "";
      this.dirty = false;
      this.loading = false;
      this.saveError = null;
      this.externalConflict = null;
      return;
    }

    const fallback = nextTabs[Math.min(idx, nextTabs.length - 1)]!;
    this.file = fallback.file;
    this.draftText = fallback.draftText;
    this.dirty = fallback.dirty;
    this.externalConflict = fallback.externalConflict ?? null;
    this.saveError = null;
    this.savedAt = null;
  }

  invalidateCache(relPath: string): void {
    this.reloadSeqs[relPath] = (this.reloadSeqs[relPath] ?? 0) + 1;
    this.removeCache(relPath);
  }

  setLoadedText(relPath: string, text: string): void {
    this.reloadSeqs[relPath] = (this.reloadSeqs[relPath] ?? 0) + 1;
    if (this.file?.relPath === relPath) {
      this.clearSaveTimer();
      const updated = { ...this.file, text };
      this.file = updated;
      this.draftText = text;
      this.dirty = false;
      this.saveError = null;
      this.putCache(updated);
    }
    const idx = this.tabs.findIndex((t) => t.relPath === relPath);
    if (idx !== -1) {
      const existing = this.tabs[idx]!;
      const updated = { ...existing.file, text };
      this.tabs[idx] = {
        ...existing,
        file: updated,
        draftText: text,
        dirty: false,
      };
      this.putCache(updated);
    } else if (this.fileCache[relPath]) {
      this.putCache({ ...this.fileCache[relPath]!, text });
    }
  }

  handleRename(oldRel: string, newRel: string): void {
    const rewrite = (p: string): string => {
      if (p === oldRel) return newRel;
      if (p.startsWith(oldRel + "/")) return newRel + p.slice(oldRel.length);
      return p;
    };
    for (const key of Object.keys(this.fileCache)) {
      const updated = rewrite(key);
      if (updated !== key) {
        this.reloadSeqs[key] = (this.reloadSeqs[key] ?? 0) + 1;
        this.reloadSeqs[updated] = (this.reloadSeqs[updated] ?? 0) + 1;
        const entry = this.fileCache[key]!;
        this.removeCache(key);
        const parts = updated.split("/");
        const newName = parts[parts.length - 1] ?? entry.name;
        this.putCache({ ...entry, relPath: updated, name: newName });
      }
    }
    const nextTabs = this.tabs.map((t) => {
      const updated = rewrite(t.relPath);
      if (updated === t.relPath) return t;
      const parts = updated.split("/");
      const newName = parts[parts.length - 1] ?? t.name;
      return {
        ...t,
        relPath: updated,
        name: newName,
        file: { ...t.file, relPath: updated, name: newName },
      };
    });
    this.tabs = nextTabs;
    if (this.file) {
      const updated = rewrite(this.file.relPath);
      if (updated !== this.file.relPath) {
        const parts = updated.split("/");
        const newName = parts[parts.length - 1] ?? this.file.name;
        this.file = { ...this.file, relPath: updated, name: newName };
      }
    }
    this.syncWatchList();
  }

  closeByPrefix(prefix: string): string | null {
    const matches = (p: string): boolean => p === prefix || p.startsWith(prefix + "/");
    for (const key of Object.keys(this.fileCache)) {
      if (matches(key)) {
        this.reloadSeqs[key] = (this.reloadSeqs[key] ?? 0) + 1;
        this.removeCache(key);
      }
    }
    const removedActive = this.file ? matches(this.file.relPath) : false;
    const prevIdx = this.file ? this.tabs.findIndex((t) => t.relPath === this.file?.relPath) : -1;
    const nextTabs = this.tabs.filter((t) => !matches(t.relPath));
    this.tabs = nextTabs;
    this.syncWatchList();
    if (!removedActive) return this.file?.relPath ?? null;
    if (nextTabs.length === 0) {
      this.loadSeq++;
      this.clearSaveTimer();
      this.file = null;
      this.draftText = "";
      this.dirty = false;
      this.loading = false;
      this.saveError = null;
      this.externalConflict = null;
      return null;
    }
    const fallback = nextTabs[Math.min(Math.max(prevIdx, 0), nextTabs.length - 1)]!;
    this.file = fallback.file;
    this.draftText = fallback.draftText;
    this.dirty = fallback.dirty;
    this.externalConflict = fallback.externalConflict ?? null;
    this.saveError = null;
    this.savedAt = null;
    return fallback.relPath;
  }

  close(): void {
    this.loadSeq++;
    this.reloadEpoch++;
    this.reloadSeqs = Object.create(null);
    this.clearCache();
    this.clearSaveTimer();
    this.tabs = [];
    this.file = null;
    this.draftText = "";
    this.dirty = false;
    this.loading = false;
    this.saveError = null;
    this.externalConflict = null;
    this.syncWatchList();
  }

  async handleExternalChange(relPath: string, deleted: boolean): Promise<void> {
    this.removeCache(relPath);
    this.bumpFileVersion(relPath);
    const idx = this.tabs.findIndex((t) => t.relPath === relPath);
    if (idx === -1) return;
    const tab = this.tabs[idx]!;
    const isActive = this.file?.relPath === relPath;

    if (deleted) {
      this.reloadSeqs[relPath] = (this.reloadSeqs[relPath] ?? 0) + 1;
      this.removeCache(relPath);
      const msg = "File was removed externally.";
      this.tabs[idx] = { ...tab, externalConflict: msg };
      if (isActive) {
        this.externalConflict = msg;
      }
      return;
    }

    if (tab.dirty || (isActive && this.saving)) {
      const msg = "File changed on disk while you have unsaved edits.";
      this.tabs[idx] = { ...tab, externalConflict: msg };
      if (isActive) {
        this.externalConflict = msg;
      }
      return;
    }

    const epoch = this.reloadEpoch;
    const seq = (this.reloadSeqs[relPath] = (this.reloadSeqs[relPath] ?? 0) + 1);
    try {
      const fc = await call(VaultService.ReadFile(relPath));
      if (epoch !== this.reloadEpoch || seq !== this.reloadSeqs[relPath]) return;
      const curIdx = this.tabs.findIndex((t) => t.relPath === relPath);
      if (curIdx === -1) return;
      const curTab = this.tabs[curIdx]!;
      // Re-check dirty state after the async read so we never clobber user typing.
      if (curTab.dirty) {
        const msg = "File changed on disk while you have unsaved edits.";
        this.tabs[curIdx] = { ...curTab, externalConflict: msg };
        if (this.file?.relPath === relPath) {
          this.externalConflict = msg;
        }
        return;
      }
      this.putCache(fc);

      this.tabs[curIdx] = {
        ...curTab,
        name: fc.name,
        kind: fc.kind,
        file: fc,
        draftText: fc.text,
        dirty: false,
        externalConflict: null,
      };

      if (this.file?.relPath === relPath) {
        this.clearSaveTimer();
        this.file = fc;
        this.draftText = fc.text;
        this.dirty = false;
        this.saveError = null;
        this.externalConflict = null;
        this.externalVersion++;
      }
    } catch {
      // Ignore transient read errors while external tools are mid-write.
    }
  }

  async reloadCurrent(): Promise<void> {
    const current = this.file;
    if (!current) return;
    const relPath = current.relPath;
    const epoch = this.reloadEpoch;
    const seq = (this.reloadSeqs[relPath] = (this.reloadSeqs[relPath] ?? 0) + 1);
    this.clearSaveTimer();
    try {
      const fc = await call(VaultService.ReadFile(relPath));
      if (epoch !== this.reloadEpoch || seq !== this.reloadSeqs[relPath]) return;
      this.putCache(fc);
      if (this.file?.relPath !== relPath) return;
      this.file = fc;
      this.draftText = fc.text;
      this.dirty = false;
      this.saveError = null;
      this.externalConflict = null;
      const idx = this.tabs.findIndex((t) => t.relPath === relPath);
      if (idx !== -1) {
        this.tabs[idx] = {
          ...this.tabs[idx]!,
          name: fc.name,
          kind: fc.kind,
          file: fc,
          draftText: fc.text,
          dirty: false,
          externalConflict: null,
        };
      }
      this.externalVersion++;
    } catch (e) {
      if (this.file?.relPath === relPath) {
        this.saveError = e instanceof Error ? e.message : String(e);
      }
    }
  }

  dismissExternalConflict(): void {
    this.externalConflict = null;
    const current = this.file;
    if (!current) return;
    const idx = this.tabs.findIndex((t) => t.relPath === current.relPath);
    if (idx !== -1) {
      this.tabs[idx] = { ...this.tabs[idx]!, externalConflict: null };
    }
  }

  updateText(next: string): void {
    if (!this.file) return;
    if (next === this.draftText) return;
    const prevDirty = this.dirty;
    this.draftText = next;
    this.dirty = true;
    this.saveError = null;
    if (!prevDirty) {
      this.syncActiveTab();
    }
    this.scheduleSave();
  }

  async saveNow(): Promise<boolean> {
    this.clearSaveTimer();
    const current = this.file;
    if (!current || !this.dirty) return true;
    if (
      current.kind !== "markdown" &&
      current.kind !== "bugs" &&
      current.kind !== "tasks" &&
      current.kind !== "cases" &&
      current.kind !== "html" &&
      current.kind !== "text" &&
      current.kind !== "test"
    ) {
      return true;
    }

    const seq = ++this.saveSeq;
    const relPath = current.relPath;
    const payload = this.draftText;
    this.saving = true;
    this.saveError = null;

    const run = this.saveChain.then(async (): Promise<boolean> => {
      try {
        await call(VaultService.WriteFile(relPath, payload));
        this.reloadSeqs[relPath] = (this.reloadSeqs[relPath] ?? 0) + 1;
        this.bumpFileVersion(relPath);
        if (typeof window !== "undefined") {
          window.dispatchEvent(new CustomEvent("bugvault:file-saved"));
        }
        if (this.file?.relPath === relPath) {
          const updated = { ...this.file, text: payload };
          this.file = updated;
          if (this.draftText === payload) {
            this.dirty = false;
          }
          this.putCache(updated);
          this.syncActiveTab();
          this.savedAt = Date.now();
        }
        return true;
      } catch (e) {
        if (this.file?.relPath === relPath) {
          this.saveError = e instanceof Error ? e.message : String(e);
        }
        return false;
      } finally {
        if (seq === this.saveSeq) {
          this.saving = false;
        }
      }
    });
    this.saveChain = run.catch(() => {});
    return run;
  }

  async copyCurrent(): Promise<void> {
    if (!this.file) return;
    const text =
      this.file.kind === "markdown" ||
      this.file.kind === "bugs" ||
      this.file.kind === "tasks" ||
      this.file.kind === "cases" ||
      this.file.kind === "html" ||
      this.file.kind === "text"
        ? this.draftText
        : this.file.relPath;
    try {
      await navigator.clipboard.writeText(text);
      this.copied = true;
      if (this.copiedTimer) clearTimeout(this.copiedTimer);
      this.copiedTimer = setTimeout(() => {
        this.copied = false;
      }, 1500);
    } catch (e) {
      this.saveError = e instanceof Error ? e.message : String(e);
    }
  }

  async savePastedImage(file: File): Promise<{ relPath: string; dataUrl: string } | null> {
    try {
      const dataUrl = await readFileAsDataUrl(file);
      const comma = dataUrl.indexOf(",");
      const base64 = comma >= 0 ? dataUrl.slice(comma + 1) : dataUrl;
      const extFromMime =
        file.type === "image/jpeg"
          ? ".jpg"
          : file.type === "image/webp"
            ? ".webp"
            : file.type === "image/gif"
              ? ".gif"
              : file.type === "image/bmp"
                ? ".bmp"
                : ".png";
      const fileName =
        file.name && file.name.includes(".") ? file.name : `screenshot${extFromMime}`;
      const relPath = await call(VaultService.SaveAttachment(fileName, base64));
      await vaultStore.refreshTree();
      return { relPath, dataUrl };
    } catch (e) {
      this.saveError = e instanceof Error ? e.message : String(e);
      return null;
    }
  }

  async loadImageDataUrl(relPath: string): Promise<string | null> {
    if (!relPath) return null;
    const cached = this.imageCache[relPath];
    if (cached) {
      const idx = this.imageCacheOrder.indexOf(relPath);
      if (idx !== -1) this.imageCacheOrder.splice(idx, 1);
      this.imageCacheOrder.push(relPath);
      return cached;
    }
    const pending = this.imageInFlight[relPath];
    if (pending) return pending;
    const epoch = this.reloadEpoch;
    const promise = call(VaultService.ReadFile(relPath))
      .then((fc) => {
        if (fc.kind !== "image" || !fc.dataUrl) return null;
        if (epoch === this.reloadEpoch) {
          this.imageCache[relPath] = fc.dataUrl;
          this.imageCacheOrder.push(relPath);
          while (this.imageCacheOrder.length > MAX_IMAGE_CACHE_ENTRIES) {
            const oldest = this.imageCacheOrder.shift();
            if (oldest) delete this.imageCache[oldest];
          }
        }
        return fc.dataUrl;
      })
      .catch(() => null)
      .finally(() => {
        if (this.imageInFlight[relPath] === promise) {
          delete this.imageInFlight[relPath];
        }
      });
    this.imageInFlight[relPath] = promise;
    return promise;
  }

  private scheduleSave(): void {
    this.clearSaveTimer();
    this.saveTimer = setTimeout(() => {
      void this.saveNow();
    }, uiStore.autosaveMs);
  }

  private clearSaveTimer(): void {
    if (this.saveTimer) {
      clearTimeout(this.saveTimer);
      this.saveTimer = null;
    }
  }
}

function readFileAsDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(reader.error ?? new Error("failed to read image"));
    reader.readAsDataURL(file);
  });
}

export const editorStore = new EditorStore();
