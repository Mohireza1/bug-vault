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
  earlyBirdActions: 2,
  weekendActions: 3,
  activeDays: 5,
  peakDayActions: 12,
  dailyQuestsDone: 4,
  totalActions: 41,
  currentStreak: 3,
  bestStreak: 5,
  lastActiveDate: "2026-12-22",
  unlockedBadges: ["first-blood", "bug-squasher", "clean-sweep"],
  level: {
    level: 2,
    title: "Tester",
    xp: 160,
    levelMin: 150,
    levelNext: 400,
  },
  badges: [
    {
      id: "first-blood",
      name: "First Blood",
      description: "Log your first bug",
      category: "bugs",
      sprite: "first-blood",
      progress: 1,
      goal: 1,
      unlocked: true,
    },
    {
      id: "bug-squasher",
      name: "Bug Squasher",
      description: "Close 10 bugs",
      category: "bugs",
      sprite: "bug-squasher",
      progress: 10,
      goal: 10,
      unlocked: true,
    },
    {
      id: "ship-it",
      name: "Ship It",
      description: "Ship a release",
      category: "tests",
      sprite: "ship-it",
      progress: 0,
      goal: 1,
      unlocked: false,
    },
  ],
  unlockedCount: 2,
  newBadges: [],
  quests: [
    {
      id: "bug-spotter",
      title: "Bug Spotter",
      detail: "Log 2 bugs",
      metric: "bug_logged",
      progress: 1,
      goal: 2,
      bonusXp: 25,
      done: false,
    },
  ],
  story: {
    stage: 2,
    totalStages: 8,
    id: "ch-2",
    title: "Connecting the Dots",
    subtitle: "Build traceability between bugs and test cases.",
    sprite: "lvl-3",
    rewardXp: 120,
    completed: false,
    quests: [
      {
        id: "st-2-bugs",
        title: "Keen Eye",
        detail: "Log 5 bugs",
        metric: "bug_logged",
        progress: 3,
        goal: 5,
        bonusXp: 25,
        done: false,
      },
    ],
  },
  wrapped: {
    archetype: "The Precision Sniper",
    tagline: "Low noise, high-impact catches only.",
    sprite: "lvl-4",
    level: 2,
    title: "Tester",
    xp: 160,
    bugsLogged: 3,
    bugsClosed: 10,
    criticals: 2,
    casesRun: 22,
    cleanSweeps: 1,
    bestStreak: 5,
    releases: 1,
    badgeCount: 2,
  },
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

  it("renders level, streak, counters, quests, badges, and wrapped tabs", async () => {
    render(StatsModal);
    expect(screen.getByText("Tester")).toBeTruthy();
    expect(screen.getByText("3d")).toBeTruthy();
    expect(screen.getByText("10")).toBeTruthy();
    await fireEvent.click(screen.getByRole("tab", { name: /Quests/i }));
    expect(screen.getByText("Connecting the Dots")).toBeTruthy();
    expect(screen.getByText("Bug Spotter")).toBeTruthy();
    await fireEvent.click(screen.getByRole("tab", { name: /Badges/i }));
    expect(screen.getByText("First Blood")).toBeTruthy();
    expect(screen.getByText("Bug Squasher")).toBeTruthy();
    await fireEvent.click(screen.getByRole("tab", { name: /Wrapped/i }));
    expect(screen.getByText("The Precision Sniper")).toBeTruthy();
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
