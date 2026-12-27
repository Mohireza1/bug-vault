/**
 * The ONLY module UI code should use to talk to Go.
 * Components import from "lib/ipc", never from "bindings/" directly.
 */
import { Events } from "@wailsio/runtime";
import {
  AppService,
  GitService,
  PluginService,
  QaseService,
  RunnerService,
  StatsService,
  VaultService,
} from "../../../bindings/bug-vault/internal/services";
export {
  AppService,
  GitService,
  PluginService,
  QaseService,
  RunnerService,
  StatsService,
  VaultService,
};

export interface FileChangedEvent {
  relPath: string;
  deleted: boolean;
}

/**
 * Subscribe to asynchronous external file-change notifications from Go.
 * Returns an unsubscribe function.
 */
export function onFileChanged(cb: (ev: FileChangedEvent) => void): () => void {
  return Events.On("vault:file-changed", (ev) => {
    const data = ev?.data as Partial<FileChangedEvent> | undefined;
    if (data && typeof data.relPath === "string") {
      cb({ relPath: data.relPath, deleted: Boolean(data.deleted) });
    }
  });
}

/**
 * Subscribe to asynchronous vault / source directory tree change notifications.
 * Returns an unsubscribe function.
 */
export function onTreeChanged(cb: () => void): () => void {
  return Events.On("vault:tree-changed", () => {
    cb();
  });
}
export type {
  AppInfo,
  LogSnapshot,
  VaultState,
} from "../../../bindings/bug-vault/internal/services";
export type { Plugin as PluginInfo } from "../../../bindings/bug-vault/internal/core/plugins";
export type {
  Change as GitChange,
  CloneResult as GitCloneResult,
  CommitInfo as GitCommitInfo,
  ConfigView as GitConfig,
  DiscoveredVault as GitDiscoveredVault,
  Status as GitStatus,
  SyncResult as GitSyncResult,
} from "../../../bindings/bug-vault/internal/core/git";
export type {
  Badge as StatsBadge,
  LevelInfo as StatsLevelInfo,
  Quest as StatsQuest,
  Snapshot as StatsSnapshot,
  StoryStage as StatsStoryStage,
  WrappedCard as StatsWrappedCard,
} from "../../../bindings/bug-vault/internal/core/stats";
export type {
  ExternalRef as TestRunExternalRef,
  FileRunsState,
  RunRecord as TestRunRecordDTO,
} from "../../../bindings/bug-vault/internal/core/runner";
export type {
  ConfigView as QaseConfigView,
  Project as QaseProject,
  PushRunSummary as QasePushRunSummary,
  ResultInput as QaseResultInput,
  RunSummary as QaseRunSummary,
  StepResultInput as QaseStepResultInput,
  SuiteSummary as QaseSuiteSummary,
  SyncApplyResult as QaseSyncApplyResult,
  SyncDiffItem as QaseSyncDiffItem,
  SyncPlan as QaseSyncPlan,
} from "../../../bindings/bug-vault/internal/core/qase";
export { FileKind } from "../../../bindings/bug-vault/internal/core/vault";
export type {
  BugFileStatus,
  Entry as VaultEntry,
  FileContent,
  Node as TreeNode,
  ProjectReadiness,
  Protocol as VaultProtocol,
  Source as VaultSource,
  SourceNode,
  StandardItem,
  StandardSubtask,
  Template as VaultTemplate,
} from "../../../bindings/bug-vault/internal/core/vault";
export { TestState } from "../../../bindings/bug-vault/internal/core/tests";
export type {
  FileReport as TestFileReport,
  Suite as TestSuite,
  TestCase,
} from "../../../bindings/bug-vault/internal/core/tests";

export type AppErrorKind = "invalid" | "not_found" | "io" | "internal";

const KINDS: readonly AppErrorKind[] = ["invalid", "not_found", "io", "internal"];

/** Typed error mirroring Go's apperr.Error. */
export class AppError extends Error {
  readonly kind: AppErrorKind;

  constructor(kind: AppErrorKind, message: string) {
    super(message);
    this.name = "AppError";
    this.kind = kind;
  }
}

/**
 * Convert whatever a Go call rejected with into an AppError.
 * Go errors arrive as text; apperr.Error encodes {"kind","message"} as JSON,
 * anything else becomes kind "internal".
 */
export function toAppError(e: unknown): AppError {
  if (e instanceof AppError) return e;

  const text = e instanceof Error ? e.message : String(e ?? "");
  const json = extractJson(text);
  if (json && typeof json.message === "string" && json.message.trim() !== "") {
    const kind = KINDS.find((k) => k === json.kind) ?? "internal";
    return new AppError(kind, json.message);
  }
  const fallback = text.trim() || "Something went wrong. Please try again.";
  return new AppError("internal", fallback);
}

/** Return a clean, user-facing error message from any thrown value. */
export function errorMessage(e: unknown): string {
  return toAppError(e).message;
}

/** Await a Go call and rethrow failures as a typed AppError. */
export async function call<T>(p: Promise<T>): Promise<T> {
  try {
    return await p;
  } catch (e) {
    throw toAppError(e);
  }
}

function extractJson(text: string): { kind?: unknown; message?: unknown } | null {
  const start = text.indexOf("{");
  const end = text.lastIndexOf("}");
  if (start === -1 || end <= start) return null;
  try {
    const v: unknown = JSON.parse(text.slice(start, end + 1));
    return typeof v === "object" && v !== null ? v : null;
  } catch {
    return null;
  }
}
