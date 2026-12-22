import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";

vi.mock("../../../bindings/bug-vault/internal/services", () => ({
  AppService: {},
  VaultService: {},
}));

import TutorialModal from "./TutorialModal.svelte";
import { uiStore } from "../state/ui.svelte";

describe("TutorialModal", () => {
  beforeEach(() => {
    uiStore.tutorialOpen = true;
    uiStore.tutorialDone = false;
  });

  it("walks through interactive steps, Help tab, and marks tutorial complete", async () => {
    render(TutorialModal);
    expect(screen.getByText("Vaults & Protocols")).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "Next" }));
    expect(screen.getByText("Sources (Folders & Files)")).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "Next" }));
    expect(screen.getByText("Bug Tracker")).toBeTruthy();

    // Interactive bug demo updates markdown line live.
    await fireEvent.click(screen.getByRole("button", { name: "critical" }));
    await fireEvent.click(screen.getByLabelText("Toggle demo bug"));
    expect(screen.getByText(/\[severity:: critical\]/)).toBeTruthy();
    expect(screen.getByText(/\[completed::/)).toBeTruthy();

    // Jump to Standards & Finish Gate (step 5) and test subtask lock.
    await fireEvent.click(screen.getByRole("button", { name: /Step 5:/ }));
    expect(screen.getByText("Standards & Finish Gate")).toBeTruthy();

    const parentCb = screen.getByLabelText("Header and Footer") as HTMLInputElement;
    expect(parentCb.disabled).toBe(true);
    await fireEvent.click(screen.getByLabelText("Responsive footer"));
    expect(parentCb.disabled).toBe(false);

    // Switch to Help tab to verify shortcuts & file reference render.
    await fireEvent.click(screen.getByRole("tab", { name: "Help" }));
    expect(screen.getByText("Shortcuts & Reference")).toBeTruthy();
    expect(screen.getByText("Global Shortcuts")).toBeTruthy();

    // Return to Guide, jump to final step, and finish.
    await fireEvent.click(screen.getByRole("tab", { name: "Guide" }));
    await fireEvent.click(screen.getByRole("button", { name: /Step 7:/ }));
    expect(screen.getByText("Customize & Shortcuts")).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: "Done" }));
    expect(uiStore.tutorialOpen).toBe(false);
    expect(uiStore.tutorialDone).toBe(true);
  });
});
