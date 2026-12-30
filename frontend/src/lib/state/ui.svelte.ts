const SCALE_KEY = "bugvault:ui-scale";
const SIDEBAR_KEY = "bugvault:sidebar-width";
const RUNNER_KEY = "bugvault:runner-width";
const SOURCES_KEY = "bugvault:sources-height";
const SOURCES_COLLAPSED_KEY = "bugvault:sources-collapsed";
const AUTOSAVE_KEY = "bugvault:autosave-ms";
const FONT_KEY = "bugvault:ui-font";
const FONT_SIZE_KEY = "bugvault:ui-font-size";
const BUG_ADD_POS_KEY = "bugvault:bug-add-position";
const BUG_BATCH_ENABLED_KEY = "bugvault:bug-batch-enabled";
const BUG_BATCH_GAP_MIN_KEY = "bugvault:bug-batch-gap-minutes";
const MD_TOOLBAR_KEY = "bugvault:md-toolbar";
const MD_OUTLINE_KEY = "bugvault:md-outline";
const ANIM_ENABLED_KEY = "bugvault:anim-enabled";
const ANIM_LISTS_KEY = "bugvault:anim-lists";
const ANIM_MODALS_KEY = "bugvault:anim-modals";
const ANIM_MENUS_KEY = "bugvault:anim-menus";
const ANIM_TABS_KEY = "bugvault:anim-tabs";
const ANIM_MICRO_KEY = "bugvault:anim-micro";
const TUTORIAL_DONE_KEY = "bugvault:tutorial-done";

export type UiFont = "vazirmatn" | "system" | "mono";
export type BugAddPosition = "top" | "bottom";

export const FONT_OPTIONS: readonly { id: UiFont; label: string; css: string }[] = [
  {
    id: "vazirmatn",
    label: "Vazirmatn",
    css: '"Vazirmatn Variable", "Vazirmatn", "Segoe UI Variable Text", "Segoe UI", system-ui, -apple-system, Ubuntu, sans-serif',
  },
  {
    id: "system",
    label: "System",
    css: '"Segoe UI Variable Text", "Segoe UI", "Vazirmatn Variable", "Vazirmatn", system-ui, -apple-system, Ubuntu, sans-serif',
  },
  {
    id: "mono",
    label: "Mono",
    css: '"JetBrains Mono", "JetBrainsMono NF", "Ubuntu Sans Mono", "Fira Code", Consolas, "Vazirmatn Variable", "Vazirmatn", ui-monospace, monospace',
  },
] as const;

export const DEFAULT_UI_FONT: UiFont = "vazirmatn";

function readFont(): UiFont {
  if (typeof localStorage === "undefined") return DEFAULT_UI_FONT;
  try {
    const raw = localStorage.getItem(FONT_KEY);
    if (raw === "vazirmatn" || raw === "system" || raw === "mono") return raw;
  } catch {
    // Ignore storage errors.
  }
  return DEFAULT_UI_FONT;
}

function readBugAddPosition(): BugAddPosition {
  if (typeof localStorage === "undefined") return "top";
  try {
    const raw = localStorage.getItem(BUG_ADD_POS_KEY);
    if (raw === "top" || raw === "bottom") return raw;
  } catch {
    // Ignore storage errors.
  }
  return "top";
}

export const MIN_SCALE = 0.8;
export const MAX_SCALE = 2.0;
const SCALE_STEP = 0.1;

export const MIN_FONT_SIZE = 11;
export const MAX_FONT_SIZE = 18;
export const DEFAULT_FONT_SIZE = 13;

export const MIN_SIDEBAR_WIDTH = 180;
export const MAX_SIDEBAR_WIDTH = 480;
export const DEFAULT_SIDEBAR_WIDTH = 240;

export const MIN_RUNNER_WIDTH = 320;
export const MAX_RUNNER_WIDTH = 760;
export const DEFAULT_RUNNER_WIDTH = 460;

export const MIN_SOURCES_HEIGHT = 72;
export const MAX_SOURCES_HEIGHT = 500;
export const DEFAULT_SOURCES_HEIGHT = 180;

