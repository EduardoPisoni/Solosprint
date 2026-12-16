import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import { workItem } from "@/lib/items/test-data";
import { sprint } from "@/lib/sprints/test-data";
import {
  adjacentColumn,
  defaultSprint,
  dragOver,
  dropBody,
  itemsOutsideSprint,
  keyboardColumn,
  laneOf,
  lanesOf,
  moveCard,
  ruleBlock,
  wip,
} from "./board";

const project: Schemas["Project"] = {
  id: "p",
  key: "LIFE",
  name: "Goals",
  levels: ["Goal", "Project", "Deliverable", "Task"],
  columns: [
    { id: "todo", name: "To do", category: "todo" },
    { id: "doing", name: "Doing", category: "in_progress", wipLimit: 2 },
    { id: "done", name: "Done", category: "done" },
  ],
  rules: { wipLimits: "warn", parentFollowsChildren: false, estimateBeforeStart: false },
  fields: [],
  version: 1,
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
};

// In rank order: a, b, c in To do; d in Doing; Done empty.
const items = [
  workItem({ id: "a", columnId: "todo" }),
  workItem({ id: "d", columnId: "doing" }),
  workItem({ id: "b", columnId: "todo" }),
  workItem({ id: "c", columnId: "todo" }),
  workItem({ id: "z", columnId: "gone" }),
];
const lanes = lanesOf(project, items);

describe("lanesOf", () => {
  it("groups cards by column, keeping rank order", () => {
    expect(lanes).toEqual({ todo: ["a", "b", "c"], doing: ["d"], done: [] });
    expect(laneOf(lanes, "d")).toBe("doing");
    expect(laneOf(lanes, "done")).toBe("done");
  });
});

describe("dragOver and dropBody", () => {
  it("reorders within a column", () => {
    const after = dragOver(lanes, "c", "a");
    expect(after.todo).toEqual(["c", "a", "b"]);
    expect(dropBody(lanes, after, "c")).toEqual({ position: { beforeId: "a" } });
  });

  it("moves to another column between two cards", () => {
    const after = moveCard(lanes, "a", "doing", 1);
    expect(after).toEqual({ todo: ["b", "c"], doing: ["d", "a"], done: [] });
    expect(dropBody(lanes, after, "a")).toEqual({ columnId: "doing", position: { afterId: "d" } });
  });

  it("sends only the column for an empty one", () => {
    const after = dragOver(lanes, "b", "done");
    expect(after.done).toEqual(["b"]);
    expect(dropBody(lanes, after, "b")).toEqual({ columnId: "done" });
  });

  it("sends nothing when the card is back where it was", () => {
    expect(dropBody(lanes, dragOver(lanes, "b", "b"), "b")).toBeNull();
    const away = dragOver(lanes, "b", "doing");
    // Dragged out and back over c: it lands before c, where it started.
    expect(dropBody(lanes, dragOver(away, "b", "c"), "b")).toBeNull();
  });
});

describe("helpers", () => {
  it("finds the neighbouring column", () => {
    expect(adjacentColumn(project, "doing", 1)?.id).toBe("done");
    expect(adjacentColumn(project, "todo", -1)).toBeUndefined();
  });

  it("steps a keyboard drag to the next column, never its own", () => {
    const order = ["todo", "doing", "done"];
    expect(keyboardColumn(lanes, order, "d", -1)).toBe("todo");
    expect(keyboardColumn(lanes, order, "d", 1)).toBe("done");
    expect(keyboardColumn(lanes, order, "a", -1)).toBeUndefined();
  });

  it("flags a column over its WIP limit", () => {
    expect(wip(3, 2)).toEqual({ label: "3 / 2", over: true });
    expect(wip(2, 2)).toEqual({ label: "2 / 2", over: false });
    expect(wip(4)).toEqual({ label: "4", over: false });
  });

  it("opens on the asked sprint, else the active, planned or last finished one", () => {
    const old = sprint({ id: "old", startDate: "2026-11-23", endDate: "2026-11-29" });
    const last = sprint({ id: "last", startDate: "2026-11-30", endDate: "2026-12-06" });
    const now = sprint({ id: "now", startDate: "2026-12-07", endDate: "2026-12-13" });
    const soon = sprint({ id: "soon", startDate: "2026-12-14", endDate: "2026-12-20" });
    const later = sprint({ id: "later", startDate: "2026-12-21", endDate: "2026-12-27" });
    const today = "2026-12-08";
    expect(defaultSprint([old, last, now, soon], today, "old")?.id).toBe("old");
    expect(defaultSprint([old, last, now, soon], today, "missing")?.id).toBe("now");
    expect(defaultSprint([old, later, soon], today)?.id).toBe("soon");
    expect(defaultSprint([old, last], today)?.id).toBe("last");
    expect(defaultSprint([], today)).toBeUndefined();
  });
});

describe("itemsOutsideSprint", () => {
  it("counts per column the items the sprint's board does not show", () => {
    const all = [
      workItem({ id: "1", columnId: "doing", sprintId: "s1" }),
      workItem({ id: "2", columnId: "doing", sprintId: "s2" }),
      workItem({ id: "3", columnId: "doing", sprintId: null }),
      workItem({ id: "4", columnId: "todo", sprintId: null }),
    ];
    expect(itemsOutsideSprint(all, "s1")).toEqual({ doing: 2, todo: 1 });
  });
});

describe("ruleBlock", () => {
  const blocking = { ...project, rules: { wipLimits: "block" as const, parentFollowsChildren: false, estimateBeforeStart: true } };
  const card = workItem({ id: "a", columnId: "todo", estimate: 1 });

  it("refuses a full column only when the project blocks", () => {
    expect(ruleBlock(blocking, card, "doing", 2)).toEqual({ rule: "wipLimits", column: project.columns[1] });
    expect(ruleBlock(blocking, card, "doing", 1)).toBeNull();
    expect(ruleBlock(project, card, "doing", 5)).toBeNull();
  });

  it("never refuses a move within the card's own column", () => {
    expect(ruleBlock(blocking, workItem({ id: "d", columnId: "doing" }), "doing", 2)).toBeNull();
  });

  it("asks for an estimate before an in-progress or done column", () => {
    const unestimated = workItem({ id: "b", columnId: "todo" });
    expect(ruleBlock(blocking, unestimated, "done", 0)).toEqual({ rule: "estimateBeforeStart", column: project.columns[2] });
    expect(ruleBlock(blocking, workItem({ id: "c", columnId: "done" }), "todo", 0)).toBeNull();
    expect(ruleBlock(project, unestimated, "done", 0)).toBeNull();
  });
});
