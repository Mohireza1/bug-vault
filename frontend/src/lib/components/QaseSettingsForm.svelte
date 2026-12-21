<script lang="ts">
  import { onMount } from "svelte";
  import { Browser } from "@wailsio/runtime";
  import { QaseService, call, type QaseConfigView, type QaseProject } from "../ipc";

  interface Props {
    onBack: () => void;
  }

  let { onBack }: Props = $props();

  let qaseConfig = $state<QaseConfigView | null>(null);
  let qaseToken = $state("");
  let qaseProject = $state("");
  let qaseBaseUrl = $state("https://api.qase.io/v1");
  let qaseProjects = $state<QaseProject[]>([]);
  let qaseBusy = $state(false);
  let qaseError = $state<string | null>(null);
  let qaseStatus = $state<string | null>(null);

  onMount(async () => {
    try {
      const cfg = await call(QaseService.GetConfig());
      qaseConfig = cfg;
      qaseToken = "";
      qaseProject = cfg.defaultProject;
      qaseBaseUrl = cfg.baseUrl || "https://api.qase.io/v1";
    } catch (e) {
      qaseError = e instanceof Error ? e.message : String(e);
    }
  });

  async function saveAndTestQase(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    qaseBusy = true;
    qaseError = null;
    qaseStatus = null;
    try {
      const cfg = await call(QaseService.SaveConfig(qaseToken, qaseProject, qaseBaseUrl));
      qaseConfig = cfg;
      qaseToken = "";
      if (cfg.hasToken) {
        const list = (await call(QaseService.ListProjects())) ?? [];
        qaseProjects = list;
        if (!qaseProject && list[0]) {
          qaseProject = list[0].code;
          qaseConfig = await call(QaseService.SaveConfig("", qaseProject, qaseBaseUrl));
        }
        qaseStatus = `Connected — ${list.length} project${list.length === 1 ? "" : "s"} accessible.`;
      } else {
        qaseStatus = "Saved (no token configured).";
      }
    } catch (err) {
      qaseError = err instanceof Error ? err.message : String(err);
    } finally {
      qaseBusy = false;
    }
  }

  async function clearQaseConfig(): Promise<void> {
    qaseBusy = true;
    qaseError = null;
    qaseStatus = null;
    try {
      qaseConfig = await call(QaseService.ClearConfig());
      qaseToken = "";
      qaseProject = "";
      qaseProjects = [];
      qaseStatus = "Qase credentials removed.";
    } catch (err) {
      qaseError = err instanceof Error ? err.message : String(err);
    } finally {
      qaseBusy = false;
    }
  }
</script>

<form onsubmit={saveAndTestQase} class="space-y-3.5">
  <div class="flex items-center justify-between">
    <div class="flex items-center gap-2">
      <button
        type="button"
        onclick={onBack}
        title="Back to plugins"
        aria-label="Back to plugins"
        class="flex h-7 w-7 items-center justify-center rounded text-muted hover:bg-hover hover:text-text"
      >
        <svg
          class="h-3.5 w-3.5"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m15 18-6-6 6-6" />
        </svg>
      </button>
      <span class="text-[13px] font-semibold text-text">Qase</span>
    </div>
    <span class="font-mono text-[10.5px] text-subtle">v1.0.0</span>
  </div>

  <p class="text-[11.5px] text-subtle">
    Stored locally outside your vaults (<span class="font-mono text-muted">qase.json</span>) so API
    tokens never enter git.
  </p>

  <div>
    <label
      for="qase-token"
      class="mb-1 flex items-center justify-between text-[12px] font-medium text-muted"
    >
      <span class="flex items-center gap-2">
        <span>API token</span>
        <button
          type="button"
          onclick={() => void Browser.OpenURL("https://app.qase.io/user/api/token")}
          class="inline-flex items-center gap-0.5 text-[11px] font-normal text-accent hover:underline"
          title="Open Qase API tokens page in browser"
        >
          Get token
          <svg
            class="h-2.5 w-2.5"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path
              d="M15 3h6v6M10 14 21 3M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"
            />
          </svg>
        </button>
      </span>
      {#if qaseConfig?.hasToken}
        <span class="font-mono text-[10.5px] text-h2">{qaseConfig.maskedToken}</span>
      {/if}
    </label>
    <input
      id="qase-token"
      type="password"
      dir="ltr"
      bind:value={qaseToken}
      placeholder={qaseConfig?.hasToken
        ? "Leave blank to keep saved token"
        : "Paste Qase API token…"}
      autocomplete="off"
      class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[12px] text-text placeholder:text-subtle focus:border-accent focus:outline-none"
    />
  </div>

  <div class="grid grid-cols-2 gap-2.5">
    <div>
      <label for="qase-project" class="mb-1 block text-[12px] font-medium text-muted">
        Default project
      </label>
      <input
        id="qase-project"
        dir="ltr"
        bind:value={qaseProject}
        placeholder="S52"
        autocomplete="off"
        class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[12px] text-text uppercase placeholder:text-subtle focus:border-accent focus:outline-none"
      />
    </div>
    <div>
      <label for="qase-base-url" class="mb-1 block text-[12px] font-medium text-muted">
        API URL
      </label>
      <input
        id="qase-base-url"
        dir="ltr"
        bind:value={qaseBaseUrl}
        autocomplete="off"
        class="h-8 w-full rounded border border-border bg-bg px-2.5 font-mono text-[11.5px] text-text focus:border-accent focus:outline-none"
      />
    </div>
  </div>

  {#if qaseProjects.length > 0}
    <div class="flex flex-wrap gap-1.5">
      {#each qaseProjects as proj (proj.code)}
        <button
          type="button"
          onclick={() => (qaseProject = proj.code)}
          aria-pressed={qaseProject.toUpperCase() === proj.code}
          class="rounded border px-2 py-0.5 text-[11px] {qaseProject.toUpperCase() === proj.code
            ? 'border-accent bg-surface text-text'
            : 'border-border bg-bg/60 text-muted hover:text-text'}"
        >
          <span class="font-mono text-accent">{proj.code}</span>
          <span class="ml-1">{proj.title}</span>
        </button>
      {/each}
    </div>
  {/if}

  {#if qaseError}
    <p class="rounded border border-danger/30 bg-danger/10 px-2.5 py-1.5 text-[12px] text-danger">
      {qaseError}
    </p>
  {/if}
  {#if qaseStatus}
    <p class="rounded border border-h2/30 bg-h2/10 px-2.5 py-1.5 text-[12px] text-h2">
      {qaseStatus}
    </p>
  {/if}

  <div class="flex items-center justify-between pt-2">
    {#if qaseConfig?.hasToken}
      <button
        type="button"
        disabled={qaseBusy}
        onclick={() => void clearQaseConfig()}
        class="h-8 rounded border border-border px-3 text-[12px] text-danger hover:bg-danger/10 disabled:opacity-50"
      >
        Disconnect
      </button>
    {:else}
      <span></span>
    {/if}
    <div class="flex gap-1.5">
      <button
        type="submit"
        disabled={qaseBusy}
        class="h-8 rounded bg-accent px-3.5 text-[12px] font-medium text-bg hover:opacity-90 disabled:opacity-50"
      >
        {qaseBusy ? "Testing…" : "Save & Test"}
      </button>
    </div>
  </div>
</form>
