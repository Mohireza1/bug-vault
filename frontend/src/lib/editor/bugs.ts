export type BugSeverity = "critical" | "high" | "medium" | "low";
export type BugPriority = "p0" | "p1" | "p2" | "p3";

export const SEVERITIES: readonly BugSeverity[] = ["critical", "high", "medium", "low"];
export const PRIORITIES: readonly BugPriority[] = ["p0", "p1", "p2", "p3"];

export interface ExtraField {
  key: string;
  value: string;
}

export interface BugEntry {
  id: string;
  done: boolean;
  title: string;
  severity: BugSeverity;
  priority: BugPriority;
  created: string;
  completed: string | null;
  attachments?: string[];
  extras?: ExtraField[];
}

export interface ParsedBugFile {
  headerLines: string[];
  /** Non-task lines appearing after the first task (sections, notes, etc.) preserved verbatim. */
  trailingLines: string[];
  bugs: BugEntry[];
}

const TASK_RE = /^-\s+\[([ xX])\]\s+(.*)$/;
const CODE_SPAN_RE = /`[^`]*`/g;
const FIELD_RE = /\[([a-zA-Z_]+)::\s*([^\]]*)\]/g;

function encodeAttachmentPath(p: string): string {
  return p.replaceAll("%", "%25").replaceAll(",", "%2C").replaceAll("]", "%5D");
}

function decodeAttachmentPath(p: string): string {
  return p.replaceAll("%5D", "]").replaceAll("%2C", ",").replaceAll("%25", "%");
}

/** Format a local Date as `YYYY-MM-DD HH:mm:ss` (second-precision for exact ordering). */
export function formatTimestamp(date: Date = new Date()): string {
  const pad = (n: number): string => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

/**
 * Compare two bug timestamps (`YYYY-MM-DD HH:mm` or `YYYY-MM-DD HH:mm:ss`) chronologically.
 * Returns negative if `a < b`, positive if `a > b`, 0 if equal.
 */
export function compareTimestamps(a: string, b: string): number {
  const norm = (s: string): string => {
    const t = s.trim();
    // Normalize legacy minute-only timestamps (`YYYY-MM-DD HH:mm`, length 16) to `:00` seconds.
    return t.length === 16 ? `${t}:00` : t;
  };
  const na = norm(a);
  const nb = norm(b);
  return na < nb ? -1 : na > nb ? 1 : 0;
}

const TIMESTAMP_RE = /^(\d{4})-(\d{2})-(\d{2})\s+(\d{2}):(\d{2})(?::(\d{2}))?$/;

/**
 * Parse a local bug timestamp (`YYYY-MM-DD HH:mm` or `YYYY-MM-DD HH:mm:ss`)
 * into epoch milliseconds, or return null if empty/invalid.
 */
export function parseTimestampMs(raw: string): number | null {
  const m = TIMESTAMP_RE.exec(raw.trim());
  if (!m) return null;
  const year = Number(m[1]);
  const month = Number(m[2]) - 1;
  const day = Number(m[3]);
  const hour = Number(m[4]);
  const minute = Number(m[5]);
  const second = m[6] ? Number(m[6]) : 0;
  const ms = new Date(year, month, day, hour, minute, second).getTime();
  return Number.isFinite(ms) ? ms : null;
}

function normalizeSeverity(raw: string | undefined): BugSeverity {
  const lower = (raw ?? "").trim().toLowerCase();
  return SEVERITIES.find((s) => s === lower) ?? "medium";
}

function normalizePriority(raw: string | undefined): BugPriority {
  const lower = (raw ?? "").trim().toLowerCase();
  return PRIORITIES.find((p) => p === lower) ?? "p2";
}

let idCounter = 1;
function nextId(): string {
  return `bug-${idCounter++}`;
}

/** Create a new bug entry with enforced defaults and automatic created timestamp. */
export function createBug(
  title: string,
  severity: BugSeverity = "medium",
  priority: BugPriority = "p2",
  now: Date = new Date(),
  attachments?: string[],
): BugEntry {
  const entry: BugEntry = {
    id: nextId(),
    done: false,
    title: title.trim(),
    severity,
    priority,
    created: formatTimestamp(now),
    completed: null,
  };
  if (attachments && attachments.length > 0) {
    entry.attachments = [...attachments];
  }
  return entry;
}

/** Toggle a bug's completion state, enforcing automatic completed timestamp. */
export function toggleBugDone(bug: BugEntry, now: Date = new Date()): BugEntry {
  if (bug.done) {
    return { ...bug, done: false, completed: null };
  }
  return { ...bug, done: true, completed: formatTimestamp(now) };
}

/**
 * Parse an Obsidian-Tasks-compatible `.bugs.md` file without losing unknown
 * `[key:: value]` fields, backtick-quoted metadata, or non-task trailing lines.
 */
export function parseBugFile(raw: string, now: Date = new Date()): ParsedBugFile {
  const lines = raw.replace(/\r\n/g, "\n").split("\n");
  const headerLines: string[] = [];
  const trailingLines: string[] = [];
  const bugs: BugEntry[] = [];
  let seenTask = false;
  const fallbackTs = formatTimestamp(now);

  for (const line of lines) {
    const match = TASK_RE.exec(line.trim());
    if (!match || match[1] === undefined || match[2] === undefined) {
      if (!seenTask) {
        headerLines.push(line);
      } else {
        trailingLines.push(line);
      }
      continue;
    }

    seenTask = true;
    const done = match[1].toLowerCase() === "x";
    const rest = match[2];
    const fields: Record<string, string> = {};
    const parsedAttachments: string[] = [];
    const extras: ExtraField[] = [];

    // Protect inline code spans so literal `[priority:: p0]` inside backticks is never parsed.
    const codes: string[] = [];
    const masked = rest.replace(CODE_SPAN_RE, (span) => {
      const idx = codes.length;
      codes.push(span);
      return `@@BV_BUGCODE_${idx}@@`;
    });

    const stripped = masked
      .replace(FIELD_RE, (_all, k: string, v: string) => {
        const keyLower = k.toLowerCase();
        const trimmedVal = v.trim();
        if (keyLower === "attachments") {
          for (const rawItem of trimmedVal.split(",")) {
            const decoded = decodeAttachmentPath(rawItem.trim());
            if (decoded && !parsedAttachments.includes(decoded)) {
              parsedAttachments.push(decoded);
            }
          }
        } else if (
          keyLower === "severity" ||
          keyLower === "priority" ||
          keyLower === "created" ||
          keyLower === "completed"
        ) {
          fields[keyLower] = trimmedVal;
        } else {
          extras.push({ key: k, value: trimmedVal });
        }
        return "";
      })
      .replace(/\s{2,}/g, " ")
      .trim();

    const title = stripped.replace(
      /@@BV_BUGCODE_(\d+)@@/g,
      (_m, i: string) => codes[Number(i)] ?? "",
    );
    const created = fields.created || fallbackTs;
    const completed = done ? fields.completed || fallbackTs : null;

    const entry: BugEntry = {
      id: nextId(),
      done,
      title,
      severity: normalizeSeverity(fields.severity),
      priority: normalizePriority(fields.priority),
      created,
      completed,
    };
    if (parsedAttachments.length > 0) {
      entry.attachments = parsedAttachments;
    }
    if (extras.length > 0) {
      entry.extras = extras;
    }
    bugs.push(entry);
  }

  // Trim trailing empty lines from header & trailing blocks.
  while (headerLines.length > 0 && headerLines[headerLines.length - 1]?.trim() === "") {
    headerLines.pop();
  }
  while (trailingLines.length > 0 && trailingLines[trailingLines.length - 1]?.trim() === "") {
    trailingLines.pop();
  }
  while (trailingLines.length > 0 && trailingLines[0]?.trim() === "") {
    trailingLines.shift();
  }

  return { headerLines, trailingLines, bugs };
}

/** Serialize a single bug entry to Obsidian-Tasks-compatible markdown. */
export function formatBugLine(bug: BugEntry): string {
  const box = bug.done ? "[x]" : "[ ]";
  const parts = [
    `- ${box} ${bug.title.trim()}`,
    `[severity:: ${bug.severity}]`,
    `[priority:: ${bug.priority}]`,
    `[created:: ${bug.created}]`,
  ];
  if (bug.done && bug.completed) {
    parts.push(`[completed:: ${bug.completed}]`);
  }
  if (bug.attachments && bug.attachments.length > 0) {
    parts.push(`[attachments:: ${bug.attachments.map(encodeAttachmentPath).join(", ")}]`);
  }
  for (const extra of bug.extras ?? []) {
    parts.push(`[${extra.key}:: ${extra.value}]`);
  }
  return parts.join(" ");
}

/** Serialize header, bugs, and preserved trailing lines back into `.bugs.md` content. */
export function serializeBugFile(
  headerLines: readonly string[],
  bugs: readonly BugEntry[],
  trailingLines: readonly string[] = [],
): string {
  const sections: string[] = [];
  if (headerLines.length > 0) {
    sections.push(headerLines.join("\n"));
  }
  if (bugs.length > 0) {
    sections.push(bugs.map(formatBugLine).join("\n"));
  }
  if (trailingLines.length > 0) {
    sections.push(trailingLines.join("\n"));
  }
  return sections.length > 0 ? sections.join("\n\n") + "\n" : "";
}
