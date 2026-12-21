import type { Component } from "svelte";
import QaseSettingsForm from "../components/QaseSettingsForm.svelte";
import GitSettingsForm from "../components/GitSettingsForm.svelte";

export interface PluginSettingsProps {
  onBack: () => void;
}

export interface PluginUIEntry {
  settingsForm?: Component<PluginSettingsProps>;
}

/**
 * Central map of first-party plugin UI contributions.
 * To add a new configurable plugin's settings form, register it here instead
 * of adding `if/else` branches inside SettingsModal.svelte.
 */
export const PLUGIN_UI_REGISTRY: Record<string, PluginUIEntry> = {
  qase: { settingsForm: QaseSettingsForm },
  git: { settingsForm: GitSettingsForm },
};