export const MIN_BUG_BATCH_GAP_MINUTES = 1;
export const MAX_BUG_BATCH_GAP_MINUTES = 1440;
export const DEFAULT_BUG_BATCH_GAP_MINUTES = 20;

export const AUTOSAVE_OPTIONS = [500, 1000, 1500, 3000] as const;
export const DEFAULT_AUTOSAVE_MS = 1500;

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

function readNumber(key: string, fallback: number): number {
  if (typeof localStorage === "undefined") return fallback;
  try {
    const raw = localStorage.getItem(key);
    const parsed = raw ? Number(raw) : NaN;
    return Number.isFinite(parsed) ? parsed : fallback;
  } catch {
    return fallback;
  }
}

function writeNumber(key: string, value: number): void {
  if (typeof localStorage === "undefined") return;
  try {
    localStorage.setItem(key, String(value));
  } catch {
    // Ignore storage quota or restricted-context errors.
  }
}

/**
 * Reactive UI preferences persisted in localStorage:
 * - UI zoom (Ctrl+= / Ctrl+- / Ctrl+0)
 * - Resizable sidebar width
 * - Auto-save debounce delay
 * - Settings modal open state
 */
class UiStore {
  scale = $state(clamp(Math.round(readNumber(SCALE_KEY, 1) * 10) / 10, MIN_SCALE, MAX_SCALE));
  percent = $derived(Math.round(this.scale * 100));

  sidebarWidth = $state(
    clamp(
      Math.round(readNumber(SIDEBAR_KEY, DEFAULT_SIDEBAR_WIDTH)),
      MIN_SIDEBAR_WIDTH,
      MAX_SIDEBAR_WIDTH,
    ),
  );

  runnerWidth = $state(
    clamp(
      Math.round(readNumber(RUNNER_KEY, DEFAULT_RUNNER_WIDTH)),
      MIN_RUNNER_WIDTH,
      MAX_RUNNER_WIDTH,
    ),
  );

  sourcesHeight = $state(
    clamp(
      Math.round(readNumber(SOURCES_KEY, DEFAULT_SOURCES_HEIGHT)),
      MIN_SOURCES_HEIGHT,
      MAX_SOURCES_HEIGHT,
    ),
  );

  sourcesCollapsed = $state(readNumber(SOURCES_COLLAPSED_KEY, 0) === 1);
  sidebarHidden = $state(false);

  autosaveMs = $state(
    AUTOSAVE_OPTIONS.includes(readNumber(AUTOSAVE_KEY, DEFAULT_AUTOSAVE_MS) as 500)
      ? readNumber(AUTOSAVE_KEY, DEFAULT_AUTOSAVE_MS)
      : DEFAULT_AUTOSAVE_MS,
  );

  font = $state<UiFont>(readFont());
  fontSize = $state(
    clamp(Math.round(readNumber(FONT_SIZE_KEY, DEFAULT_FONT_SIZE)), MIN_FONT_SIZE, MAX_FONT_SIZE),
  );
  bugAddPosition = $state<BugAddPosition>(readBugAddPosition());
  bugBatchSeparatorEnabled = $state<boolean>(readNumber(BUG_BATCH_ENABLED_KEY, 1) === 1);
  bugBatchGapMinutes = $state<number>(
    clamp(
      Math.round(readNumber(BUG_BATCH_GAP_MIN_KEY, DEFAULT_BUG_BATCH_GAP_MINUTES)),
      MIN_BUG_BATCH_GAP_MINUTES,
      MAX_BUG_BATCH_GAP_MINUTES,
    ),
  );
  mdToolbarVisible = $state<boolean>(readNumber(MD_TOOLBAR_KEY, 0) === 1);
  mdOutlineVisible = $state<boolean>(readNumber(MD_OUTLINE_KEY, 0) === 1);

