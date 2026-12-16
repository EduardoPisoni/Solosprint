// Work items for unit tests.
import type { Schemas } from "@/lib/api";

export function workItem(overrides: Partial<Schemas["WorkItem"]> & { id: string }): Schemas["WorkItem"] {
  return {
    projectId: "6650f0c2a1b2c3d4e5f60718",
    key: `LIFE-${overrides.id}`,
    number: 1,
    level: 0,
    title: `Item ${overrides.id}`,
    description: "",
    parentId: null,
    ancestors: [],
    columnId: "c1",
    sprintId: null,
    rank: "a0",
    estimate: null,
    version: 1,
    createdAt: "2026-12-01T10:00:00Z",
    updatedAt: "2026-12-01T10:00:00Z",
    completedAt: null,
    fields: {},
    ...overrides,
  };
}
