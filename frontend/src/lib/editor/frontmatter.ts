export interface FrontmatterField {
  key: string;
  value: string;
}

export interface ParsedMarkdown {
  hasFrontmatter: boolean;
  fields: FrontmatterField[];
  body: string;
}

const FM_RE = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/;

/**
 * Split leading YAML frontmatter (`--- ... ---`) into editable key/value rows
 * and the markdown body so the rich editor never mangles metadata.
 */
export function parseFrontmatter(raw: string): ParsedMarkdown {
  const match = FM_RE.exec(raw);
  if (!match || match[1] === undefined) {
    return { hasFrontmatter: false, fields: [], body: raw };
  }

  const fields: FrontmatterField[] = [];
  for (const line of match[1].split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) continue;
    const colon = line.indexOf(":");
    if (colon <= 0) continue;
    const key = line.slice(0, colon).trim();
    const value = line.slice(colon + 1).trim();
    fields.push({ key, value });
  }

  return {
    hasFrontmatter: fields.length > 0,
    fields,
    body: raw.slice(match[0].length),
  };
}

/** Recombine frontmatter fields and markdown body for saving to disk. */
export function serializeFrontmatter(
  hasFrontmatter: boolean,
  fields: readonly FrontmatterField[],
  body: string,
): string {
  if (!hasFrontmatter || fields.length === 0) {
    return body;
  }
  const lines = fields.map((f) => (f.value ? `${f.key}: ${f.value}` : `${f.key}:`));
  const normalizedBody = body.replace(/^\r?\n/, "");
  return `---\n${lines.join("\n")}\n---\n\n${normalizedBody}`;
}
