<script lang="ts">
  import { onPluginEvent } from "../plugins/events";
  import { statsStore } from "../state/stats.svelte";
  import StatsHUD from "./StatsHUD.svelte";
  import StatsModal from "./StatsModal.svelte";
  import ShipCelebration from "./ShipCelebration.svelte";

  $effect(() => {
    void statsStore.load();
    return onPluginEvent((ev) => {
      switch (ev.type) {
        case "bug:logged":
          void statsStore.record("bug_logged");
          break;
        case "bug:closed":
          void statsStore.record("bug_closed");
          break;
        case "bug:critical_closed":
          void statsStore.record("critical_bug_closed");
          break;
        case "bug:linked":
          void statsStore.record("bug_linked");
          break;
        case "screenshot:added":
          void statsStore.record("screenshot_added");
          break;
        case "case:executed":
          void statsStore.record("case_executed");
          break;
        case "case:reset":
          for (let i = 0; i < Math.min(ev.count, 100); i++) {
            void statsStore.record("case_reset");
          }
          break;
        case "run:clean_sweep":
          void statsStore.record("clean_sweep");
          break;
        case "release:shipped":
          statsStore.triggerCelebration(ev.title);
          break;
      }
    });
  });
</script>

<StatsHUD />
<StatsModal />
<ShipCelebration />
