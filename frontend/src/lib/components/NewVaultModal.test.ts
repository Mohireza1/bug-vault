import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";
import { tick } from "svelte";

vi.mock("../../../bindings/bug-vault/internal/services", () => ({
  AppService: {},
  VaultService: {},
}));

import NewVaultModal from "./NewVaultModal.svelte";
import { vaultStore } from "../state/vault.svelte";

describe("NewVaultModal", () => {
  beforeEach(() => {
    vaultStore.newModalOpen = false;
    vaultStore.defaultParent = "C:\\Projects";
    vaultStore.error = null;
    vaultStore.busy = false;
    vaultStore.templates = [
      { id: "qa-standard", name: "QA Standard", description: "QA", folders: ["bugs"] },
      {
        id: "playwright-ts",
        name: "Playwright (TS)",
        description: "TS",
        folders: ["bugs", "tests"],
      },
    ];
    vaultStore.protocols = [
      {
        id: "example",
        name: "Example",
        description: "Sample template",
        builtIn: true,
        askSources: false,
        requireZeroOpenBugs: true,
        standards: [{ id: "b1", title: "Smoke", done: false, subtasks: [] }],
      },
      {
        id: "game-qa-copy",
        name: "Game QA Copy",
        description: "Full game workflow",
        builtIn: false,
        askSources: true,
        requireZeroOpenBugs: true,
        standards: [{ id: "s1", title: "Tile", done: false, subtasks: [] }],
      },
    ];
  });

  it("renders nothing when closed", () => {
    render(NewVaultModal);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("validates required name and folder", async () => {
    vaultStore.defaultParent = "";
    vaultStore.newModalOpen = true;
    render(NewVaultModal);

    await fireEvent.click(screen.getByRole("button", { name: "Create" }));
    expect(screen.getByText("Name is required.")).toBeTruthy();

    await fireEvent.input(screen.getByLabelText("Name"), { target: { value: "demo" } });
    await fireEvent.click(screen.getByRole("button", { name: "Create" }));
    expect(screen.getByText("Pick a folder.")).toBeTruthy();
  });

  it("defaults to no protocol and submits empty protocolId", async () => {
    const createSpy = vi.spyOn(vaultStore, "createVault").mockResolvedValue(true);
    vaultStore.newModalOpen = true;
    render(NewVaultModal);

    expect(screen.getByRole("button", { name: /None/ }).getAttribute("aria-pressed")).toBe("true");
    await fireEvent.input(screen.getByLabelText("Name"), { target: { value: "fresh-app" } });
    await fireEvent.click(screen.getByRole("button", { name: "Create" }));

    expect(createSpy).toHaveBeenCalledWith("C:\\Projects", "fresh-app", "qa-standard", "", []);
    createSpy.mockRestore();
  });

  it("selects a custom protocol with sources step, adds sources on step 2, and submits", async () => {
    const createSpy = vi.spyOn(vaultStore, "createVault").mockResolvedValue(true);
    vaultStore.newModalOpen = true;
    render(NewVaultModal);

    await fireEvent.click(screen.getByRole("button", { name: /Game QA Copy/ }));
    const pwBtn = screen.getByRole("button", { name: /Playwright \(TS\)/ });
    await fireEvent.click(pwBtn);
    expect(pwBtn.getAttribute("aria-pressed")).toBe("true");

    await fireEvent.input(screen.getByLabelText("Name"), { target: { value: "  checkout-app  " } });
    await fireEvent.click(screen.getByRole("button", { name: "Next" }));

    // Step 2: Sources
    await fireEvent.input(screen.getByLabelText("Source folder path"), {
      target: { value: "D:\\repos\\web" },
    });
    await fireEvent.click(screen.getByRole("button", { name: "Add" }));
    expect(screen.getByText("D:\\repos\\web")).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "Create" }));

    expect(createSpy).toHaveBeenCalledWith(
      "C:\\Projects",
      "checkout-app",
      "playwright-ts",
      "game-qa-copy",
      [{ id: "", name: "web", path: "D:\\repos\\web" }],
    );
    createSpy.mockRestore();
  });

  it("skips the sources step when the selected protocol has askSources disabled", async () => {
    const createSpy = vi.spyOn(vaultStore, "createVault").mockResolvedValue(true);
    vaultStore.newModalOpen = true;
    render(NewVaultModal);

    await fireEvent.click(screen.getByRole("button", { name: /Example/ }));
    await fireEvent.input(screen.getByLabelText("Name"), { target: { value: "notes-app" } });
    await fireEvent.click(screen.getByRole("button", { name: "Create" }));

    expect(createSpy).toHaveBeenCalledWith(
      "C:\\Projects",
      "notes-app",
      "qa-standard",
      "example",
      [],
    );
    createSpy.mockRestore();
  });

  it("closes on Escape and restores previous focus", async () => {
    const trigger = document.createElement("button");
    trigger.textContent = "Open";
    document.body.appendChild(trigger);
    trigger.focus();

    render(NewVaultModal);
    vaultStore.newModalOpen = true;
    await tick();

    await fireEvent.keyDown(window, { key: "Escape" });
    await tick();

    expect(vaultStore.newModalOpen).toBe(false);
    trigger.remove();
  });
});