  animationsEnabled = $state<boolean>(readNumber(ANIM_ENABLED_KEY, 1) === 1);
  animLists = $state<boolean>(readNumber(ANIM_LISTS_KEY, 1) === 1);
  animModals = $state<boolean>(readNumber(ANIM_MODALS_KEY, 1) === 1);
  animMenus = $state<boolean>(readNumber(ANIM_MENUS_KEY, 1) === 1);
  animTabs = $state<boolean>(readNumber(ANIM_TABS_KEY, 1) === 1);
  animMicro = $state<boolean>(readNumber(ANIM_MICRO_KEY, 1) === 1);

  listsAnimated = $derived(this.animationsEnabled && this.animLists);
  modalsAnimated = $derived(this.animationsEnabled && this.animModals);
  menusAnimated = $derived(this.animationsEnabled && this.animMenus);
  tabsAnimated = $derived(this.animationsEnabled && this.animTabs);
  microAnimated = $derived(this.animationsEnabled && this.animMicro);

  flipDuration(ms = 150): number {
    return this.listsAnimated ? ms : 0;
  }

  settingsOpen = $state(false);
  tutorialOpen = $state(false);
  tutorialDone = $state(readNumber(TUTORIAL_DONE_KEY, 0) === 1);

  openTutorial(): void {
    this.settingsOpen = false;
    this.tutorialOpen = true;
  }

  markTutorialDone(): void {
    this.tutorialDone = true;
    writeNumber(TUTORIAL_DONE_KEY, 1);
    this.tutorialOpen = false;
  }

  apply(): void {
    if (typeof document !== "undefined") {
      document.documentElement.style.zoom = String(this.scale);
      const opt = FONT_OPTIONS.find((f) => f.id === this.font) ?? FONT_OPTIONS[0]!;
      document.documentElement.style.setProperty("--font-sans", opt.css);
      document.documentElement.style.setProperty(
        "--font-scale",
        String(this.fontSize / DEFAULT_FONT_SIZE),
      );
      document.documentElement.dataset.animations = this.animationsEnabled ? "on" : "off";
      document.documentElement.dataset.animLists = this.animLists ? "on" : "off";
      document.documentElement.dataset.animModals = this.animModals ? "on" : "off";
      document.documentElement.dataset.animMenus = this.animMenus ? "on" : "off";
      document.documentElement.dataset.animTabs = this.animTabs ? "on" : "off";
      document.documentElement.dataset.animMicro = this.animMicro ? "on" : "off";
    }
  }

  setAnimationsEnabled(enabled: boolean): void {
    this.animationsEnabled = enabled;
    writeNumber(ANIM_ENABLED_KEY, enabled ? 1 : 0);
    this.apply();
  }

  setAnimCategory(
    category: "lists" | "modals" | "menus" | "tabs" | "micro",
    enabled: boolean,
  ): void {
    const val = enabled ? 1 : 0;
    if (category === "lists") {
      this.animLists = enabled;
      writeNumber(ANIM_LISTS_KEY, val);
    } else if (category === "modals") {
      this.animModals = enabled;
      writeNumber(ANIM_MODALS_KEY, val);
    } else if (category === "menus") {
      this.animMenus = enabled;
      writeNumber(ANIM_MENUS_KEY, val);
    } else if (category === "tabs") {
      this.animTabs = enabled;
      writeNumber(ANIM_TABS_KEY, val);
    } else {
      this.animMicro = enabled;
      writeNumber(ANIM_MICRO_KEY, val);
    }
    this.apply();
  }

  resetAnimations(): void {
    this.animationsEnabled = true;
    this.animLists = true;
    this.animModals = true;
    this.animMenus = true;
    this.animTabs = true;
    this.animMicro = true;
    writeNumber(ANIM_ENABLED_KEY, 1);
    writeNumber(ANIM_LISTS_KEY, 1);
    writeNumber(ANIM_MODALS_KEY, 1);
    writeNumber(ANIM_MENUS_KEY, 1);
    writeNumber(ANIM_TABS_KEY, 1);
    writeNumber(ANIM_MICRO_KEY, 1);
    this.apply();
  }

  setFontSize(px: number): void {
    this.fontSize = clamp(Math.round(px), MIN_FONT_SIZE, MAX_FONT_SIZE);
    writeNumber(FONT_SIZE_KEY, this.fontSize);
    this.apply();
  }

