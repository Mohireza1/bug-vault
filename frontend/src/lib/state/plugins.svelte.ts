import { PluginService, call, type PluginInfo } from "../ipc";

/**
 * Reactive registry of Bug Vault plugins and their enabled/disabled state.
 * New first-party plugins are registered in Go (internal/core/plugins) and
 * surfaced automatically in Settings → Plugins.
 */
const DEFAULT_ENABLED_BEFORE_LOAD = new Set(["test-runner"]);

class PluginsStore {
  plugins = $state<PluginInfo[]>([]);
  loaded = $state(false);
  error = $state<string | null>(null);

  isEnabled(id: string): boolean {
    const found = this.plugins.find((p) => p.id === id);
    if (found) return found.enabled;
    return !this.loaded && DEFAULT_ENABLED_BEFORE_LOAD.has(id);
  }

  async load(): Promise<void> {
    this.error = null;
    try {
      this.plugins = (await call(PluginService.List())) ?? [];
      this.loaded = true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
    }
  }

  async setEnabled(id: string, enabled: boolean): Promise<boolean> {
    this.error = null;
    try {
      this.plugins = (await call(PluginService.SetEnabled(id, enabled))) ?? [];
      return true;
    } catch (e) {
      this.error = e instanceof Error ? e.message : String(e);
      return false;
    }
  }
}

export const pluginsStore = new PluginsStore();
