<script lang="ts">
  interface Props {
    name: string;
    class?: string;
  }

  let { name, class: cls = "h-3.5 w-3.5" }: Props = $props();

  type IconKind =
    | "bugs"
    | "tasks"
    | "cases"
    | "markdown"
    | "test"
    | "jmeter"
    | "html"
    | "code"
    | "data"
    | "image"
    | "table"
    | "shell"
    | "file";

  const kind = $derived.by<IconKind>(() => {
    const lower = name.toLowerCase();
    if (lower.endsWith(".bugs.md")) return "bugs";
    if (lower.endsWith(".tasks.md")) return "tasks";
    if (lower.endsWith(".cases.json")) return "cases";
    if (/\.(spec|test)\.(ts|mts|js|mjs|cjs)$|^test_.*\.py$|_test\.py$/i.test(lower)) return "test";
    if (lower.endsWith(".jmx") || lower.endsWith(".jtl")) return "jmeter";
    if (lower.endsWith(".md") || lower.endsWith(".markdown") || lower.endsWith(".mdx")) {
      return "markdown";
    }
    if (lower.endsWith(".html") || lower.endsWith(".htm")) return "html";
    if (/\.(png|jpe?g|gif|webp|svg|bmp|ico)$/.test(lower)) return "image";
    if (/\.(ts|mts|tsx|js|mjs|cjs|jsx|py|go|css|scss)$/.test(lower)) return "code";
    if (/\.(json|ya?ml|toml|xml|ini|cfg|env)$/.test(lower)) return "data";
    if (/\.(csv|tsv|sql)$/.test(lower)) return "table";
    if (/\.(sh|ps1|bat|cmd)$/.test(lower)) return "shell";
    return "file";
  });

  const colorClass = $derived.by(() => {
    switch (kind) {
      case "bugs":
        return "text-danger";
      case "tasks":
      case "image":
        return "text-h2";
      case "cases":
      case "table":
        return "text-h1";
      case "test":
      case "shell":
        return "text-accent";
      case "jmeter":
        return "text-h3";
      case "html":
        return "text-bold";
      case "code":
        return "text-code";
      case "data":
        return "text-italic";
      case "markdown":
        return "text-muted";
      default:
        return "text-subtle";
    }
  });
</script>

<svg
  class="{cls} shrink-0 {colorClass}"
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="1.75"
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
>
  {#if kind === "bugs"}
    <path d="m8 2 1.88 1.88M14.12 3.88 16 2" />
    <path d="M9 7.13v-1a3 3 0 1 1 6 0v1" />
    <path d="M12 20c-3.3 0-6-2.7-6-6v-3a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v3c0 3.3-2.7 6-6 6" />
    <path d="M12 20v-9M6 13H2M22 13h-4" />
  {:else if kind === "tasks"}
    <rect x="3" y="3" width="18" height="18" rx="3" />
    <path d="m8 12 2.8 2.8L16 9.5" />
  {:else if kind === "cases"}
    <rect x="5" y="4" width="14" height="17" rx="2" />
    <path d="M9 2h6v4H9zM9 12l2 2 4-4M9 17h6" />
  {:else if kind === "test"}
    <path d="M10 2v7.31L4.7 18.6A2 2 0 0 0 6.45 21.5h11.1a2 2 0 0 0 1.75-2.9L14 9.31V2" />
    <path d="M8.5 2h7M7 15h10" />
  {:else if kind === "jmeter"}
    <path d="M12 14l4-4" />
    <path d="M3.34 19a10 10 0 1 1 17.32 0" />
  {:else if kind === "html"}
    <circle cx="12" cy="12" r="9" />
    <path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18" />
  {:else if kind === "markdown"}
    <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z" />
    <path d="M14 2v6h6M8 13h8M8 17h5" />
  {:else if kind === "code"}
    <path d="m8 9-4 3 4 3M16 9l4 3-4 3M13.5 5l-3 14" />
  {:else if kind === "data"}
    <path d="M8 3H7a2 2 0 0 0-2 2v5a2 2 0 0 1-2 2 2 2 0 0 1 2 2v5c0 1.1.9 2 2 2h1" />
    <path d="M16 21h1a2 2 0 0 0 2-2v-5c0-1.1.9-2 2-2a2 2 0 0 1-2-2V5a2 2 0 0 0-2-2h-1" />
  {:else if kind === "image"}
    <rect x="3" y="4" width="18" height="16" rx="2" />
    <circle cx="9" cy="9.5" r="1.5" />
    <path d="m21 15-4.5-4.5L7 20" />
  {:else if kind === "table"}
    <rect x="3" y="4" width="18" height="16" rx="2" />
    <path d="M3 10h18M3 15h18M9 4v16" />
  {:else if kind === "shell"}
    <path d="m4 17 6-5-6-5M12 19h8" />
  {:else}
    <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z" />
    <path d="M14 2v6h6" />
  {/if}
</svg>
