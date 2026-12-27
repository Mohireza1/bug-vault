import type { Component } from "svelte";
import type { BugEntry } from "../editor/bugs";
import type { QaseArchivedRun, QaseFlatCase, QaseRunMap, QaseRunStatus } from "../editor/qase";
import type { RetestStatus, TestRun } from "../editor/runs";
import type { QaseResultInput } from "../ipc";
import QaseSettingsForm from "../components/QaseSettingsForm.svelte";
import QaseToolbarMenu from "../components/QaseToolbarMenu.svelte";
import GitSettingsForm from "../components/GitSettingsForm.svelte";
import GitToolbarButton from "../components/GitToolbarButton.svelte";
import GitWelcomeButton from "../components/GitWelcomeButton.svelte";
import GitCloneMenuItem from "../components/GitCloneMenuItem.svelte";
import GitPanel from "../components/GitPanel.svelte";
import StatsToolbarButton from "../components/StatsToolbarButton.svelte";
import StatsOverlays from "../components/StatsOverlays.svelte";
import BossBanner from "../components/BossBanner.svelte";
import QasePreviewView from "../components/QasePreviewView.svelte";
import NewRunModal, { type NewRunMode } from "../components/NewRunModal.svelte";
export type { NewRunMode };

export interface PluginSettingsProps {
  onBack: () => void;
}

export interface CaseSyncActionProps {
  relPath: string;
  getLocalJSON: () => string;
  canPushRun: boolean;
  pushResults: QaseResultInput[];
  defaultRunTitle: string;
  activeRunPushed: boolean;
  onPulled: (content: string) => void;
  onPushed: (runId: number, pushedAt: string) => void;
}

export interface RunnerViewProps {
  flatCases: QaseFlatCase[];
  totalCasesCount?: number;
  runMap: QaseRunMap;
  runs?: TestRun[];
  activeRunId?: string | null;
  runHistory?: QaseArchivedRun[];
  statusFilter?: QaseRunStatus | "all";
  runnerCaseId: number | null;
  linkedBugFile?: string;
  linkedBugs?: BugEntry[];
  matchesCase: (item: QaseFlatCase) => boolean;
  matchesScopeCase?: (item: QaseFlatCase) => boolean;
  onOpenRunner: (caseId: number) => void;
  onCloseRunner: () => void;
  onUpdateRun: (next: QaseRunMap) => void;
  onResetRun: () => void;
  onSelectRun?: (runId: string) => void;
  onOpenNewRun?: (initialMode?: NewRunMode) => void;
  onRenameRun?: (runId: string, name: string) => void;
  onCloneRun?: (runId: string) => void;
  onClearRun?: () => void;
  onDeleteRun?: (runId: string) => void;
  onRerunFailed?: () => void;
  onSetStatusFilter?: (status: QaseRunStatus | "all") => void;
  onEditCase: (caseId: number) => void;
  onCasePassed?: (caseId: number) => void;
  onOpenLinkedBug?: (caseId: number) => void;
  onLogBug?: (
    bugKey: string,
    title: string,
    qaseSeverity: string,
    qasePriority: string,
    attachments?: string[],
  ) => Promise<{ ok: boolean; error?: string }>;
}

export interface NewRunModalProps {
  flatCases: QaseFlatCase[];
  sourceRun: TestRun | null;
  runs?: TestRun[];
  initialMode?: NewRunMode;
  suggestedNumber: number;
  onCreate: (opts: {
    mode: NewRunMode;
    name: string;
    statuses: RetestStatus[];
    scopeCaseIds?: number[];
    sourceRunId?: string;
  }) => void;
  onClose: () => void;
}

export interface BugBannerProps {
  relPath: string;
  bugs: BugEntry[];
  openCount: number;
  doneCount: number;
  donePct: number;
  statusFilter: "all" | "open" | "done";
  onToggleFilter: (status: "open" | "done") => void;
}

export interface PluginUIEntry {
  defaultEnabled?: boolean;
  settingsForm?: Component<PluginSettingsProps>;
  toolbarAction?: Component;
  sidebarFooterAction?: Component;
  welcomeAction?: Component;
  vaultMenuAction?: Component<{ onClose: () => void }>;
  caseSyncAction?: Component<CaseSyncActionProps>;
  overlay?: Component;
  runnerView?: Component<RunnerViewProps>;
  newRunModal?: Component<NewRunModalProps>;
  bugBanner?: Component<BugBannerProps>;
}

/**
 * Central map of first-party plugin UI contributions.
 * Core views look up plugin slots here instead of importing plugin components directly.
 */
export const PLUGIN_UI_REGISTRY: Record<string, PluginUIEntry> = {
  "test-runner": {
    defaultEnabled: true,
    runnerView: QasePreviewView,
    newRunModal: NewRunModal,
  },
  qase: {
    settingsForm: QaseSettingsForm,
    caseSyncAction: QaseToolbarMenu,
  },
  git: {
    settingsForm: GitSettingsForm,
    toolbarAction: GitToolbarButton,
    welcomeAction: GitWelcomeButton,
    vaultMenuAction: GitCloneMenuItem,
    overlay: GitPanel,
  },
  "qa-stats": {
    sidebarFooterAction: StatsToolbarButton,
    overlay: StatsOverlays,
  },
  "boss-fight": {
    defaultEnabled: true,
    bugBanner: BossBanner,
  },
};
