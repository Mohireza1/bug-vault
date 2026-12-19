import { formatTimestamp, type ExtraField } from "./bugs";

export type TaskPriority = "p0" | "p1" | "p2" | "p3";
export const TASK_PRIORITIES: readonly TaskPriority[] = ["p0", "p1", "p2", "p3"];

export interface TaskSubtask {
  id: string;
  done: boolean;
  title: string;
  completed: string | null;
  extras?: ExtraField[];
}

export interface TaskEntry {
  id: string;
  done: boolean;
  title: string;
  priority: TaskPriority;
  due: string | null; // YYYY-MM-DD
  created: string;
  completed: string | null;
  subtasks: TaskSubtask[];
  extras?: ExtraField[];
}

export interface ParsedTaskFile {
  headerLines: string[];
  trailingLines: string[];
  tasks: TaskEntry[];
}

const TOP_TASK_RE = /^-\s+\[([ xX])\]\s+(.*)$/;
const SUB_TASK_RE = /^(?:\t| {2,})-\s+\[([ xX])\]\s+(.*)$/;
const CODE_SPAN_RE = /`[^`]*`/g;
const FIELD_RE = /\[([a-zA-Z_]+)::\s*([^\]]*)\]/g;
const DUE_RE = /^\d{4}-\d{2}-\d{2}$/;

let idCounter = 1;
function nextTaskId(prefix: "task" | "sub"): string {
  return `${prefix}-${idCounter++}`;
}

export function formatDateOnly(date: Date = new Date()): string {
  const pad = (n: number): string => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function normalizePriority(raw: string | undefined): TaskPriority {
  const lower = (raw ?? "").trim().toLowerCase();
  return TASK_PRIORITIES.find((p) => p === lower) ?? "p2";
}

function normalizeDue(raw: string | undefined): string | null {
  const trimmed = (raw ?? "").trim();
  if (!DUE_RE.test(trimmed)) return null;
  const [y, m, d] = trimmed.split("-").map(Number);
  if (!y || !m || !d) return null;
  const dt = new Date(y, m - 1, d);
  if (dt.getFullYear() !== y || dt.getMonth() !== m - 1 || dt.getDate() !== d) return null;
  return trimmed;
}

export function dueState(
  due: string | null,
  done: boolean,
  now: Date = new Date(),
): "overdue" | "today" | "upcoming" | null {
  if (!due) return null;
  if (done) return "upcoming";
  const today = formatDateOnly(now);
  if (due < today) return "overdue";
  if (due === today) return "today";
  return "upcoming";
}

function extractFields(
  raw: string,
  allowedKeys: readonly string[] = ["priority", "due", "created", "completed"],
): {
  title: string;
  fields: Record<string, string>;
  extras: ExtraField[];
} {
  const fields: Record<string, string> = {};
  const extras: ExtraField[] = [];
  const codes: string[] = [];
  const masked = raw.replace(CODE_SPAN_RE, (span) => {
    const idx = codes.length;
    codes.push(span);
    return `@@BV_TASKCODE_${idx}@@`;
  });

  const stripped = masked
    .replace(FIELD_RE, (_all, k: string, v: string) => {
      const keyLower = k.toLowerCase();
      const val = v.trim();
      if (allowedKeys.includes(keyLower)) {
        fields[keyLower] = val;
      } else {
        extras.push({ key: k, value: val });
      }
      return "";
    })
    .replace(/\s{2,}/g, " ")
    .trim();

  const title = stripped.replace(
    /@@BV_TASKCODE_(\d+)@@/g,
    (_m, i: string) => codes[Number(i)] ?? "",
  );
  return { title, fields, extras };
}

export function createTask(
  title: string,
  priority: TaskPriority = "p2",
  due: string | null = null,
  now: Date = new Date(),
): TaskEntry {
  return {
    id: nextTaskId("task"),
    done: false,
    title: title.trim(),
    priority,
    due: due ? normalizeDue(due) : null,
    created: formatTimestamp(now),
    completed: null,
    subtasks: [],
  };
}

export function createSubtask(title: string): TaskSubtask {
  return {
    id: nextTaskId("sub"),
    done: false,
    title: title.trim(),
    completed: null,
  };
}

export function toggleTaskDone(task: TaskEntry, now: Date = new Date()): TaskEntry {
  if (task.done) {
    return { ...task, done: false, completed: null };
  }
  return { ...task, done: true, completed: formatTimestamp(now) };
}

export function toggleSubtaskDone(sub: TaskSubtask, now: Date = new Date()): TaskSubtask {
  if (sub.done) {
    return { ...sub, done: false, completed: null };
  }
  return { ...sub, done: true, completed: formatTimestamp(now) };
}

/**
 * Parse a `*.tasks.md` file into top-level tasks and indented subtasks while
 * preserving header lines, unknown `[key:: value]` fields, and trailing notes.
 */
export function parseTaskFile(raw: string, now: Date = new Date()): ParsedTaskFile {
  const lines = raw.replace(/\r\n/g, "\n").split("\n");
  const headerLines: string[] = [];
  const trailingLines: string[] = [];
  const tasks: TaskEntry[] = [];
  let seenTask = false;
  let inTrailing = false;
  const fallbackTs = formatTimestamp(now);

  for (const line of lines) {
    if (seenTask && !inTrailing && tasks.length > 0) {
      const subMatch = SUB_TASK_RE.exec(line);
      if (subMatch && subMatch[1] !== undefined && subMatch[2] !== undefined) {
        const done = subMatch[1].toLowerCase() === "x";
        const { title, fields, extras } = extractFields(subMatch[2], ["completed"]);
        const sub: TaskSubtask = {
          id: nextTaskId("sub"),
          done,
          title,
          completed: done ? fields.completed || fallbackTs : null,
        };
        if (extras.length > 0) sub.extras = extras;
        tasks[tasks.length - 1]!.subtasks.push(sub);
        continue;
      }
    }

    const match = !inTrailing ? TOP_TASK_RE.exec(line) : null;
    if (!match || match[1] === undefined || match[2] === undefined) {
      if (!seenTask) {
        headerLines.push(line);
      } else {
        inTrailing = true;
        trailingLines.push(line);
      }
      continue;
    }

    seenTask = true;
    const done = match[1].toLowerCase() === "x";
    const { title, fields, extras } = extractFields(match[2]);
    const entry: TaskEntry = {
      id: nextTaskId("task"),
      done,
      title,
      priority: normalizePriority(fields.priority),
      due: normalizeDue(fields.due),
      created: fields.created || fallbackTs,
      completed: done ? fields.completed || fallbackTs : null,
      subtasks: [],
    };
    if (extras.length > 0) entry.extras = extras;
    tasks.push(entry);
  }

  while (headerLines.length > 0 && headerLines[headerLines.length - 1]?.trim() === "") {
    headerLines.pop();
  }
  while (trailingLines.length > 0 && trailingLines[trailingLines.length - 1]?.trim() === "") {
    trailingLines.pop();
  }
  while (trailingLines.length > 0 && trailingLines[0]?.trim() === "") {
    trailingLines.shift();
  }

  return { headerLines, trailingLines, tasks };
}

export function formatTaskBlock(task: TaskEntry): string {
  const box = task.done ? "[x]" : "[ ]";
  const parts = [`- ${box} ${task.title.trim()}`, `[priority:: ${task.priority}]`];
  if (task.due) {
    parts.push(`[due:: ${task.due}]`);
  }
  parts.push(`[created:: ${task.created}]`);
  if (task.done && task.completed) {
    parts.push(`[completed:: ${task.completed}]`);
  }
  for (const extra of task.extras ?? []) {
    parts.push(`[${extra.key}:: ${extra.value}]`);
  }
  const lines = [parts.join(" ")];
  for (const sub of task.subtasks) {
    const sbox = sub.done ? "[x]" : "[ ]";
    const sparts = [`\t- ${sbox} ${sub.title.trim()}`];
    if (sub.done && sub.completed) {
      sparts.push(`[completed:: ${sub.completed}]`);
    }
    for (const extra of sub.extras ?? []) {
      sparts.push(`[${extra.key}:: ${extra.value}]`);
    }
    lines.push(sparts.join(" "));
  }
  return lines.join("\n");
}

export function serializeTaskFile(
  headerLines: readonly string[],
  tasks: readonly TaskEntry[],
  trailingLines: readonly string[] = [],
): string {
  const sections: string[] = [];
  if (headerLines.length > 0) {
    sections.push(headerLines.join("\n"));
  }
  if (tasks.length > 0) {
    sections.push(tasks.map(formatTaskBlock).join("\n"));
  }
  if (trailingLines.length > 0) {
    sections.push(trailingLines.join("\n"));
  }
  return sections.length > 0 ? sections.join("\n\n") + "\n" : "";
}
