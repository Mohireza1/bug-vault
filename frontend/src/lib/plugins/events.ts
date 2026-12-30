/**
 * Typed app-to-plugin event bus.
 * Core views emit domain events here without importing or knowing about any plugin.
 * Plugins subscribe when enabled and react independently.
 */

export type PluginEvent =
  | { type: "bug:logged" }
  | { type: "bug:closed" }
  | { type: "bug:critical_closed" }
  | { type: "bug:linked" }
  | { type: "screenshot:added" }
  | { type: "case:executed" }
  | { type: "case:reset"; count: number }
  | { type: "run:clean_sweep" }
  | { type: "release:shipped"; title: string };

export type PluginEventListener = (event: PluginEvent) => void;

const listeners = new Set<PluginEventListener>();

export function onPluginEvent(listener: PluginEventListener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function emitPluginEvent(event: PluginEvent): void {
  for (const listener of [...listeners]) {
    try {
      listener(event);
    } catch {
      // Never let a plugin listener break core app flows.
    }
  }
}
