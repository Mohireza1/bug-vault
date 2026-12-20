const STORAGE_KEY = "bugvault:keybindings";

export type KeybindingScope = "global" | "runner";

export type KeybindingId =
  | "newVault"
  | "save"
  | "settings"
  | "toggleSidebar"
  | "zoomIn"
  | "zoomOut"
  | "zoomReset"
  | "runnerPass"
  | "runnerFail"
  | "runnerBlock"
  | "runnerSkip"
  | "runnerInvalid"
  | "runnerFocusNote"
  | "runnerPrev"
  | "runnerNext";

export interface KeybindingDef {
  id: KeybindingId;
  scope: KeybindingScope;
  label: string;
  description: string;
  defaultCombo: KeyCombo;
}

export interface KeyCombo {
  code: string;
  key: string;
  ctrl?: boolean;
  shift?: boolean;
  alt?: boolean;
}

export const KEYBINDING_DEFS: readonly KeybindingDef[] = [
  {
    id: "newVault",
    scope: "global",
    label: "New vault",
    description: "Open the create project vault dialog",
    defaultCombo: { code: "KeyN", key: "n", ctrl: true, shift: true },
  },
  {
    id: "save",
    scope: "global",
    label: "Save file",
    description: "Save the active file immediately",
    defaultCombo: { code: "KeyS", key: "s", ctrl: true },
  },
  {
    id: "settings",
    scope: "global",
    label: "Open settings",
    description: "Toggle the Settings dialog",
    defaultCombo: { code: "Comma", key: ",", ctrl: true },
  },
  {
    id: "toggleSidebar",
    scope: "global",
    label: "Toggle sidebar",
    description: "Show or hide the left Explorer pane",
    defaultCombo: { code: "Backslash", key: "\\", ctrl: true },
  },
  {
    id: "zoomIn",
    scope: "global",
    label: "Zoom in",
    description: "Increase UI scale",
    defaultCombo: { code: "Equal", key: "=", ctrl: true },
  },
  {
    id: "zoomOut",
    scope: "global",
    label: "Zoom out",
    description: "Decrease UI scale",
    defaultCombo: { code: "Minus", key: "-", ctrl: true },
  },
  {
    id: "zoomReset",
    scope: "global",
    label: "Reset zoom",
    description: "Reset UI scale to 100%",
    defaultCombo: { code: "Digit0", key: "0", ctrl: true },
  },
  {
    id: "runnerPass",
    scope: "runner",
    label: "Mark Passed",
    description: "Set the active test case as Passed",
    defaultCombo: { code: "KeyP", key: "p" },
  },
  {
    id: "runnerFail",
    scope: "runner",
    label: "Mark Failed",
    description: "Set the active test case as Failed and focus note",
    defaultCombo: { code: "KeyF", key: "f" },
  },
  {
    id: "runnerBlock",
    scope: "runner",
    label: "Mark Blocked",
    description: "Set the active test case as Blocked and focus note",
    defaultCombo: { code: "KeyB", key: "b" },
  },
  {
    id: "runnerSkip",
    scope: "runner",
    label: "Mark Skipped",
    description: "Set the active test case as Skipped",
    defaultCombo: { code: "KeyS", key: "s" },
  },
  {
    id: "runnerInvalid",
    scope: "runner",
    label: "Mark Invalid",
    description: "Set the active test case as Invalid",
    defaultCombo: { code: "KeyI", key: "i" },
  },
  {
    id: "runnerFocusNote",
    scope: "runner",
    label: "Focus note box",
    description: "Jump into the actual-behavior note field",
    defaultCombo: { code: "Slash", key: "/" },
  },
  {
    id: "runnerPrev",
    scope: "runner",
    label: "Previous case",
    description: "Navigate to the previous test case",
    defaultCombo: { code: "ArrowLeft", key: "ArrowLeft" },
  },
  {
    id: "runnerNext",
    scope: "runner",
    label: "Next case",
    description: "Navigate to the next test case",
    defaultCombo: { code: "ArrowRight", key: "ArrowRight" },
  },
];

const DEF_BY_ID: Record<KeybindingId, KeybindingDef> = Object.fromEntries(
  KEYBINDING_DEFS.map((d) => [d.id, d]),
) as Record<KeybindingId, KeybindingDef>;

function isValidCombo(val: unknown): val is KeyCombo {
  if (typeof val !== "object" || val === null || Array.isArray(val)) return false;
  const obj = val as Record<string, unknown>;
  if (typeof obj.code !== "string" || typeof obj.key !== "string") return false;
  if (obj.ctrl !== undefined && typeof obj.ctrl !== "boolean") return false;
  if (obj.shift !== undefined && typeof obj.shift !== "boolean") return false;
  if (obj.alt !== undefined && typeof obj.alt !== "boolean") return false;
  return true;
}

function loadOverrides(): Partial<Record<KeybindingId, KeyCombo>> {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return {};
    const out: Partial<Record<KeybindingId, KeyCombo>> = {};
    for (const [id, val] of Object.entries(parsed as Record<string, unknown>)) {
      if (id in DEF_BY_ID && isValidCombo(val)) {
        out[id as KeybindingId] = val;
      }
    }
    return out;
  } catch {
    return {};
  }
}

