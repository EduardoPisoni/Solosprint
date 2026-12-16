import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import { isProjectId, percentDone, summarizeProject } from "./summary";

const project: Schemas["Project"] = {
  id: "6650f0c2a1b2c3d4e5f60718",
  key: "LIFE",
  name: "Life",
  levels: ["Goal", "Project", "Deliverable", "Task"],
  columns: [
    { id: "c1", name: "To do", category: "todo" },
    { id: "c2", name: "Doing", category: "in_progress", wipLimit: 1 },
    { id: "c3", name: "Done", category: "done" },
  ],
  rules: { wipLimits: "warn", parentFollowsChildren: false, estimateBeforeStart: false },
  fields: [],
  version: 1,
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
};

function item(level: number, columnId: string): Schemas["WorkItem"] {
  return {
    id: `${level}${columnId}`,
    projectId: project.id,
    key: "LIFE-1",
    number: 1,
    level,
    title: "x",
    description: "",
    parentId: null,
    ancestors: [],
    columnId,
    sprintId: null,
    rank: "a0",
    estimate: null,
    version: 1,
    createdAt: project.createdAt,
    updatedAt: project.updatedAt,
    completedAt: null,
    fields: {},
  };
}

describe("summarizeProject", () => {
  it("counts items per level and per column, and the done ones", () => {
    const s = summarizeProject(project, [item(0, "c1"), item(3, "c2"), item(3, "c2"), item(3, "c3")]);
    expect(s.total).toBe(4);
    expect(s.done).toBe(1);
    expect(s.levels.map((l) => [l.label, l.count])).toEqual([
      ["Goal", 1],
      ["Project", 0],
      ["Deliverable", 0],
      ["Task", 3],
    ]);
    expect(s.columns.map((c) => [c.name, c.count, c.overLimit])).toEqual([
      ["To do", 1, false],
      ["Doing", 2, true],
      ["Done", 1, false],
    ]);
  });

  it("handles an empty project", () => {
    const s = summarizeProject(project, []);
    expect(s.total).toBe(0);
    expect(percentDone(s)).toBe(0);
  });
});

describe("percentDone", () => {
  it("rounds to a whole percent", () => {
    expect(percentDone({ total: 3, done: 1 })).toBe(33);
  });
});

describe("isProjectId", () => {
  it("accepts 24 hex characters only", () => {
    expect(isProjectId("6650f0c2a1b2c3d4e5f60718")).toBe(true);
    expect(isProjectId("LIFE")).toBe(false);
    expect(isProjectId("6650F0C2A1B2C3D4E5F60718")).toBe(false);
  });
});
