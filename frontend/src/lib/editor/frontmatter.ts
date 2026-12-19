export interface FrontmatterField {
  key: string;
  value: string;
}

export interface ParsedMarkdown {
  hasFrontmatter: boolean;
  /** True when the block contains comments, lists, or nested YAML that must be kept verbatim. */
  rawOnly: boolean;
  rawBlock: string;
  fields: FrontmatterField[];
  body: string;
}

const FM_RE = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/;

/**
 * Split leading YAML frontmatter (`--- ... ---`) into editable key/value rows
 * and the markdown body. Complex YAML (comments, lists, nested keys) is kept
 * verbatim so saving never destroys metadata.
 */
export function parseFrontmatter(raw: string): ParsedMarkdown {
  const match = FM_RE.exec(raw);
  if (!match || match[1] === undefined) {
    return { hasFrontmatter: false, rawOnly: false, rawBlock: "", fields: [], body: raw };
  }

  const inner = match[1];
  const lines = inner.split(/\r?\n/);
  const fields: FrontmatterField[] = [];
  let complex = false;

  for (const line of lines) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    if (trimmed.startsWith("#") || trimmed.startsWith("-") || /^\s+/.test(line)) {
      complex = true;
      continue;
    }
    const colon = line.indexOf(":");
    if (colon <= 0) {
      complex = true;
      continue;
    }
    const key = line.slice(0, colon).trim();
    const value = line.slice(colon + 1).trim();
    if (value === "|" || value === ">" || value === "|-" || value === ">-") {
      complex = true;
    }
    fields.push({ key, value });
  }

  const rawOnly = complex || fields.length === 0;
  return {
    hasFrontmatter: true,
    rawOnly,
    rawBlock: match[0],
    fields: rawOnly ? [] : fields,
    body: raw.slice(match[0].length),
  };
}

/** Recombine frontmatter fields (or verbatim raw block) and markdown body. */
export function serializeFrontmatter(
  hasFrontmatter: boolean,
  fields: readonly FrontmatterField[],
  body: string,
  rawBlock = "",
): string {
  if (!hasFrontmatter) {
    return body;
  }
  if (fields.length === 0) {
    return rawBlock ? rawBlock + body : body;
  }
  const lines = fields.map((f) => (f.value ? `${f.key}: ${f.value}` : `${f.key}:`));
  const normalizedBody = body.replace(/^\r?\n/, "");
  return `---\n${lines.join("\n")}\n---\n\n${normalizedBody}`;
}
