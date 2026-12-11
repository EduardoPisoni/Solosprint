// Report data shaped for charts, without React (ADR-0005). The API sends
// per-day scope and done counts; remaining and the ideal line follow from
// them here.
import type { Schemas } from "@/lib/api";

type Burndown = Schemas["Burndown"];
type SprintVelocity = Schemas["SprintVelocity"];

/** What a report measures: story points, or a count of items. */
export type Unit = "points" | "items";

/** One day of a burndown chart. The values are null for days to come. */
export type BurndownPoint = {
  date: string;
  scope: number | null;
  done: number | null;
  /** Scope minus done. */
  remaining: number | null;
  /**
   * A straight line from the first day's scope to zero on the last day;
   * null when the first day has not come yet.
   */
  ideal: number | null;
};

/** The burndown's days in one unit, with remaining and ideal worked out. */
export function burndownSeries(burndown: Burndown, unit: Unit): BurndownPoint[] {
  const days = burndown.days;
  const scopeOf = (d: (typeof days)[number]) => (unit === "points" ? d.scopePoints : d.scopeItems);
  const doneOf = (d: (typeof days)[number]) => (unit === "points" ? d.donePoints : d.doneItems);
  const start = days.length > 0 ? scopeOf(days[0]) : null;
  const last = days.length - 1;

  return days.map((d, i) => {
    const scope = scopeOf(d) ?? null;
    const done = doneOf(d) ?? null;
    return {
      date: d.date,
      scope,
      done,
      remaining: scope === null || done === null ? null : scope - done,
      ideal: start == null ? null : last === 0 ? start : start * (1 - i / last),
    };
  });
}

/**
 * The unit a burndown opens in: points, unless nothing in the sprint has
 * an estimate yet, when a points chart would be a flat line at zero.
 */
export function preferredUnit(burndown: Burndown): Unit {
  return burndown.days.some((d) => (d.scopePoints ?? 0) > 0) ? "points" : "items";
}

/** Whether the burndown has any day so far; a sprint yet to start has none. */
export function hasStarted(burndown: Burndown): boolean {
  return burndown.days.some((d) => d.scopeItems !== null);
}

/** A sprint's committed and completed amounts in one unit. */
export function velocityOf(sprint: SprintVelocity, unit: Unit): { committed: number; completed: number } {
  return unit === "points"
    ? { committed: sprint.committedPoints, completed: sprint.completedPoints }
    : { committed: sprint.committedItems, completed: sprint.completedItems };
}

/** Sprints the velocity average covers: the latest few, as is customary. */
export const AVERAGE_SPRINTS = 3;

/** The average completed over the last `count` sprints, or null with none. */
export function averageCompleted(sprints: readonly SprintVelocity[], unit: Unit, count = AVERAGE_SPRINTS): number | null {
  const recent = sprints.slice(-count);
  if (recent.length === 0) return null;
  return recent.reduce((sum, s) => sum + velocityOf(s, unit).completed, 0) / recent.length;
}

/** "5 pt" or "3 items"; amounts round to two decimals. */
export function formatAmount(value: number, unit: Unit): string {
  const n = Math.round(value * 100) / 100;
  return unit === "points" ? `${n} pt` : `${n} ${n === 1 ? "item" : "items"}`;
}

/**
 * Round y-axis ticks from zero past `max`: steps of 1, 2 or 5 times a
 * power of ten, at most `target` + 1 of them. Zero still gets a scale.
 */
export function niceTicks(max: number, target = 4): number[] {
  if (!(max > 0)) return [0, 1];
  const rough = max / target;
  const power = 10 ** Math.floor(Math.log10(rough));
  const step = [1, 2, 5, 10].map((m) => m * power).find((s) => s >= rough) ?? 10 * power;
  const ticks: number[] = [];
  for (let v = 0; v < max + step; v += step) ticks.push(Math.round(v * 1e6) / 1e6);
  return ticks;
}

/** Indexes of the x labels to print, so that at most `max` show, evenly. */
export function labelIndexes(count: number, max: number): number[] {
  if (count <= max) return Array.from({ length: count }, (_, i) => i);
  const every = Math.ceil((count - 1) / (max - 1));
  const out: number[] = [];
  for (let i = 0; i < count; i += every) out.push(i);
  // The last day always shows; drop the one before if it would crowd it.
  if (out[out.length - 1] !== count - 1) {
    if (count - 1 - out[out.length - 1] < every / 2) out.pop();
    out.push(count - 1);
  }
  return out;
}
