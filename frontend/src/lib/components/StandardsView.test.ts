import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";

const saveStandardsMock = vi.fn();
const projectReadinessMock = vi.fn();
const finishProjectMock = vi.fn();

vi.mock("../../../bindings/bug-vault/internal/services", () => ({
  AppService: {},
  VaultService: {
    SaveStandards: (...args: unknown[]) => saveStandardsMock(...args),
    ProjectReadiness: (...args: unknown[]) => projectReadinessMock(...args),
    FinishProject: (...args: unknown[]) => finishProjectMock(...args),
  },
}));

import StandardsView from "./StandardsView.svelte";
import FinishProjectModal from "./FinishProjectModal.svelte";
import { standardsStore } from "../state/standards.svelte";

describe("StandardsView & FinishProjectModal", () => {
  beforeEach(() => {
    saveStandardsMock.mockReset();
    projectReadinessMock.mockReset();
    finishProjectMock.mockReset();
    standardsStore.error = null;
    standardsStore.finishModalOpen = false;
    standardsStore.items = [
      {
        id: "header-footer",
        title: "Header and Footer",
        done: false,
        subtasks: [{ id: "mic", title: "Microphone and stuff", done: false }],
      },
      {
        id: "tutorial",
        title: "Tutorial",
        done: false,
        subtasks: [],
      },
    ];
    standardsStore.readiness = {
      openBugs: 1,
      totalBugs: 2,
      bugFiles: [{ relPath: "bugs/tracker.bugs.md", open: 1, done: 1 }],
      standardsDone: 0,
      standardsTotal: 2,
      subtasksDone: 0,
      subtasksTotal: 1,
      requireZeroOpenBugs: true,
      ready: false,
      finishedAt: "",
    };
  });

  it("blocks checking a standard while subtasks are incomplete and allows adding subtasks", async () => {
    saveStandardsMock.mockImplementation(async (items) => items);
    projectReadinessMock.mockResolvedValue(standardsStore.readiness);

    render(StandardsView);

    const parentCheckbox = screen.getByRole("checkbox", {
      name: /Header and Footer/,
    }) as HTMLInputElement;
    expect(parentCheckbox.disabled).toBe(true);

    // Add a second subtask under Tutorial.
    const input = screen.getByLabelText("Add subtask to Tutorial");
    await fireEvent.input(input, { target: { value: "Skip button works" } });
    await fireEvent.submit(input.closest("form")!);

    expect(saveStandardsMock).toHaveBeenCalledTimes(1);
    const savedArg = saveStandardsMock.mock.calls[0]?.[0];
    expect(savedArg[1].subtasks).toHaveLength(1);
    expect(savedArg[1].subtasks[0].title).toBe("Skip button works");
  });

  it("disables Finish project when bugs are open or standards incomplete", () => {
    standardsStore.finishModalOpen = true;
    render(FinishProjectModal);

    expect(screen.getAllByText("1 open").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("0/2")).toBeTruthy();
    const finishBtn = screen.getByRole("button", { name: "Finish project" }) as HTMLButtonElement;
    expect(finishBtn.disabled).toBe(true);
  });

  it("enables Finish project when all gates pass", async () => {
    standardsStore.readiness = {
      openBugs: 0,
      totalBugs: 2,
      bugFiles: [{ relPath: "bugs/tracker.bugs.md", open: 0, done: 2 }],
      standardsDone: 2,
      standardsTotal: 2,
      subtasksDone: 1,
      subtasksTotal: 1,
      requireZeroOpenBugs: true,
      ready: true,
      finishedAt: "",
    };
    finishProjectMock.mockResolvedValue({
      ...standardsStore.readiness,
      finishedAt: "2026-12-19T11:00:00Z",
    });

    standardsStore.finishModalOpen = true;
    render(FinishProjectModal);

    const finishBtn = screen.getByRole("button", { name: "Finish project" }) as HTMLButtonElement;
    expect(finishBtn.disabled).toBe(false);
    await fireEvent.click(finishBtn);
    expect(finishProjectMock).toHaveBeenCalledTimes(1);
  });
});
