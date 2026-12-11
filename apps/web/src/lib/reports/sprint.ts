// Which sprint the burndown shows, without React.
import type { Schemas } from "@/lib/api";
import { sprintStatus } from "@/lib/sprints";

type Sprint = Schemas["Sprint"];

/**
 * The sprint the burndown opens on: the one asked for if it exists, else
 * the active one, else the latest finished one, else the next planned
 * one. Unlike the board, a finished sprint comes before a planned one: it
 * has a burndown to show.
 */
export function reportSprint(sprints: readonly Sprint[], today: string, wanted?: string | null): Sprint | undefined {
  const byStatus = (status: ReturnType<typeof sprintStatus>) => sprints.filter((s) => sprintStatus(s, today) === status);
  return (
    sprints.find((s) => s.id === wanted) ??
    byStatus("active")[0] ??
    byStatus("finished").sort((a, b) => (a.startDate > b.startDate ? -1 : 1))[0] ??
    byStatus("planned").sort((a, b) => (a.startDate < b.startDate ? -1 : 1))[0]
  );
}
