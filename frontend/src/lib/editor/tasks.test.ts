import { describe, expect, it } from "vitest";
import {
  createSubtask,
  createTask,
  dueState,
  parseTaskFile,
  serializeTaskFile,
  toggleSubtaskDone,
  toggleTaskDone,
} from "./tasks";

describe("tasks markdown parser/serializer", () => {
  const now = new Date(2026, 11, 19, 17, 0);

  it("parses tasks, subtasks, due dates, priorities, code spans, and extras losslessly", () => {
    const raw = [
      "# Sprint Tasks",
      "",
      "- [ ] Review `auth.spec.ts` [priority:: p1] [due:: 2026-12-22] [created:: 2026-12-19 10:00] [owner:: ali]",
      "\t- [x] Check login [completed:: 2026-12-19 11:30]",
      "\t- [ ] Check logout",
      "- [x] Update README [priority:: p3] [created:: 2026-12-18 09:00] [completed:: 2026-12-19 12:00]",
      "",
      "## Notes",
      "Keep release notes short.",
      "",
    ].join("\n");

    const parsed = parseTaskFile(raw, now);
    expect(parsed.headerLines).toEqual(["# Sprint Tasks"]);
    expect(parsed.trailingLines).toEqual(["## Notes", "Keep release notes short."]);
    expect(parsed.tasks).toHaveLength(2);
    expect(parsed.tasks[0]!.priority).toBe("p1");
    expect(parsed.tasks[0]!.due).toBe("2026-12-22");
    expect(parsed.tasks[0]!.extras).toEqual([{ key: "owner", value: "ali" }]);
    expect(parsed.tasks[0]!.subtasks).toHaveLength(2);
    expect(parsed.tasks[0]!.subtasks[0]!.done).toBe(true);
    expect(parsed.tasks[0]!.subtasks[1]!.done).toBe(false);

    expect(serializeTaskFile(parsed.headerLines, parsed.tasks, parsed.trailingLines)).toBe(raw);
  });

  it("creates and toggles tasks/subtasks with automatic timestamps", () => {
    let task = createTask("Run smoke tests", "p0", "2026-12-19", now);
    expect(task.created).toBe("2026-12-19 17:00:00");
    expect(task.completed).toBeNull();
    expect(dueState(task.due, task.done, now)).toBe("today");
    expect(dueState("2026-12-18", false, now)).toBe("overdue");

    task = toggleTaskDone(task, now);
    expect(task.done).toBe(true);
    expect(task.completed).toBe("2026-12-19 17:00:00");

    let sub = createSubtask("Verify dashboard");
    sub = toggleSubtaskDone(sub, now);
    expect(sub.done).toBe(true);
    expect(sub.completed).toBe("2026-12-19 17:00:00");
  });

  it("protects inline code spans containing [priority:: p0] syntax", () => {
    const raw =
      "- [ ] Fix `[priority:: p0]` parsing [priority:: p2] [created:: 2026-12-19 10:00]\n";
    const parsed = parseTaskFile(raw, now);
    expect(parsed.tasks[0]!.title).toBe("Fix `[priority:: p0]` parsing");
    expect(parsed.tasks[0]!.priority).toBe("p2");
  });

  it("keeps indented checklists inside trailing notes and preserves subtask extras", () => {
    const raw = [
      "- [ ] Parent [priority:: p2] [created:: 2026-12-19 10:00]",
      "\t- [ ] Sub [priority:: p0] [due:: 2026-12-20]",
      "",
      "## Notes",
      "\t- [ ] Do not steal this note",
      "",
    ].join("\n");
    const parsed = parseTaskFile(raw, now);
    expect(parsed.tasks).toHaveLength(1);
    expect(parsed.tasks[0]!.subtasks).toHaveLength(1);
    expect(parsed.tasks[0]!.subtasks[0]!.extras).toEqual([
      { key: "priority", value: "p0" },
      { key: "due", value: "2026-12-20" },
    ]);
    expect(parsed.trailingLines).toEqual(["## Notes", "\t- [ ] Do not steal this note"]);
  });

  it("rejects impossible calendar due dates", () => {
    const raw = "- [ ] Bad date [due:: 2026-02-30] [created:: 2026-12-19 10:00]\n";
    const parsed = parseTaskFile(raw, now);
    expect(parsed.tasks[0]!.due).toBeNull();
  });
});
