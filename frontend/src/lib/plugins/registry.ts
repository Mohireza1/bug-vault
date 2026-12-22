import type { Component } from "svelte";
import type { QaseArchivedRun, QaseFlatCase, QaseRunMap, QaseRunStatus } from "../editor/qase";
import type { RetestStatus, TestRun } from "../editor/runs";
import QaseSettingsForm from "../components/QaseSettingsForm.svelte";
import GitSettingsForm from "../components/GitSettingsForm.svelte";
import GitToolbarButton from "../components/GitToolbarButton.svelte";
import GitPanel from "../components/GitPanel.svelte";
import StatsToolbarButton from "../components/StatsToolbarButton.svelte";
import StatsOverlays from "../components/StatsOverlays.svelte";
import QasePreviewView from "../components/QasePreviewView.svelte";
import NewRunModal, { type NewRunMode } from "../components/NewRunModal.svelte";

export interface PluginSettingsProps {
  onBack: () => void;
}

export interface RunnerViewProps {
  flatCases: QaseFlatCase[];
  runMap: QaseRunMap;
  runs?: TestRun[];
  activeRunId?: string | null;
  runHistory?: QaseArchivedRun[];
  statusFilter?: QaseRunStatus | "all";
  runnerCaseId: number | null;
  linkedBugFile?: string;
  matchesCase: (item: QaseFlatCase) => boolean;
  matchesScopeCase?: (item: QaseFlatCase) => boolean;
  onOpenRunner: (caseId: number) => void;
  onCloseRunner: () => void;
  onUpdateRun: (next: QaseRunMap) => void;
  onResetRun: () => void;
  onSelectRun?: (runId: string) => void;
  onOpenNewRun?: () => void;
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
  sourceRun: TestRun;
  suggestedNumber: number;
  onCreate: (opts: {
    mode: NewRunMode;
    name: string;
    statuses: RetestStatus[];
    scopeCaseIds?: number[];
  }) => void;
  onClose: () => void;
}

export interface PluginUIEntry {
  defaultEnabled?: boolean;
  settingsForm?: Component<PluginSettingsProps>;
  toolbarAction?: Component;
  sidebarFooterAction?: Component;
  overlay?: Component;
  runnerView?: Component<RunnerViewProps>;
  newRunModal?: Component<NewRunModalProps>;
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
  qase: { settingsForm: QaseSettingsForm },
  git: {
    settingsForm: GitSettingsForm,
    toolbarAction: GitToolbarButton,
    overlay: GitPanel,
  },
  "qa-stats": {
    sidebarFooterAction: StatsToolbarButton,
    overlay: StatsOverlays,
  },
};
