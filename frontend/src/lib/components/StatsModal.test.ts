import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";
import type { StatsSnapshot } from "../ipc";

const mockStatsService = vi.hoisted(() => ({
  GetSnapshot: vi.fn(),
  RecordEvent: vi.fn(),
  Reset: vi.fn(),
}));

vi.mock("../ipc", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../ipc")>();
  return {
    ...actual,
    StatsService: mockStatsService,
  };
});

import StatsModal from "./StatsModal.svelte";
import { pluginsStore } from "../state/plugins.svelte";
import { statsStore } from "../state/stats.svelte";

const sampleSnapshot: StatsSnapshot = {
  xp: 160,
  bugsLogged: 3,
  bugsClosed: 10,
  criticalBugsClosed: 2,
  bugsLinked: 1,
  screenshotsAdded: 4,
  casesExecuted: 22,
  cleanSweeps: 1,
  releasesShipped: 1,
  nightOwlActions: 1,
  currentStreak: 3,
  bestStreak: 5,
  lastActiveDate: "2026-12-22",
  unlockedBadges: ["first-blood", "bug-squasher", "clean-sweep"],
  level: {
    level: 2,
    title: "Bug Hunter",
    xp: 160,
    levelMin: 100,
    levelNext: 300,
  },
  badges: [
    { id: "first-blood", name: "First Blood", description: "Log your first bug", unlocked: true },
    { id: "bug-squasher", name: "Bug Squasher", description: "Close 10 bugs", unlocked: true },
    { id: "ship-it", name: "Ship It", description: "Ship a release", unlocked: false },
  ],
  unlockedCount: 2,
  newBadges: [],
};

describe("StatsModal", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    pluginsStore.plugins = [
      {
        id: "qa-stats",
        name: "QA Stats & Badges",
        description: "",
        version: "1.0.0",
        author: "Bug Vault",
        category: "gamification",
        capabilities: [],
        builtIn: true,
        configurable: false,
        defaultEnabled: false,
        enabled: true,
      },
    ];
    pluginsStore.loaded = true;
    statsStore.snapshot = sampleSnapshot;
    statsStore.modalOpen = true;
    statsStore.error = null;
  });

  it("renders level, streak, counters, and badges", () => {
    render(StatsModal);
    expect(screen.getByText("Bug Hunter")).toBeTruthy();
    expect(screen.getByText("3d")).toBeTruthy();
    expect(screen.getByText("10")).toBeTruthy();
    expect(screen.getByText("First Blood")).toBeTruthy();
    expect(screen.getByText("Bug Squasher")).toBeTruthy();
    expect(screen.getByText("2/3")).toBeTruthy();
  });

  it("resets stats after confirmation", async () => {
    const empty: StatsSnapshot = {
      ...sampleSnapshot,
      xp: 0,
      bugsClosed: 0,
      unlockedCount: 0,
      level: { level: 1, title: "Tester", xp: 0, levelMin: 0, levelNext: 100 },
      badges: [],
    };
    mockStatsService.Reset.mockResolvedValue(empty);

    render(StatsModal);
    await fireEvent.click(screen.getByRole("button", { name: "Reset stats" }));
    await fireEvent.click(screen.getByRole("button", { name: "Reset" }));
    expect(mockStatsService.Reset).toHaveBeenCalledTimes(1);
  });
});