export function comboEqual(a: KeyCombo, b: KeyCombo): boolean {
  return (
    a.code === b.code &&
    Boolean(a.ctrl) === Boolean(b.ctrl) &&
    Boolean(a.shift) === Boolean(b.shift) &&
    Boolean(a.alt) === Boolean(b.alt)
  );
}

export function eventToCombo(e: KeyboardEvent): KeyCombo | null {
  if (
    e.key === "Control" ||
    e.key === "Shift" ||
    e.key === "Alt" ||
    e.key === "AltGraph" ||
    e.key === "Meta" ||
    e.key === "Escape"
  ) {
    return null;
  }
  const ctrl = e.ctrlKey || e.metaKey;
  const shift = e.shiftKey;
  const alt = e.altKey;
  return {
    code: e.code || e.key,
    key: e.key.length === 1 ? e.key.toLowerCase() : e.key,
    ...(ctrl ? { ctrl: true } : {}),
    ...(shift ? { shift: true } : {}),
    ...(alt ? { alt: true } : {}),
  };
}

function prettyKey(combo: KeyCombo): string {
  switch (combo.code) {
    case "ArrowLeft":
      return "←";
    case "ArrowRight":
      return "→";
    case "ArrowUp":
      return "↑";
    case "ArrowDown":
      return "↓";
    case "Slash":
      return "/";
    case "Backslash":
      return "\\";
    case "Comma":
      return ",";
    case "Period":
      return ".";
    case "Equal":
      return "=";
    case "Minus":
      return "-";
    case "Space":
      return "Space";
    default:
      if (combo.code.startsWith("Key")) return combo.code.slice(3);
      if (combo.code.startsWith("Digit")) return combo.code.slice(5);
      return combo.key.length === 1 ? combo.key.toUpperCase() : combo.key;
  }
}

export function formatComboParts(combo: KeyCombo): string[] {
  const parts: string[] = [];
  if (combo.ctrl) parts.push("Ctrl");
  if (combo.alt) parts.push("Alt");
  if (combo.shift) parts.push("Shift");
  parts.push(prettyKey(combo));
  return parts;
}

export function formatComboShort(combo: KeyCombo): string {
  return formatComboParts(combo).join("+");
}

class KeybindingsStore {
  overrides = $state<Partial<Record<KeybindingId, KeyCombo>>>(loadOverrides());

  private persist(): void {
    try {
      if (Object.keys(this.overrides).length === 0) {
        localStorage.removeItem(STORAGE_KEY);
      } else {
        localStorage.setItem(STORAGE_KEY, JSON.stringify(this.overrides));
      }
    } catch {
      // Storage may be unavailable.
    }
  }

  get(id: KeybindingId): KeyCombo {
    return this.overrides[id] ?? DEF_BY_ID[id].defaultCombo;
  }

  isModified(id: KeybindingId): boolean {
    const custom = this.overrides[id];
    if (!custom) return false;
    return !comboEqual(custom, DEF_BY_ID[id].defaultCombo);
  }

  hasAnyModified(): boolean {
    return KEYBINDING_DEFS.some((d) => this.isModified(d.id));
  }

  set(id: KeybindingId, combo: KeyCombo): void {
    const def = DEF_BY_ID[id];
    const next = { ...this.overrides };
    if (comboEqual(combo, def.defaultCombo)) {
      delete next[id];
    } else {
      next[id] = combo;
    }
    this.overrides = next;
    this.persist();
  }

  reset(id: KeybindingId): void {
    if (!(id in this.overrides)) return;
    const next = { ...this.overrides };
    delete next[id];
    this.overrides = next;
    this.persist();
  }

  resetAll(): void {
    this.overrides = {};
    this.persist();
  }

  findConflict(id: KeybindingId, combo: KeyCombo): KeybindingDef | null {
    const scope = DEF_BY_ID[id].scope;
    for (const def of KEYBINDING_DEFS) {
      if (def.id === id) continue;
      if (def.scope !== scope) continue;
      if (comboEqual(this.get(def.id), combo)) return def;
    }
    return null;
  }

  matches(id: KeybindingId, e: KeyboardEvent): boolean {
    const combo = this.get(id);
    const mod = e.ctrlKey || e.metaKey;
    if (Boolean(combo.ctrl) !== mod) return false;
    if (Boolean(combo.alt) !== e.altKey) return false;

    // Support shifted '+' and numpad +/- when zoom bindings use their default keys.
    if (
      id === "zoomIn" &&
      combo.code === "Equal" &&
      (e.key === "+" || e.key === "=" || e.code === "NumpadAdd")
    ) {
      return true;
    }
    if (
      id === "zoomOut" &&
      combo.code === "Minus" &&
      (e.key === "-" || e.code === "NumpadSubtract")
    ) {
      return true;
    }

    if (Boolean(combo.shift) !== e.shiftKey) return false;
    if (e.code === combo.code) return true;
    return e.key.toLowerCase() === combo.key.toLowerCase();
  }
}

export const keybindingsStore = new KeybindingsStore();
