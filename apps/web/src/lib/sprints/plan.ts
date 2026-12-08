// What a sprint holds and what can go into it, without React.
import type { Schemas } from "@/lib/api";

type Project = Schemas["Project"];
type WorkItem = Schemas["WorkItem"];

/** Ids of the project's done columns. */
export function doneColumnIds(project: Project): ReadonlySet<string> {
  return new Set(project.columns.filter((c) => c.category === "done").map((c) => c.id));
}

export type SprintSummary = {
  items: number;
  done: number;
  /** Sum of estimates; items without one count as 0. */
  points: number;
  pointsDone: number;
  /** Items with no estimate, so the points may understate the work. */
  unestimated: number;
};

/** The items planned into a sprint, in rank order. */
export function itemsInSprint(items: readonly WorkItem[], sprintId: string): WorkItem[] {
  return items.filter((i) => i.sprintId === sprintId);
}

export function summarizeSprint(items: readonly WorkItem[], done: ReadonlySet<string>): SprintSummary {
  const summary: SprintSummary = { items: 0, done: 0, points: 0, pointsDone: 0, unestimated: 0 };
  for (const item of items) {
    const isDone = done.has(item.columnId);
    summary.items++;
    if (isDone) summary.done++;
    if (item.estimate === null) summary.unestimated++;
    summary.points += item.estimate ?? 0;
    if (isDone) summary.pointsDone += item.estimate ?? 0;
  }
  return summary;
}

/** Items that can be planned: in no sprint and not done, in rank order. */
export function plannableItems(items: readonly WorkItem[], done: ReadonlySet<string>): WorkItem[] {
  return items.filter((i) => i.sprintId === null && !done.has(i.columnId));
}

/** Points as the UI shows them: "3 pt", "1.5 pt". */
export function formatPoints(points: number): string {
  return `${Math.round(points * 100) / 100} pt`;
}
