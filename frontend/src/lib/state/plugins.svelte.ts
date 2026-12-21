import { PluginService, call, type PluginInfo } from "../ipc";
import { PLUGIN_UI_REGISTRY } from "../plugins/registry";

/**
 * Reactive registry of Bug Vault plugins and their enabled/disabled state.
 * New first-party plugins are registered in Go (internal/core/plugins) and
 * surfaced automatically in Settings → Plugins.
 */
class PluginsStore {
  plugins = $state<PluginInfo[]>([]);
  loaded = $state(false);
  error = $state<string | null>(null);

  isEnabled(id: string): boolean {
    const found = this.plugins.find((p) => p.id === id);
    if (found) return found.enabled;
    return !this.loaded && Boolean(PLUGIN_UI_REGISTRY[id]?.defaultEnabled);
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
