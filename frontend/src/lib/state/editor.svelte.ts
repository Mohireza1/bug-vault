import { VaultService, call, type FileContent } from "../ipc";
import { uiStore } from "./ui.svelte";
import { vaultStore } from "./vault.svelte";

/**
 * Manages the currently open file, dirty/saving state, debounced auto-save,
 * clipboard copy, and pasting screenshots into attachments/.
 */
class EditorStore {
  file = $state<FileContent | null>(null);
  draftText = $state("");
  dirty = $state(false);
  loading = $state(false);
  saving = $state(false);
  saveError = $state<string | null>(null);
  savedAt = $state<number | null>(null);
  copied = $state(false);

  private saveTimer: ReturnType<typeof setTimeout> | null = null;
  private copiedTimer: ReturnType<typeof setTimeout> | null = null;
  private loadSeq = 0;
  private saveSeq = 0;

  async open(relPath: string): Promise<void> {
    if (this.file?.relPath === relPath && !this.saveError) return;

    const seq = ++this.loadSeq;
    if (this.dirty) {
      const ok = await this.saveNow();
      if (!ok || seq !== this.loadSeq) return;
    }

    this.loading = true;
    this.saveError = null;
    try {
      const fc = await call(VaultService.ReadFile(relPath));
      if (seq !== this.loadSeq) return;
      this.file = fc;
      this.draftText = fc.text;
      this.dirty = false;
      this.savedAt = null;
    } catch (e) {
      if (seq !== this.loadSeq) return;
      this.file = null;
      this.draftText = "";
      this.dirty = false;
      this.saveError = e instanceof Error ? e.message : String(e);
    } finally {
      if (seq === this.loadSeq) {
        this.loading = false;
      }
    }
  }

  close(): void {
    this.loadSeq++;
    this.clearSaveTimer();
    this.file = null;
    this.draftText = "";
    this.dirty = false;
    this.loading = false;
    this.saveError = null;
  }

  updateText(next: string): void {
    if (!this.file) return;
    if (next === this.draftText) return;
    this.draftText = next;
    this.dirty = true;
    this.saveError = null;
    this.scheduleSave();
  }

  async saveNow(): Promise<boolean> {
    this.clearSaveTimer();
    const current = this.file;
    if (!current || !this.dirty) return true;
    if (
      current.kind !== "markdown" &&
      current.kind !== "bugs" &&
      current.kind !== "cases" &&
      current.kind !== "text" &&
      current.kind !== "test"
    ) {
      return true;
    }

    const seq = ++this.saveSeq;
    const payload = this.draftText;
    this.saving = true;
    this.saveError = null;
    try {
      await call(VaultService.WriteFile(current.relPath, payload));
      if (this.file?.relPath === current.relPath) {
        this.file = { ...this.file, text: payload };
        if (this.draftText === payload) {
          this.dirty = false;
        }
        this.savedAt = Date.now();
      }
      return true;
    } catch (e) {
      if (this.file?.relPath === current.relPath) {
        this.saveError = e instanceof Error ? e.message : String(e);
      }
      return false;
    } finally {
      if (seq === this.saveSeq) {
        this.saving = false;
      }
    }
  }

  async copyCurrent(): Promise<void> {
    if (!this.file) return;
    const text =
      this.file.kind === "markdown" || this.file.kind === "bugs" || this.file.kind === "text"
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
      const ext =
        file.type === "image/jpeg" ? ".jpg" : file.type === "image/webp" ? ".webp" : ".png";
      const fileName = file.name && file.name.includes(".") ? file.name : `screenshot${ext}`;
      const relPath = await call(VaultService.SaveAttachment(fileName, base64));
      await vaultStore.refreshTree();
      return { relPath, dataUrl };
    } catch (e) {
      this.saveError = e instanceof Error ? e.message : String(e);
      return null;
    }
  }

  async loadImageDataUrl(relPath: string): Promise<string | null> {
    try {
      const fc = await call(VaultService.ReadFile(relPath));
      return fc.kind === "image" ? fc.dataUrl : null;
    } catch {
      return null;
    }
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
