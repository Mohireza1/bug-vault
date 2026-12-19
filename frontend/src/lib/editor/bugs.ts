export type BugSeverity = "critical" | "high" | "medium" | "low";
export type BugPriority = "p0" | "p1" | "p2" | "p3";

export const SEVERITIES: readonly BugSeverity[] = ["critical", "high", "medium", "low"];
export const PRIORITIES: readonly BugPriority[] = ["p0", "p1", "p2", "p3"];

export interface BugEntry {
  id: string;
  done: boolean;
  title: string;
  severity: BugSeverity;
  priority: BugPriority;
  created: string;
  completed: string | null;
}

export interface ParsedBugFile {
  headerLines: string[];
  bugs: BugEntry[];
}

const TASK_RE = /^-\s+\[([ xX])\]\s+(.*)$/;
const FIELD_RE = /\[([a-zA-Z_]+)::\s*([^\]]*)\]/g;

/** Format a local Date as `YYYY-MM-DD HH:mm`. */
export function formatTimestamp(date: Date = new Date()): string {
  const pad = (n: number): string => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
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
): BugEntry {
  return {
    id: nextId(),
    done: false,
    title: title.trim(),
    severity,
    priority,
    created: formatTimestamp(now),
    completed: null,
  };
}

/** Toggle a bug's completion state, enforcing automatic completed timestamp. */
export function toggleBugDone(bug: BugEntry, now: Date = new Date()): BugEntry {
  if (bug.done) {
    return { ...bug, done: false, completed: null };
  }
  return { ...bug, done: true, completed: formatTimestamp(now) };
}

/**
 * Parse an Obsidian-Tasks-compatible `.bugs.md` file.
 * Any missing severity, priority, or created field is enforced with defaults.
 */
export function parseBugFile(raw: string, now: Date = new Date()): ParsedBugFile {
  const lines = raw.replace(/\r\n/g, "\n").split("\n");
  const headerLines: string[] = [];
  const bugs: BugEntry[] = [];
  let seenTask = false;
  const fallbackTs = formatTimestamp(now);

  for (const line of lines) {
    const match = TASK_RE.exec(line.trim());
    if (!match || match[1] === undefined || match[2] === undefined) {
      if (!seenTask) {
        headerLines.push(line);
      }
      continue;
    }

    seenTask = true;
    const done = match[1].toLowerCase() === "x";
    const rest = match[2];
    const fields: Record<string, string> = {};

    const title = rest
      .replace(FIELD_RE, (_all, k: string, v: string) => {
        fields[k.toLowerCase()] = v.trim();
        return "";
      })
      .replace(/\s{2,}/g, " ")
      .trim();

    const created = fields.created || fallbackTs;
    const completed = done ? fields.completed || fallbackTs : null;

    bugs.push({
      id: nextId(),
      done,
      title,
      severity: normalizeSeverity(fields.severity),
      priority: normalizePriority(fields.priority),
      created,
      completed,
    });
  }

  // Trim trailing empty lines from header.
  while (headerLines.length > 0 && headerLines[headerLines.length - 1]?.trim() === "") {
    headerLines.pop();
  }

  return { headerLines, bugs };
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
  return parts.join(" ");
}

/** Serialize header and bugs back into `.bugs.md` content. */
export function serializeBugFile(
  headerLines: readonly string[],
  bugs: readonly BugEntry[],
): string {
  const sections: string[] = [];
  if (headerLines.length > 0) {
    sections.push(headerLines.join("\n"));
  }
  if (bugs.length > 0) {
    sections.push(bugs.map(formatBugLine).join("\n"));
  }
  return sections.length > 0 ? sections.join("\n\n") + "\n" : "";
}