  resetFontSize(): void {
    this.setFontSize(DEFAULT_FONT_SIZE);
  }

  setFont(next: UiFont): void {
    this.font = next;
    if (typeof localStorage !== "undefined") {
      try {
        localStorage.setItem(FONT_KEY, next);
      } catch {
        // Ignore storage errors.
      }
    }
    this.apply();
  }

  toggleBugAddPosition(): void {
    this.bugAddPosition = this.bugAddPosition === "top" ? "bottom" : "top";
    if (typeof localStorage !== "undefined") {
      try {
        localStorage.setItem(BUG_ADD_POS_KEY, this.bugAddPosition);
      } catch {
        // Ignore storage errors.
      }
    }
  }

  setBugBatchSeparatorEnabled(enabled: boolean): void {
    this.bugBatchSeparatorEnabled = enabled;
    writeNumber(BUG_BATCH_ENABLED_KEY, enabled ? 1 : 0);
  }

  setBugBatchGapMinutes(minutes: number): void {
    if (!Number.isFinite(minutes)) return;
    this.bugBatchGapMinutes = clamp(
      Math.round(minutes),
      MIN_BUG_BATCH_GAP_MINUTES,
      MAX_BUG_BATCH_GAP_MINUTES,
    );
    writeNumber(BUG_BATCH_GAP_MIN_KEY, this.bugBatchGapMinutes);
  }

  resetBugBatchGapMinutes(): void {
    this.setBugBatchGapMinutes(DEFAULT_BUG_BATCH_GAP_MINUTES);
  }

  setMdToolbarVisible(visible: boolean): void {
    this.mdToolbarVisible = visible;
    writeNumber(MD_TOOLBAR_KEY, visible ? 1 : 0);
  }

  toggleMdToolbar(): void {
    this.setMdToolbarVisible(!this.mdToolbarVisible);
  }

  setMdOutlineVisible(visible: boolean): void {
    this.mdOutlineVisible = visible;
    writeNumber(MD_OUTLINE_KEY, visible ? 1 : 0);
  }

  toggleMdOutline(): void {
    this.setMdOutlineVisible(!this.mdOutlineVisible);
  }

  setScale(value: number): void {
    this.scale = clamp(Math.round(value * 10) / 10, MIN_SCALE, MAX_SCALE);
    writeNumber(SCALE_KEY, this.scale);
    this.apply();
  }

  zoomIn(): void {
    this.setScale(this.scale + SCALE_STEP);
  }

  zoomOut(): void {
    this.setScale(this.scale - SCALE_STEP);
  }

  resetZoom(): void {
    this.setScale(1);
  }

  setSidebarWidth(width: number): void {
    this.sidebarWidth = clamp(Math.round(width), MIN_SIDEBAR_WIDTH, MAX_SIDEBAR_WIDTH);
    writeNumber(SIDEBAR_KEY, this.sidebarWidth);
  }

  resetSidebarWidth(): void {
    this.setSidebarWidth(DEFAULT_SIDEBAR_WIDTH);
  }

  setRunnerWidth(width: number): void {
    this.runnerWidth = clamp(Math.round(width), MIN_RUNNER_WIDTH, MAX_RUNNER_WIDTH);
    writeNumber(RUNNER_KEY, this.runnerWidth);
  }

  setSourcesHeight(height: number): void {
    this.sourcesHeight = clamp(Math.round(height), MIN_SOURCES_HEIGHT, MAX_SOURCES_HEIGHT);
    writeNumber(SOURCES_KEY, this.sourcesHeight);
  }

  toggleSourcesCollapsed(): void {
    this.sourcesCollapsed = !this.sourcesCollapsed;
    writeNumber(SOURCES_COLLAPSED_KEY, this.sourcesCollapsed ? 1 : 0);
  }

  toggleSidebar(): void {
    this.sidebarHidden = !this.sidebarHidden;
  }

  setAutosaveMs(ms: number): void {
    this.autosaveMs = ms;
    writeNumber(AUTOSAVE_KEY, ms);
  }
}

export const uiStore = new UiStore();
