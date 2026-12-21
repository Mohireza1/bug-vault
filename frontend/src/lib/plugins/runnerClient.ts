import { RunnerService, call, type FileRunsState } from "../ipc";
import { pluginsStore } from "../state/plugins.svelte";

/**
 * Plugin-gated client adapter for the built-in `test-runner` plugin.
 * Core components call these helpers instead of importing RunnerService directly,
 * ensuring disabled-plugin checks live in one place.
 */

export const TEST_RUNNER_PLUGIN_ID = "test-runner";

export function isTestRunnerEnabled(): boolean {
  return pluginsStore.isEnabled(TEST_RUNNER_PLUGIN_ID);
}

export async function loadRunsState(relPath: string): Promise<FileRunsState | null> {
  if (!relPath || !isTestRunnerEnabled()) return null;
  return call(RunnerService.GetRunsState(relPath));
}

export async function saveRunsState(relPath: string, state: FileRunsState): Promise<boolean> {
  if (!relPath || !isTestRunnerEnabled()) return false;
  await call(RunnerService.SaveRunsState(relPath, state));
  return true;
}

export async function findCaseFilesForBug(bugPath: string): Promise<string[]> {
  if (!bugPath || !isTestRunnerEnabled()) return [];
  try {
    return (await call(RunnerService.FindCaseFilesForBug(bugPath))) ?? [];
  } catch {
    return [];
  }
}

export async function syncCaseStatusFromBug(
  bugPath: string,
  caseId: number,
  status: string,
): Promise<number> {
  if (!bugPath || !isTestRunnerEnabled()) return 0;
  try {
    return await call(RunnerService.SyncCaseStatusFromBug(bugPath, caseId, status));
  } catch {
    return 0;
  }
}
