import { beforeEach, describe, expect, it } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";
import SettingsModal from "./SettingsModal.svelte";
import { uiStore } from "../state/ui.svelte";

describe("SettingsModal", () => {
  beforeEach(() => {
    uiStore.settingsOpen = false;
    uiStore.setScale(1);
    uiStore.resetSidebarWidth();
    uiStore.setAutosaveMs(1500);
  });

  it("renders nothing when closed", () => {
    render(SettingsModal, { info: { name: "Bug Vault", version: "0.2.0", os: "windows" } });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("updates scale, sidebar width, and auto-save delay", async () => {
    uiStore.settingsOpen = true;
    render(SettingsModal, { info: { name: "Bug Vault", version: "0.2.0", os: "windows" } });

    expect(screen.getByText("v0.2.0 · windows")).toBeTruthy();

    await fireEvent.input(screen.getByLabelText("UI scale"), { target: { value: "1.2" } });
    expect(uiStore.percent).toBe(120);

    await fireEvent.input(screen.getByLabelText("Sidebar width"), { target: { value: "320" } });
    expect(uiStore.sidebarWidth).toBe(320);

    await fireEvent.click(screen.getByRole("button", { name: "3s" }));
    expect(uiStore.autosaveMs).toBe(3000);

    await fireEvent.keyDown(window, { key: "Escape" });
    expect(uiStore.settingsOpen).toBe(false);
  });
});
