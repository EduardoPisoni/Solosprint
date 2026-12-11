import type { QueryClient, QueryKey } from "@tanstack/react-query";
import type { Schemas } from "@/lib/api";
import { historyKeys } from "@/lib/history";
import { itemKeys } from "@/lib/items";
import { projectKeys } from "@/lib/projects";
import { reportKeys } from "@/lib/reports";
import { sprintKeys } from "@/lib/sprints";

type ChangeEvent = Schemas["ChangeEvent"];
type Versioned = { id: string; version: number };

/**
 * The queries a change makes stale (ADR-0004). A query is left alone when
 * it already holds the entity at the event's version or a newer one: that
 * is the echo of this tab's own write, which it has already read back.
 * A delete always counts, since a cached copy at the last version is
 * exactly what must go.
 */
export function staleQueryKeys(event: ChangeEvent, client: QueryClient): QueryKey[] {
  const { entity, projectId } = event;
  const deleted = event.action.endsWith(".deleted");
  const upToDate = (cached: Versioned | undefined) =>
    !deleted && cached !== undefined && cached.version >= entity.version;
  const inList = (key: QueryKey) => client.getQueryData<Versioned[]>(key)?.find((x) => x.id === entity.id);

  switch (entity.kind) {
    case "project": {
      const keys: QueryKey[] = [];
      if (!upToDate(inList(projectKeys.list()))) keys.push(projectKeys.list());
      const detail = projectKeys.detail(entity.id);
      if (!upToDate(client.getQueryData<Versioned>(detail))) keys.push(detail);
      return keys;
    }
    case "item": {
      const key = itemKeys.project(projectId);
      return upToDate(inList(key)) ? [] : [key];
    }
    case "sprint": {
      const key = sprintKeys.project(projectId);
      return upToDate(inList(key)) ? [] : [key];
    }
    default:
      // A kind this build does not know: read everything again.
      return [[]];
  }
}

/**
 * Marks what an event makes stale; queries on screen are read again. Every
 * change also adds to the project's history, the tab's own writes
 * included, so its history lists are always stale, and so are its reports,
 * which are computed from that history (ADR-0005).
 */
export function applyEvent(event: Schemas["Event"], client: QueryClient): Promise<void> {
  if (event.type === "resync") return client.invalidateQueries();
  const keys = [
    ...staleQueryKeys(event, client),
    historyKeys.project(event.projectId),
    reportKeys.project(event.projectId),
  ];
  return Promise.all(keys.map((queryKey) => client.invalidateQueries({ queryKey }))).then(() => undefined);
}
