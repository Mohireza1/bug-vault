import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/svelte";
import type { GitStatus } from "../ipc";

const mockGitService = vi.hoisted(() => ({
  GetConfig: vi.fn(),
  SaveConfig: vi.fn(),
  Status: vi.fn(),
  Init: vi.fn(),
  Connect: vi.fn(),
  Clone: vi.fn(),
  RecentCommits: vi.fn(),
  SetRemote: vi.fn(),
  Commit: vi.fn(),
  Pull: vi.fn(),
  Push: vi.fn(),
  Sync: vi.fn(),
}));

vi.mock("../ipc", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../ipc")>();
  return {
    ...actual,
    GitService: mockGitService,
  };
});

import GitPanel from "./GitPanel.svelte";
import { gitStore } from "../state/git.svelte";
import { vaultStore } from "../state/vault.svelte";

const sharedStatus: GitStatus = {
  available: true,
  isRepo: true,
  vaultPath: "/home/qa/qa-vaults/project-a",
  parentDir: "/home/qa/qa-vaults",
  repoRoot: "/home/qa/qa-vaults",
  repoName: "qa-vaults",
  vaultRelPath: "project-a",
  isSharedRepo: true,
  branch: "main",
  detached: false,
  unborn: false,
  hasConflicts: false,
  inRebaseOrMerge: false,
  remoteName: "origin",
  remoteUrl: "https://github.com/example/qa-vaults.git",
  hasUpstream: true,
  ahead: 1,
  behind: 0,
  changes: [
    {
      path: "project-a/bugs.bugs.md",
      status: "M",
      inVault: true,
      vaultPath: "bugs.bugs.md",
    },
    {
      path: "project-b/other.bugs.md",
      status: "??",
      inVault: false,
      vaultPath: "",
    },
  ],
  vaultChangeCount: 1,
  repoChangeCount: 2,
  suggestedVaultMsg: "project-a: Update bugs.bugs.md",
  suggestedRepoMsg: "project-a, project-b: Update 2 bug lists",
  repoVaults: [],
};

describe("GitPanel", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGitService.RecentCommits.mockResolvedValue([]);
    vaultStore.activeVault = {
      name: "project-a",
      path: "/home/qa/qa-vaults/project-a",
      template: "",
      lastOpened: "",
    };
    gitStore.clear();
    gitStore.scope = "vault";
    gitStore.setupTab = "backup";
  });

  it("offers one-step Back up (parent or vault) and Restore/Clone when not a git repo", async () => {
    const noRepo: GitStatus = {
      ...sharedStatus,
      isRepo: false,
      isSharedRepo: false,
      repoRoot: "",
      repoName: "",
      vaultRelPath: "",
      changes: [],
      vaultChangeCount: 0,
      repoChangeCount: 0,
    };
    mockGitService.Connect.mockResolvedValue(sharedStatus);
    gitStore.status = noRepo;
    gitStore.panelOpen = true;

    render(GitPanel);
    expect(screen.getByText("Parent folder")).toBeTruthy();
    expect(screen.getByText("This vault only")).toBeTruthy();
    expect(screen.getByRole("tab", { name: /Restore \/ Clone/i })).toBeTruthy();

    await fireEvent.click(screen.getByRole("button", { name: /Initialize Repo/i }));
    expect(mockGitService.Connect).toHaveBeenCalledWith("parent", "", "", true);
  });

  it("scopes changes to active vault in a shared parent repo and switches to all vaults", async () => {
    gitStore.status = sharedStatus;
    gitStore.panelOpen = true;

    render(GitPanel);
    expect(screen.getByText("Shared: qa-vaults")).toBeTruthy();
    expect(screen.getByText("bugs.bugs.md")).toBeTruthy();
    expect(screen.queryByText("project-b/other.bugs.md")).toBeNull();

    await fireEvent.click(screen.getByRole("button", { name: /All vaults \(2\)/i }));
    expect(screen.getByText("project-b/other.bugs.md")).toBeTruthy();
  });

  it("calls Sync with the active scope", async () => {
    gitStore.status = sharedStatus;
    gitStore.panelOpen = true;
    mockGitService.Sync.mockResolvedValue({
      committed: true,
      pulled: true,
      pushed: true,
      summary: "Committed, pulled, pushed.",
      status: { ...sharedStatus, changes: [], vaultChangeCount: 0, repoChangeCount: 1 },
    });

    render(GitPanel);
    await fireEvent.click(screen.getByRole("button", { name: "Sync" }));
    expect(mockGitService.Sync).toHaveBeenCalledWith("vault", "");
  });
});
