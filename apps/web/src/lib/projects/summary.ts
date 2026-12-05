// What a project holds, at a glance: items per level and per column, and
// how many are done. Pure, so the overview only renders it.
import type { Schemas } from "@/lib/api";

type Project = Schemas["Project"];
type WorkItem = Schemas["WorkItem"];

export type ProjectSummary = {
  total: number;
  done: number;
  levels: Array<{ level: number; label: string; count: number }>;
  columns: Array<{ id: string; name: string; category: Schemas["Category"]; count: number; wipLimit?: number; overLimit: boolean }>;
};

export function summarizeProject(project: Project, items: readonly WorkItem[]): ProjectSummary {
  const perLevel = new Map<number, number>();
  const perColumn = new Map<string, number>();
  for (const item of items) {
    perLevel.set(item.level, (perLevel.get(item.level) ?? 0) + 1);
    perColumn.set(item.columnId, (perColumn.get(item.columnId) ?? 0) + 1);
  }

  const columns = project.columns.map((c) => {
    const count = perColumn.get(c.id) ?? 0;
    return {
      id: c.id,
      name: c.name,
      category: c.category,
      count,
      wipLimit: c.wipLimit,
      overLimit: c.wipLimit !== undefined && count > c.wipLimit,
    };
  });

  return {
    total: items.length,
    done: columns.filter((c) => c.category === "done").reduce((sum, c) => sum + c.count, 0),
    levels: project.levels.map((label, level) => ({ level, label, count: perLevel.get(level) ?? 0 })),
    columns,
  };
}

/** Whole percent done, 0 for an empty project. */
export function percentDone({ total, done }: Pick<ProjectSummary, "total" | "done">): number {
  return total === 0 ? 0 : Math.round((done / total) * 100);
}

/** How a column category reads in the UI. */
export const categoryLabel: Record<Schemas["Category"], string> = {
  todo: "To do",
  in_progress: "In progress",
  done: "Done",
};

/** API ids are 24 hex characters; anything else cannot be a project. */
export function isProjectId(value: string): boolean {
  return /^[0-9a-f]{24}$/.test(value);
}
