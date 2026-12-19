const STORAGE_KEY = "bugvault:ui-scale";
const MIN_SCALE = 0.8;
const MAX_SCALE = 1.6;
const STEP = 0.1;

function clampScale(value: number): number {
  const rounded = Math.round(value * 10) / 10;
  return Math.min(MAX_SCALE, Math.max(MIN_SCALE, rounded));
}

function readInitialScale(): number {
  if (typeof localStorage === "undefined") return 1;
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    const parsed = raw ? Number(raw) : NaN;
    return Number.isFinite(parsed) ? clampScale(parsed) : 1;
  } catch {
    return 1;
  }
}

/**
 * Reactive UI zoom state persisted in localStorage.
 * Ctrl+= / Ctrl++ zooms in, Ctrl+- zooms out, Ctrl+0 resets to 100%.
 */
class UiStore {
  scale = $state(readInitialScale());
  percent = $derived(Math.round(this.scale * 100));

  apply(): void {
    if (typeof document !== "undefined") {
      document.documentElement.style.zoom = String(this.scale);
    }
  }

  setScale(value: number): void {
    this.scale = clampScale(value);
    if (typeof localStorage !== "undefined") {
      try {
        localStorage.setItem(STORAGE_KEY, String(this.scale));
      } catch {
        // Ignore storage quota or restricted-context errors.
      }
    }
    this.apply();
  }

  zoomIn(): void {
    this.setScale(this.scale + STEP);
  }

  zoomOut(): void {
    this.setScale(this.scale - STEP);
  }

  resetZoom(): void {
    this.setScale(1);
  }
}

export const uiStore = new UiStore();
