import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import type { Schemas } from "@/lib/api";
import { historyKeys } from "@/lib/history";
import { itemKeys } from "@/lib/items";
import { workItem } from "@/lib/items/test-data";
import { projectKeys } from "@/lib/projects";
import { reportKeys } from "@/lib/reports";
import { sprintKeys } from "@/lib/sprints";
import { sprint } from "@/lib/sprints/test-data";
import { applyEvent, staleQueryKeys } from "./stale";

const P = "6650f0c2a1b2c3d4e5f60718";

function change(
  kind: Schemas["ChangeEvent"]["entity"]["kind"],
  id: string,
  version: number,
  verb = "updated",
): Schemas["ChangeEvent"] {
  return { type: "change", projectId: P, actionId: "a1", action: `${kind}.${verb}`, entity: { kind, id, version } };
}

function clientWith(items = [workItem({ id: "i1", version: 3 })], sprints = [sprint({ id: "s1", version: 2 })]) {
  const client = new QueryClient();
  client.setQueryData(itemKeys.project(P), items);
  client.setQueryData(sprintKeys.project(P), sprints);
  client.setQueryData(projectKeys.list(), [{ id: P, version: 5 }]);
  client.setQueryData(projectKeys.detail(P), { id: P, version: 5 });
  return client;
}

describe("staleQueryKeys", () => {
  it("marks the item list stale when another tab moved an item past the cached version", () => {
    expect(staleQueryKeys(change("item", "i1", 4), clientWith())).toEqual([itemKeys.project(P)]);
  });

  it("skips the echo of this tab's own write, already read back", () => {
    expect(staleQueryKeys(change("item", "i1", 3), clientWith())).toEqual([]);
    expect(staleQueryKeys(change("item", "i1", 2), clientWith())).toEqual([]);
  });

  it("marks the list stale for an item it does not hold yet", () => {
    expect(staleQueryKeys(change("item", "new", 1, "created"), clientWith())).toEqual([itemKeys.project(P)]);
  });

  it("always counts a delete, whose version is the one held", () => {
    expect(staleQueryKeys(change("item", "i1", 3, "deleted"), clientWith())).toEqual([itemKeys.project(P)]);
  });

  it("maps sprints and projects to their own queries", () => {
    expect(staleQueryKeys(change("sprint", "s1", 3), clientWith())).toEqual([sprintKeys.project(P)]);
    expect(staleQueryKeys(change("sprint", "s1", 2), clientWith())).toEqual([]);
    expect(staleQueryKeys(change("project", P, 6), clientWith())).toEqual([projectKeys.list(), projectKeys.detail(P)]);
    expect(staleQueryKeys(change("project", P, 5), clientWith())).toEqual([]);
  });

  it("still names a query nobody has loaded; invalidating it is a no-op", () => {
    expect(staleQueryKeys(change("item", "i1", 1), new QueryClient())).toEqual([itemKeys.project(P)]);
  });
});

describe("applyEvent", () => {
  it("invalidates only the stale queries on a change", async () => {
    const client = clientWith();
    await applyEvent(change("item", "i1", 4), client);
    expect(client.getQueryState(itemKeys.project(P))?.isInvalidated).toBe(true);
    expect(client.getQueryState(sprintKeys.project(P))?.isInvalidated).toBe(false);
  });

  it("always invalidates the project's history, even for the tab's own write", async () => {
    const client = clientWith();
    client.setQueryData(historyKeys.list(P), { pages: [], pageParams: [] });
    client.setQueryData(historyKeys.list(P, "i1"), { pages: [], pageParams: [] });
    await applyEvent(change("item", "i1", 3), client);
    expect(client.getQueryState(itemKeys.project(P))?.isInvalidated).toBe(false);
    expect(client.getQueryState(historyKeys.list(P))?.isInvalidated).toBe(true);
    expect(client.getQueryState(historyKeys.list(P, "i1"))?.isInvalidated).toBe(true);
  });

  it("always invalidates the project's reports, which follow from its history", async () => {
    const client = clientWith();
    client.setQueryData(reportKeys.burndown(P, "s1", "UTC"), { sprintId: "s1", days: [], ignoredEstimates: [] });
    client.setQueryData(reportKeys.velocity(P, "UTC"), []);
    client.setQueryData(reportKeys.velocity("another", "UTC"), []);
    await applyEvent(change("item", "i1", 3), client);
    expect(client.getQueryState(reportKeys.burndown(P, "s1", "UTC"))?.isInvalidated).toBe(true);
    expect(client.getQueryState(reportKeys.velocity(P, "UTC"))?.isInvalidated).toBe(true);
    expect(client.getQueryState(reportKeys.velocity("another", "UTC"))?.isInvalidated).toBe(false);
  });

  it("invalidates everything on resync", async () => {
    const client = clientWith();
    await applyEvent({ type: "resync" }, client);
    for (const key of [itemKeys.project(P), sprintKeys.project(P), projectKeys.list(), projectKeys.detail(P)]) {
      expect(client.getQueryState(key)?.isInvalidated).toBe(true);
    }
  });
});
