<script module lang="ts">
  export interface BossPalette {
    /** Deep silhouette outline */
    k: string;
    /** Dark shadow tone */
    d: string;
    /** Primary body mid-tone */
    m: string;
    /** Bright highlight */
    h: string;
    /** Secondary accent (horns, trim, wings, metal) */
    a: string;
    /** Glowing eyes / energy core */
    e: string;
    /** Pure spark / bone / teeth */
    w: string;
  }

  export interface BossDef {
    id: string;
    name: string;
    title: string;
    colorClass: string;
    glowColor: string;
    palette: BossPalette;
    grid: string[];
  }

  // Mirror a 12-char left half into a 24-char row without creating a seam.
  function sym(half: string): string {
    return half + [...half].reverse().join("");
  }

  // 12 hand-crafted 24x24 multi-color retro RPG pixel-art bosses.
  // Keys: '.' empty, 'k' outline, 'd' shadow, 'm' mid, 'h' highlight, 'a' accent, 'e' eye/core, 'w' spark/bone.
  export const BOSSES: readonly BossDef[] = [
    {
      // Horned crimson dragon head with flaring bat wings & glowing amber eyes
      id: "segfault-dragon",
      name: "Segfault",
      title: "Wyrm of 0x0",
      colorClass: "text-danger",
      glowColor: "#e56b6f",
      palette: {
        k: "#1a0a0d",
        d: "#6e1b26",
        m: "#b82e3d",
        h: "#ef5b67",
        a: "#f5a65b",
        e: "#ffe46b",
        w: "#fff6e5",
      },
      grid: [
        sym("...kk......."),
        sym("..kaak..kkkk"),
        sym(".kwwaakdmhhh"),
        sym(".kaawakdmmhh"),
        sym("..kaakdmmmhh"),
        sym("...kkdmmhhhh"),
        sym("..kddmhhheeh"),
        sym(".kddmhhewweh"),
        sym("kmmkdmhhheeh"),
        sym("kmhkmhhhhhhm"),
        sym("kmmkmmmmmhhh"),
        sym("kddkmddwwmww"),
        sym("kk.kdmmdwmmw"),
        sym("...kdmddddmm"),
        sym("..kdmmddaaam"),
        sym(".kdmmkdameam"),
        sym(".kdmk.kdaaam"),
        sym("..kk..kdmmdm"),
        sym("......kdmmhh"),
        sym(".....kdmhhmd"),
        sym(".....kddmdmm"),
        sym("....kddk.kdd"),
        sym("...kwwk..kww"),
        sym("...kkkk..kkk"),
      ],
    },
    {
      // Crowned necromancer lich skull in royal violet robes with glowing cyan eyes
      id: "deadlock-lich",
      name: "Deadlock",
      title: "Mutex Sovereign",
      colorClass: "text-italic",
      glowColor: "#c792ea",
      palette: {
        k: "#110a1a",
        d: "#3b235a",
        m: "#6d42a3",
        h: "#a474df",
        a: "#f2c14e",
        e: "#6ef3ff",
        w: "#f4eefc",
      },
      grid: [
        sym("......kk..kk"),
        sym(".....kaakkaa"),
        sym("....kawwaawa"),
        sym("...kaaaaaaaa"),
        sym("...kddmmhhhh"),
        sym("..kdmhwwwwww"),
        sym("..kdwwwwwwww"),
        sym("..kdwwkkeeww"),
        sym("..kdwwkeeeee"),
        sym("..kdwwwkwwww"),
        sym("...kdwwwwwkw"),
        sym("..k.kdwwwwww"),
        sym(".kaakkdwwkww"),
        sym(".kddkmmmmmmm"),
        sym("kdakmmhaaaam"),
        sym("kaakmhhaddam"),
        sym("kddkmhdameem"),
        sym(".kkdmmhaddam"),
        sym("..kdmhhhaaam"),
        sym("..kdmhhhhhhm"),
        sym("...kdmmhhmdm"),
        sym("...kdmmddmmm"),
        sym("..kdmmmdmmdd"),
        sym("..kkkkkkkkkk"),
      ],
    },
    {
      // Twin-headed armored sapphire hydra dragon
      id: "race-hydra",
      name: "Race Hydra",
      title: "Twin-Thread Terror",
      colorClass: "text-h1",
      glowColor: "#82cfff",
      palette: {
        k: "#081421",
        d: "#15446b",
        m: "#2a7cb5",
        h: "#6ec6ff",
        a: "#ff6b6b",
        e: "#ffe066",
        w: "#eef9ff",
      },
      grid: [
        sym(".kkkkk......"),
        sym("kmmhhhkk...."),
        sym("kmheeemk...."),
        sym("kmhhwmmk...."),
        sym("kmwmmmk..kk."),
        sym(".kmmkaakkmmk"),
        sym("..kddkk.khhk"),
        sym("..kmmmk.kmmk"),
        sym("..kmmhhkmhhk"),
        sym("...kmmhhmhhm"),
        sym("...kdmmhhhhm"),
        sym("..kdmmhhmmhm"),
        sym(".kdmmhhmwwhm"),
        sym(".kdmmhmdwwmm"),
        sym("kdmhhmmdeemm"),
        sym("kdmmhmdmwwmm"),
        sym("kddmmmdmhhmm"),
        sym(".kddmmmdmmmm"),
        sym("..kddmmddmmm"),
        sym("..kdmmhmddmm"),
        sym(".kdmmhhmkdmm"),
        sym(".kddmmdk.kdd"),
        sym("..kdddk..kdd"),
        sym("..kkkk...kkk"),
      ],
    },
    {
      // Towering golden-bronze runic golem with glowing visor & chest core
      id: "stack-golem",
      name: "Stack Golem",
      title: "Overflow Colossus",
      colorClass: "text-h3",
      glowColor: "#f5c97a",
      palette: {
        k: "#171109",
        d: "#5c4223",
        m: "#9c723a",
        h: "#d9a962",
        a: "#ff7847",
        e: "#ffe875",
        w: "#fff4d9",
      },
      grid: [
        sym(".....kkkkkkk"),
        sym("....khhhhhhm"),
        sym("...khhhhhhmm"),
        sym("..kddkkkkkkk"),
        sym("khhhkkddeeee"),
        sym("khhmkkddeewe"),
        sym("kmmddkddmmmm"),
        sym("kddkkkddmhhh"),
        sym(".kddmhhhhhhh"),
        sym("kdmhhmmaaamm"),
        sym("kdmhmdakeeea"),
        sym("kdmhmdakeewe"),
        sym("kddmhdakeeea"),
        sym(".kddmmmaaaam"),
        sym("kddkmmhhhhmm"),
        sym("kmdkddmmhhmm"),
        sym("kmwkddmmmmmm"),
        sym("kwwkdmhhhmdm"),
        sym("kkkkdmmmmmdm"),
        sym("...kdmmmmmdm"),
        sym("...kdmmhhmdm"),
        sym("..kdmmmddmmm"),
        sym("..kdddk..kdd"),
        sym("..kkkk...kkk"),
      ],
    },
    {
      // Hooded indigo void phantom with glowing cyan eyes & swirling void core
      id: "null-wraith",
      name: "Null Wraith",
      title: "Pointer Phantom",
      colorClass: "text-accent",
      glowColor: "#7da2f7",
      palette: {
        k: "#090c17",
        d: "#1d2747",
        m: "#374c82",
        h: "#6989d6",
        a: "#9ec5ff",
        e: "#6ef7ff",
        w: "#f0f7ff",
      },
      grid: [
        sym("......kkkkkk"),
        sym(".....kdhhhhh"),
        sym("....kdhhmhhh"),
        sym("...kdhhddddd"),
        sym("..kdmdkkdddd"),
        sym("..kdmkdddddd"),
        sym("..kdmkddeeed"),
        sym("..kdmkddewed"),
        sym("..kdmkddkkdd"),
        sym(".kdmdmkddddd"),
        sym("kdmhmdkmmaaa"),
        sym("kmhmdkdaaewa"),
        sym("kwwdkdaweewa"),
        sym("kdddkdaaaewa"),
        sym(".kdkkdmmaaaa"),
        sym("..k.kdmmmmmm"),
        sym("....kdmmhhhh"),
        sym("...kdmmhhhmm"),
        sym("...kdmmmhhmm"),
        sym("..kdmdmdmmmm"),
        sym("..kddkddmddd"),
        sym(".kddk.kddkdd"),
        sym("..k...kk..kk"),
        sym("............"),
      ],
    },
    {
      // Cybernetic teal scarab beetle with antennae, 6 legs, glowing crystal shell
      id: "heisenbug",
      name: "Heisenbug",
      title: "Observer's Curse",
      colorClass: "text-code",
      glowColor: "#7fd4ff",
      palette: {
        k: "#071319",
        d: "#124252",
        m: "#1e7c94",
        h: "#55c6e0",
        a: "#c792ea",
        e: "#fff066",
        w: "#e8fbff",
      },
      grid: [
        sym("..kk........"),
        sym(".kaak..kk..."),
        sym("..kk..khhk.."),
        sym("...kk.kaak.."),
        sym("....kkkmmmmm"),
        sym("..kkdmmhhhhm"),
        sym(".kddkdmhhhmm"),
        sym("kdkkdmheeehm"),
        sym("kk.kdmheewhm"),
        sym("...kdmmhhhhm"),
        sym("kkkdaammhhaa"),
        sym("kddkdammaaah"),
        sym(".kkkdmmhhhhh"),
        sym("..kkdmhheeeh"),
        sym(".kdkdmhheewe"),
        sym("kdkkdmhheeeh"),
        sym("kk.kdaamhhhh"),
        sym("...kddmmhhhh"),
        sym(".kk.kddmmmmm"),
        sym("kdk..kdhhhmm"),
        sym("kk...kdmmmmd"),
        sym("......kddddd"),
        sym(".......kkkkk"),
        sym("............"),
      ],
    },
    {
      // Crowned emerald acid slime king with fierce grin & dripping bubbles
      id: "memory-leech",
      name: "Heap Leech",
      title: "Leak Devourer",
      colorClass: "text-h2",
      glowColor: "#7ee7a8",
      palette: {
        k: "#08170e",
        d: "#175232",
        m: "#2a9458",
        h: "#6ee69d",
        a: "#f5c97a",
        e: "#ff5c6a",
        w: "#f0fff5",
      },
      grid: [
        sym("....kk...kk."),
        sym("...kaakkkaak"),
        sym("...kaawaaawa"),
        sym("....kaaaaaaa"),
        sym("...kdmmmmhhh"),
        sym("..kdmmhhhhhh"),
        sym(".kdmmhhwhhhh"),
        sym("kdmmhmmmmhhh"),
        sym("kdmmkkeeeemm"),
        sym("kdmmkkeeewmm"),
        sym("kdmmhmmmmmmm"),
        sym("kdmmhkkkkkkk"),
        sym("kdmhkwwkwwkw"),
        sym("kdmhkddddddd"),
        sym("kdmhkwwkwwkw"),
        sym("kdmmhkkkkkkk"),
        sym("kdmmhhhhhhhm"),
        sym("kdmmhhmmmhhm"),
        sym(".kdmmhhhhhhm"),
        sym(".kdmmmddddmm"),
        sym("kdmhdmddmdmh"),
        sym("kdmmmmddmmmm"),
        sym(".kkkkk..kkkk"),
        sym("............"),
      ],
    },
    {
      // Coiled golden serpent / cobra with flared hood & ruby crest
      id: "infinite-wyrm",
      name: "Loop Wyrm",
      title: "Endlessly Spinning",
      colorClass: "text-bold",
      glowColor: "#ffcb6b",
      palette: {
        k: "#1a1106",
        d: "#6b4111",
        m: "#bf7a1f",
        h: "#f7c45e",
        a: "#e56b6f",
        e: "#6ef3ff",
        w: "#fff9e5",
      },
      grid: [
        sym("....kkkk...."),
        sym("...kdhhhk..."),
        sym("..kdhhhaah.."),
        sym("..kdhheeeh.."),
        sym("..kdhheewh.."),
        sym("..kdhhhhhh.."),
        sym(".kdmmwwmmhh."),
        sym("kdmmhhhmmhhm"),
        sym("kdmhhmmhhmhh"),
        sym("kdhhmddmhhmd"),
        sym(".kdmhmddmhhm"),
        sym("..kdmmddmmhm"),
        sym("...kdmmmmhhh"),
        sym("..kdmmhhhhhm"),
        sym(".kdmmhhddhhm"),
        sym("kdmmhmd..mdm"),
        sym("kdhhmmd..mdm"),
        sym("kdhmmhhmmhhm"),
        sym("kdmhhhmmhhhm"),
        sym(".kdmhhhhhhmm"),
        sym("..kdmmmmmmdd"),
        sym("...kdddddd.."),
        sym("....kkkkk..."),
        sym("............"),
      ],
    },
    {
      // Mischievous violet horned demon imp with bat wings & glowing emerald core
      id: "flaky-imp",
      name: "Flaky Imp",
      title: "Green on Retry",
      colorClass: "text-quote",
      glowColor: "#a78bfa",
      palette: {
        k: "#120a1f",
        d: "#3e266e",
        m: "#7048c4",
        h: "#ab8bf7",
        a: "#7ee7a8",
        e: "#ffe46b",
        w: "#f6f2ff",
      },
      grid: [
        sym("..kk........"),
        sym(".kwwk......."),
        sym(".kwwak..kkkk"),
        sym("..kaak.khhhh"),
        sym("..kddakmhhhh"),
        sym("...kddkmhhmm"),
        sym("..kdmhhhmmhh"),
        sym(".kdmmhhkeeeh"),
        sym(".kdmmhhkewwh"),
        sym(".kdmhhhhmmhh"),
        sym("..kdmmmwwwww"),
        sym("kk.kdmmkwwkw"),
        sym("kdkkdmhhhhhm"),
        sym("khkkdmmmmmmm"),
        sym(".kkkdmaaaaam"),
        sym("..kdmkaeeeam"),
        sym("..kdmkaeweam"),
        sym("...kdkaaaaam"),
        sym("...kddmhhhhm"),
        sym("..kdmmmdmmmm"),
        sym("..kdmhdkddmm"),
        sym("..kddk..kddm"),
        sym(".khhk...khhh"),
        sym(".kkkk...kkkk"),
      ],
    },
    {
      // Dark hooded skeleton reaper wielding a gleaming curved scythe
      id: "cron-reaper",
      name: "Cron Reaper",
      title: "Midnight Scythe",
      colorClass: "text-danger",
      glowColor: "#e56b6f",
      palette: {
        k: "#0e0c12",
        d: "#2e2838",
        m: "#534866",
        h: "#8b7da3",
        a: "#d5dce6",
        e: "#ff5c6a",
        w: "#ffffff",
      },
      grid: [
        "....kkkkkk....kkkkkkkk..",
        "...kdhhmmhk.kkwwwwaaaak.",
        "..kdhhmmddkkaawwaaadddk.",
        "..kdhddddddkwwaaakkkkk..",
        "..kdhkwwkwkkaaakk.......",
        "..kdhkwkeek.kdak........",
        "..kdhkwwwwk.kdak........",
        "..kdhdkkwkk.kdak........",
        "...kdhmwmmk.kdak........",
        "..kdhhmwwmk.kdak........",
        ".kdhhmmeemk.kdak........",
        ".kdhdmmeemk.kdak........",
        "kdhhdmmmmmk.kdak........",
        "kdhddkmmddk.kdak........",
        "kddk.kdhddk.kdak........",
        ".kk..kdhmdk.kdak........",
        ".....kdhmdk.kdak........",
        "....kdhhmdk.kdak........",
        "....kdhhmdk.kdak........",
        "...kdhhmmdk.kdak........",
        "...kddmmdmk.kdak........",
        "..kddmddmddk.kk.........",
        "..kddk.kddk.............",
        "..kkk...kkk.............",
      ],
    },
    {
      // Spectral ice-blue horned knight ghost with glowing crimson visor
      id: "ghost-regression",
      name: "Regression",
      title: "Once Fixed Shade",
      colorClass: "text-h1",
      glowColor: "#82cfff",
      palette: {
        k: "#08121a",
        d: "#1c3d54",
        m: "#3c7da6",
        h: "#8cd4fa",
        a: "#f5c97a",
        e: "#ff6b6b",
        w: "#f2fbff",
      },
      grid: [
        sym("..kk........"),
        sym(".kaak..kkkkk"),
        sym(".kwaakkhhhhh"),
        sym("..kwwkhhhhhm"),
        sym("..kdhhmhhmmm"),
        sym(".kdhhmhhmhmm"),
        sym(".kdhkddddddd"),
        sym(".kdhkdeeeeee"),
        sym(".kdhkdeweeee"),
        sym(".kdhkddddddd"),
        sym("kkdhkmmhhhmm"),
        sym("khdmkddaaaad"),
        sym("kdhmkdawwawd"),
        sym("kdmhkddaaaad"),
        sym(".kdkkdmhhhhm"),
        sym("..k.kdmmhhhh"),
        sym("...kdmmhhhmm"),
        sym("...kdmmmhhmm"),
        sym("..kdmdmhmmdm"),
        sym("..kdmmddmdmm"),
        sym(".kdmhdkddkdd"),
        sym(".kddk.kdk.kk"),
        sym("..k...k.k..."),
        sym("............"),
      ],
    },
    {
      // Fierce coral-red crowned kraken octopus with sweeping tentacles
      id: "cors-kraken",
      name: "CORS Kraken",
      title: "Origin Blocker",
      colorClass: "text-h3",
      glowColor: "#f78c6c",
      palette: {
        k: "#170a09",
        d: "#59221d",
        m: "#a64035",
        h: "#e87868",
        a: "#f2c14e",
        e: "#ffe866",
        w: "#fff4ed",
      },
      grid: [
        sym(".....kk..kk."),
        sym("....kaakkaak"),
        sym("...kawwaaawa"),
        sym("..kddaaaaaaa"),
        sym(".kdhhhhhmmmm"),
        sym(".kdhhmhhhhhm"),
        sym(".kdhhmhhhhhm"),
        sym("..kdmmheeeeh"),
        sym("..kdmmhewwhh"),
        sym("..kdmmhhhhhh"),
        sym("...kdmmhhhmm"),
        sym("kk.kdmmddmmm"),
        sym("kdkkdmmwwmmm"),
        sym("kmkkdmmddmmm"),
        sym(".kmdmmhhhmmm"),
        sym("..kmmmddmmmm"),
        sym(".kmdkdmmdkmm"),
        sym("kmdk.kddk.km"),
        sym("kdk..kmdk.kd"),
        sym("kmk..kdk..kk"),
        sym(".k..kmdk...."),
        sym("....kdk....."),
        sym("....kk......"),
        sym("............"),
      ],
    },
  ];

  interface PathLayer {
    fill: string;
    d: string;
  }

  const LAYER_CACHE: Record<string, PathLayer[]> = Object.create(null);

  function getBossLayers(boss: BossDef): PathLayer[] {
    const cached = LAYER_CACHE[boss.id];
    if (cached) return cached;
    const buckets: Record<string, string> = Object.create(null);
    for (let y = 0; y < boss.grid.length; y++) {
      const row = boss.grid[y] ?? "";
      for (let x = 0; x < row.length; x++) {
        const ch = row[x];
        if (!ch || ch === ".") continue;
        buckets[ch] = (buckets[ch] ?? "") + `M${x} ${y}h1v1h-1z`;
      }
    }
    const order: (keyof BossPalette)[] = ["k", "d", "m", "h", "a", "w", "e"];
    const layers: PathLayer[] = [];
    for (const key of order) {
      const d = buckets[key];
      if (d) {
        layers.push({ fill: boss.palette[key], d });
      }
    }
    LAYER_CACHE[boss.id] = layers;
    return layers;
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

  let { boss, size = 56, defeated = false, class: className = "" }: Props = $props();
  let layers = $derived(getBossLayers(boss));
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  shape-rendering="crispEdges"
  class="shrink-0 {defeated ? 'opacity-40 grayscale' : ''} {className}"
  aria-hidden="true"
>
  {#each layers as layer (layer.fill)}
    <path d={layer.d} fill={layer.fill} />
  {/each}
</svg>
