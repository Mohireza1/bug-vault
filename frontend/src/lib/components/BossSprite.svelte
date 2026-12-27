<script module lang="ts">
  export interface BossDef {
    id: string;
    name: string;
    title: string;
    colorClass: string;
    glowColor: string;
    grid: string[];
  }

  // 12 hand-plotted 16x16 pixel-art bosses matching Bug Vault's crisp retro style.
  // '.' = empty, '1' = primary silhouette, '2' = armor/highlight, '3' = glowing eyes/core.
  export const BOSSES: readonly BossDef[] = [
    {
      id: "segfault-dragon",
      name: "Segfault",
      title: "Wyrm of 0x0",
      colorClass: "text-danger",
      glowColor: "var(--color-danger)",
      grid: [
        "..11........11..",
        ".1211......1121.",
        ".11211111111211.",
        "..111222222111..",
        ".11122111122111.",
        "1121133113311211",
        "1211111111111121",
        ".11121111112111.",
        "..111122221111..",
        ".12111233211121.",
        "1121111221111211",
        "11.1111111111.11",
        "...1112112111...",
        "..111.1111.111..",
        "..11..1..1..11..",
        ".11..........11.",
      ],
    },
    {
      id: "deadlock-lich",
      name: "Deadlock",
      title: "Mutex Sovereign",
      colorClass: "text-italic",
      glowColor: "var(--color-italic)",
      grid: [
        ".....111111.....",
        "...1122222211...",
        "..122111111221..",
        "..111111111111..",
        ".11122111122111.",
        ".11133111133111.",
        ".11111122111111.",
        "..111111111111..",
        "...1211221121...",
        ".11111133111111.",
        "1121112332111211",
        "11.1111221111.11",
        "1..1112112111..1",
        "...11.1111.11...",
        "..11..1111..11..",
        "..1...1..1...1..",
      ],
    },
    {
      id: "race-hydra",
      name: "Race Hydra",
      title: "Twin-Thread Terror",
      colorClass: "text-h1",
      glowColor: "var(--color-h1)",
      grid: [
        ".1111......1111.",
        "122211....112221",
        "113321....123311",
        "111111.11.111111",
        ".11211122111211.",
        "..111113311111..",
        "...1112222111...",
        "...1111111111...",
        "..121112211121..",
        ".11211233211211.",
        ".11111122111111.",
        "..111111111111..",
        ".111111..111111.",
        ".11211....11211.",
        "11111......11111",
        "11............11",
      ],
    },
    {
      id: "stack-golem",
      name: "Stack Golem",
      title: "Overflow Colossus",
      colorClass: "text-h3",
      glowColor: "var(--color-h3)",
      grid: [
        "...1111111111...",
        "..122222222221..",
        ".11211111111211.",
        ".11113311331111.",
        ".11111122111111.",
        "1112222222222111",
        "1221111111111221",
        "1211122332211121",
        "1211123333211121",
        "1211122332211121",
        "1111111111111111",
        "..112211112211..",
        "..11221..12211..",
        "..11111..11111..",
        ".112211..112211.",
        ".111111..111111.",
      ],
    },
    {
      id: "null-wraith",
      name: "Null Wraith",
      title: "Pointer Phantom",
      colorClass: "text-accent",
      glowColor: "var(--color-accent)",
      grid: [
        ".....111111.....",
        "...1122222211...",
        "..122111111221..",
        ".12111111111121.",
        ".11113311331111.",
        ".11113311331111.",
        ".11111111111111.",
        "1112111331112111",
        "1211112332111121",
        "1111111221111111",
        ".11111111111111.",
        ".11211111111211.",
        ".11.11122111.11.",
        ".1..11.11.11..1.",
        "....1..11..1....",
        ".......1........",
      ],
    },
    {
      id: "heisenbug",
      name: "Heisenbug",
      title: "Observer's Curse",
      colorClass: "text-code",
      glowColor: "var(--color-code)",
      grid: [
        "..11...11...11..",
        "...11.1221.11...",
        "....11111111....",
        "..112211112211..",
        ".12113311331121.",
        "1111111111111111",
        "1.122113311221.1",
        "..111123321111..",
        "1.112112211211.1",
        "11.1111111111.11",
        "..112211112211..",
        ".11.11111111.11.",
        "11..11.11.11..11",
        "....1..11..1....",
        "...1...11...1...",
        "................",
      ],
    },
    {
      id: "memory-leech",
      name: "Heap Leech",
      title: "Leak Devourer",
      colorClass: "text-h2",
      glowColor: "var(--color-h2)",
      grid: [
        "....11111111....",
        "..112222222211..",
        ".12111111111121.",
        "1111331111331111",
        "1211112222111121",
        "1111233333321111",
        "1111231111321111",
        "1121122222211211",
        ".11111111111111.",
        "..112112211211..",
        ".11111111111111.",
        "11.1121..1211.11",
        "1..111....111..1",
        "...11......11...",
        "..11........11..",
        "................",
      ],
    },
    {
      id: "infinite-wyrm",
      name: "Loop Wyrm",
      title: "Endlessly Spinning",
      colorClass: "text-bold",
      glowColor: "var(--color-bold)",
      grid: [
        "..11111..11111..",
        ".12222111122221.",
        "1211112112111121",
        "1113311221133111",
        "1111111111111111",
        ".11221133112211.",
        "..111123321111..",
        ".11121122112111.",
        "1211111111111121",
        "1112211111122111",
        "1111111111111111",
        ".11211111111211.",
        "..111222222111..",
        "...1111111111...",
        ".....111111.....",
        "................",
      ],
    },
    {
      id: "flaky-imp",
      name: "Flaky Imp",
      title: "Green on Retry",
      colorClass: "text-quote",
      glowColor: "var(--color-quote)",
      grid: [
        ".11..........11.",
        "1211........1121",
        "1121111111111211",
        ".11222222222211.",
        "..111111111111..",
        "..113311113311..",
        ".11111122111111.",
        ".11211333311211.",
        "..111111111111..",
        ".11221122112211.",
        "1111112332111111",
        "11.1111221111.11",
        "...1111111111...",
        "..111.1111.111..",
        "..11..1..1..11..",
        "................",
      ],
    },
    {
      id: "cron-reaper",
      name: "Cron Reaper",
      title: "Midnight Scythe",
      colorClass: "text-danger",
      glowColor: "var(--color-danger)",
      grid: [
        "1111111111......",
        "122222221111....",
        "111....112211...",
        "......11111121..",
        "......11331111..",
        "......11111111..",
        ".....111221111..",
        "....1112332111..",
        "...11111221111..",
        "..111111111111..",
        ".11..112112111..",
        "11...11111111...",
        ".....11.11.11...",
        "....11..11..11..",
        "....1...11...1..",
        "................",
      ],
    },
    {
      id: "ghost-regression",
      name: "Regression",
      title: "Once Fixed Shade",
      colorClass: "text-h1",
      glowColor: "var(--color-h1)",
      grid: [
        "....11111111....",
        "..112222222211..",
        ".12111111111121.",
        ".11113311331111.",
        ".11113311331111.",
        "1111111111111111",
        "1211112222111121",
        "1111123333211111",
        "1111112222111111",
        ".11111111111111.",
        ".11211111111211.",
        ".11111111111111.",
        ".111.112211.111.",
        ".11..11..11..11.",
        ".1...1....1...1.",
        "................",
      ],
    },
    {
      id: "cors-kraken",
      name: "CORS Kraken",
      title: "Origin Blocker",
      colorClass: "text-h3",
      glowColor: "var(--color-h3)",
      grid: [
        ".....111111.....",
        "...1122222211...",
        "..122111111221..",
        ".12111111111121.",
        ".11133111133111.",
        ".11111122111111.",
        ".11112333321111.",
        "..111112211111..",
        ".11111111111111.",
        "1121121111211211",
        "11.1111221111.11",
        "1..1111111111..1",
        "...11.1111.11...",
        "..11..11.11..11.",
        ".11...1...1...11",
        "................",
      ],
    },
  ];

  interface BossPaths {
    primary: string;
    highlight: string;
    core: string;
  }

  const PATH_CACHE: Record<string, BossPaths> = Object.create(null);

  function getBossPaths(boss: BossDef): BossPaths {
    const cached = PATH_CACHE[boss.id];
    if (cached) return cached;
    let primary = "";
    let highlight = "";
    let core = "";
    for (let y = 0; y < boss.grid.length; y++) {
      const row = boss.grid[y] ?? "";
      for (let x = 0; x < row.length; x++) {
        const ch = row[x];
        if (ch === "1") primary += `M${x} ${y}h1v1h-1z`;
        else if (ch === "2") highlight += `M${x} ${y}h1v1h-1z`;
        else if (ch === "3") core += `M${x} ${y}h1v1h-1z`;
      }
    }
    const built = { primary, highlight, core };
    PATH_CACHE[boss.id] = built;
    return built;
  }

  export function pickBossForPath(relPath: string): BossDef {
    let h = 2166136261;
    for (let i = 0; i < relPath.length; i++) {
      h ^= relPath.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    return BOSSES[(h >>> 0) % BOSSES.length]!;
  }
</script>

<script lang="ts">
  interface Props {
    boss: BossDef;
    size?: number;
    defeated?: boolean;
    class?: string;
  }

  let { boss, size = 48, defeated = false, class: className = "" }: Props = $props();
  let paths = $derived(getBossPaths(boss));
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 16 16"
  shape-rendering="crispEdges"
  class="shrink-0 {defeated ? 'text-subtle opacity-45' : boss.colorClass} {className}"
  aria-hidden="true"
>
  {#if paths.primary}
    <path d={paths.primary} fill="currentColor" />
  {/if}
  {#if paths.highlight}
    <path d={paths.highlight} fill="currentColor" opacity="0.6" />
  {/if}
  {#if paths.core}
    <path d={paths.core} fill={defeated ? "currentColor" : "var(--color-heading)"} />
  {/if}
</svg>
