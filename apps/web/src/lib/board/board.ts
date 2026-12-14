// The sprint board without React: cards grouped by column in rank order,
// moves between columns while a card is dragged, and the PATCH a drop
// sends. Each column's list is the project's single rank order, filtered,
// so a card's neighbours in its column are what the API's position takes.
import type { Schemas } from "@/lib/api";
import type { SprintStatus } from "@/lib/sprints";
import { sprintStatus } from "@/lib/sprints";

type Project = Schemas["Project"];
type Sprint = Schemas["Sprint"];
type WorkItem = Schemas["WorkItem"];

/** Card ids per column id, in board order. */
export type Lanes = Record<string, string[]>;

/** The items in each column of the project, in rank order. Items in an unknown column are left out. */
export function lanesOf(project: Project, items: readonly WorkItem[]): Lanes {
  const lanes: Lanes = Object.fromEntries(project.columns.map((c) => [c.id, [] as string[]]));
  for (const item of items) lanes[item.columnId]?.push(item.id);
  return lanes;
}

/** The column holding a card, or a column id itself (a drop on an empty column). */
export function laneOf(lanes: Lanes, id: string): string | undefined {
  if (id in lanes) return id;
  return Object.keys(lanes).find((column) => lanes[column].includes(id));
}

/**
 * The lanes with `cardId` moved to `toColumn` at `index` (clamped). Used
 * while dragging, so a card shows in the column it is over.
 */
export function moveCard(lanes: Lanes, cardId: string, toColumn: string, index: number): Lanes {
  const from = laneOf(lanes, cardId);
  if (!from || !(toColumn in lanes)) return lanes;
  const next: Lanes = { ...lanes, [from]: lanes[from].filter((id) => id !== cardId) };
  const target = [...next[toColumn]];
  target.splice(Math.max(0, Math.min(index, target.length)), 0, cardId);
  next[toColumn] = target;
  return next;
}

/**
 * Where a card dragged over `overId` goes: over a card, that card's place
 * (after it when moving down within a column); over a column, its end.
 */
export function dragOver(lanes: Lanes, activeId: string, overId: string): Lanes {
  const from = laneOf(lanes, activeId);
  const to = laneOf(lanes, overId);
  if (!from || !to) return lanes;
  if (overId === to) return from === to ? lanes : moveCard(lanes, activeId, to, lanes[to].length);
  return moveCard(lanes, activeId, to, lanes[to].indexOf(overId));
}

/**
 * The PATCH body for a card that ended in `after` (the lanes once
 * dropped), compared with `before`: the column when it changed, and the
 * card's new neighbours when its place changed. Null when it is where it
 * was. A card alone in a column sends the column only and keeps its rank.
 */
export function dropBody(before: Lanes, after: Lanes, cardId: string): Schemas["UpdateItem"] | null {
  const from = laneOf(before, cardId);
  const to = laneOf(after, cardId);
  if (!from || !to) return null;
  const neighbours = (lanes: Lanes, column: string) => {
    const list = lanes[column];
    const at = list.indexOf(cardId);
    return { afterId: list[at - 1], beforeId: list[at + 1] };
  };
  const was = neighbours(before, from);
  const is = neighbours(after, to);
  if (from === to && was.afterId === is.afterId && was.beforeId === is.beforeId) return null;

  const body: Schemas["UpdateItem"] = {};
  if (from !== to) body.columnId = to;
  if (is.afterId || is.beforeId) {
    body.position = { ...(is.afterId && { afterId: is.afterId }), ...(is.beforeId && { beforeId: is.beforeId }) };
  }
  return body;
}

/** The column left or right of the card's, for moving it without a drag. */
export function adjacentColumn(project: Project, columnId: string, step: -1 | 1): Schemas["Column"] | undefined {
  const at = project.columns.findIndex((c) => c.id === columnId);
  return at < 0 ? undefined : project.columns[at + step];
}

/** "3 / 5" and whether the column is over its WIP limit. */
export function wip(count: number, limit?: number): { label: string; over: boolean } {
  return limit === undefined ? { label: String(count), over: false } : { label: `${count} / ${limit}`, over: count > limit };
}

/**
 * The sprint the board opens on: the one asked for if it exists, else the
 * active one, else the next planned one, else the latest finished one.
 */
export function defaultSprint(sprints: readonly Sprint[], today: string, wanted?: string | null): Sprint | undefined {
  const byStatus = (status: SprintStatus) => sprints.filter((s) => sprintStatus(s, today) === status);
  return (
    sprints.find((s) => s.id === wanted) ??
    byStatus("active")[0] ??
    byStatus("planned").sort((a, b) => (a.startDate < b.startDate ? -1 : 1))[0] ??
    byStatus("finished").sort((a, b) => (a.startDate > b.startDate ? -1 : 1))[0]
  );
}

/**
 * The column a card picked up by keyboard goes to with ← or →: the next
 * one in board order, or none at either end. The card's own column never
 * counts, which a nearest-rect search can get wrong.
 */
export function keyboardColumn(lanes: Lanes, columnOrder: readonly string[], cardId: string, step: -1 | 1): string | undefined {
  const from = laneOf(lanes, cardId);
  const at = from === undefined ? -1 : columnOrder.indexOf(from);
  return at < 0 ? undefined : columnOrder[at + step];
}

/**
 * Items per column that the sprint's board does not show: the rest of the
 * project. A WIP limit counts every item of the project in the column, at
 * every level, in a sprint or not (ADR-0005), so a lane adds these to its
 * own cards.
 */
export function itemsOutsideSprint(items: readonly WorkItem[], sprintId: string): Record<string, number> {
  const counts: Record<string, number> = {};
  for (const item of items) {
    if (item.sprintId !== sprintId) counts[item.columnId] = (counts[item.columnId] ?? 0) + 1;
  }
  return counts;
}

/** Why the project's rules refuse a move, before it is sent. */
export type RuleBlock =
  | { rule: "wipLimits"; column: Schemas["Column"] }
  | { rule: "estimateBeforeStart"; column: Schemas["Column"] };

/**
 * What the rules say of moving `item` into `columnId`, which holds `count`
 * items of the project without it. The API checks the same, and stays the
 * authority: this only spares a request bound to fail. Null when the move
 * can go.
 */
export function ruleBlock(project: Project, item: WorkItem, columnId: string, count: number): RuleBlock | null {
  const column = project.columns.find((c) => c.id === columnId);
  if (!column || columnId === item.columnId) return null;
  if (project.rules.wipLimits === "block" && column.wipLimit !== undefined && count >= column.wipLimit) {
    return { rule: "wipLimits", column };
  }
  if (project.rules.estimateBeforeStart && item.estimate === null && column.category !== "todo") {
    return { rule: "estimateBeforeStart", column };
  }
  return null;
}
