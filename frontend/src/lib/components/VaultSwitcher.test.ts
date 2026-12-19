import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";

vi.mock("../../../bindings/bug-vault/internal/services", () => ({
  AppService: {},
  VaultService: {},
}));

import VaultSwitcher from "./VaultSwitcher.svelte";
import { vaultStore } from "../state/vault.svelte";

describe("VaultSwitcher", () => {
  beforeEach(() => {
    vaultStore.activePath = "C:\\Projects\\alpha";
    vaultStore.newModalOpen = false;
    vaultStore.vaults = [
      { name: "alpha", path: "C:\\Projects\\alpha", template: "qa-standard", lastOpened: "" },
      { name: "beta", path: "C:\\Projects\\beta", template: "playwright-ts", lastOpened: "" },
    ];
  });

  it("opens menu and switches between recent vaults", async () => {
    const switchSpy = vi.spyOn(vaultStore, "switchVault").mockResolvedValue(true);
    render(VaultSwitcher);

    await fireEvent.click(screen.getByRole("button", { name: /alpha/ }));
    expect(screen.getByRole("menu")).toBeTruthy();

    await fireEvent.click(screen.getByRole("menuitem", { name: /beta/ }));
    expect(switchSpy).toHaveBeenCalledWith("C:\\Projects\\beta");
    switchSpy.mockRestore();
  });

  it("opens the new vault modal from the menu", async () => {
    render(VaultSwitcher);
    await fireEvent.click(screen.getByRole("button", { name: /alpha/ }));
    await fireEvent.click(screen.getByRole("menuitem", { name: /New vault/ }));
    expect(vaultStore.newModalOpen).toBe(true);
  });

  it("removes a vault from the recent list", async () => {
    const removeSpy = vi.spyOn(vaultStore, "removeVault").mockResolvedValue();
    render(VaultSwitcher);
    await fireEvent.click(screen.getByRole("button", { name: /alpha/ }));
    await fireEvent.click(screen.getByRole("button", { name: "Remove beta from list" }));
    expect(removeSpy).toHaveBeenCalledWith("C:\\Projects\\beta");
    removeSpy.mockRestore();
  });
});
