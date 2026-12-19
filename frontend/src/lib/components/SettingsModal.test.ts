import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";

vi.mock("../../../bindings/bug-vault/internal/services", () => ({
  AppService: {},
  VaultService: {},
}));

import SettingsModal from "./SettingsModal.svelte";
import { uiStore } from "../state/ui.svelte";
import { vaultStore } from "../state/vault.svelte";
import { pluginsStore } from "../state/plugins.svelte";

describe("SettingsModal protocols tab", () => {
  beforeEach(() => {
    uiStore.settingsOpen = true;
    vaultStore.error = null;
    vaultStore.protocols = [
      {
        id: "example",
        name: "Example",
        description: "Sample template",
        builtIn: true,
        askSources: false,
        requireZeroOpenBugs: true,
        standards: [{ id: "smoke", title: "Smoke tests checked", done: false, subtasks: [] }],
      },
      {
        id: "web-qa",
        name: "Web QA",
        description: "Browser checks",
        builtIn: false,
        askSources: false,
        requireZeroOpenBugs: false,
        standards: [],
      },
    ];
  });

  it("lists built-in and custom protocols and creates a new custom protocol", async () => {
    const saveSpy = vi.spyOn(vaultStore, "saveProtocol").mockResolvedValue(true);
    render(SettingsModal, { info: { name: "Bug Vault", version: "0.3.0", os: "windows" } });

    await fireEvent.click(screen.getByRole("tab", { name: "Protocols" }));
    expect(screen.getByText("Example")).toBeTruthy();
    expect(screen.getByText("Web QA")).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "New protocol" }));
    await fireEvent.input(screen.getByLabelText("Protocol name"), {
      target: { value: "Mobile QA" },
    });
    await fireEvent.input(screen.getByLabelText("Standard 1 title"), {
      target: { value: "Safe area" },
    });
    await fireEvent.click(screen.getByRole("button", { name: "Save protocol" }));

    expect(saveSpy).toHaveBeenCalledWith({
      id: "",
      name: "Mobile QA",
      description: "",
      builtIn: false,
      askSources: false,
      requireZeroOpenBugs: true,
      standards: [{ id: "", title: "Safe area", done: false, subtasks: [] }],
    });
    saveSpy.mockRestore();
  });

  it("duplicates a built-in protocol into the editor", async () => {
    render(SettingsModal, { info: null });
    await fireEvent.click(screen.getByRole("tab", { name: "Protocols" }));

    const dupButtons = screen.getAllByRole("button", { name: "Duplicate" });
    await fireEvent.click(dupButtons[0]!);

    const nameInput = screen.getByLabelText("Protocol name") as HTMLInputElement;
    expect(nameInput.value).toBe("Example Copy");
  });

  it("deletes a custom protocol", async () => {
    const delSpy = vi.spyOn(vaultStore, "deleteProtocol").mockResolvedValue(true);
    render(SettingsModal, { info: null });
    await fireEvent.click(screen.getByRole("tab", { name: "Protocols" }));

    await fireEvent.click(screen.getByRole("button", { name: "Delete Web QA" }));
    expect(delSpy).toHaveBeenCalledWith("web-qa");
    delSpy.mockRestore();
  });

  it("lists Qase in Plugins tab and toggles enabled state", async () => {
    const loadSpy = vi.spyOn(pluginsStore, "load").mockResolvedValue();
    const toggleSpy = vi.spyOn(pluginsStore, "setEnabled").mockResolvedValue(true);
    pluginsStore.plugins = [
      {
        id: "qase",
        name: "Qase",
        description: "Pull suites and push test runs.",
        version: "1.0.0",
        author: "Bug Vault",
        category: "test-management",
        capabilities: ["pull-cases", "push-runs"],
        builtIn: true,
        configurable: true,
        enabled: false,
      },
    ];

    render(SettingsModal, { info: null });
    await fireEvent.click(screen.getByRole("tab", { name: "Plugins" }));
    expect(screen.getByText("Qase")).toBeTruthy();
    await fireEvent.click(screen.getByRole("switch", { name: "Toggle Qase plugin" }));
    expect(toggleSpy).toHaveBeenCalledWith("qase", true);

    loadSpy.mockRestore();
    toggleSpy.mockRestore();
  });
});
