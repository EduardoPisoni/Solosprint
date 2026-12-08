"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ifMatch, unwrap, type Schemas } from "@/lib/api";
import { itemKeys } from "@/lib/items";

type Sprint = Schemas["Sprint"];
type WorkItem = Schemas["WorkItem"];

export const sprintKeys = {
  all: ["sprints"] as const,
  project: (projectId: string) => [...sprintKeys.all, projectId] as const,
};

/** The project's sprints, ordered by start date. */
export function useSprints(projectId: string) {
  return useQuery({
    queryKey: sprintKeys.project(projectId),
    queryFn: async () =>
      (await unwrap(api.GET("/projects/{projectId}/sprints", { params: { path: { projectId } } }))).sprints,
  });
}

function useRefreshSprints(projectId: string) {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: sprintKeys.project(projectId) });
}

export function useCreateSprint(projectId: string) {
  const refresh = useRefreshSprints(projectId);
  return useMutation({
    mutationFn: (body: Schemas["CreateSprint"]) =>
      unwrap(api.POST("/projects/{projectId}/sprints", { params: { path: { projectId } }, body })),
    onSuccess: refresh,
  });
}

export function useUpdateSprint(projectId: string) {
  const refresh = useRefreshSprints(projectId);
  return useMutation({
    mutationFn: ({ sprint, body }: { sprint: Sprint; body: Schemas["UpdateSprint"] }) =>
      unwrap(
        api.PATCH("/projects/{projectId}/sprints/{sprintId}", {
          params: { path: { projectId, sprintId: sprint.id }, header: { "If-Match": ifMatch(sprint.version) } },
          body,
        }),
      ),
    onSuccess: refresh,
  });
}

/** Deletes a sprint. Its items go back to the backlog, so both lists are read again. */
export function useDeleteSprint(projectId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (sprint: Sprint) =>
      unwrap(
        api.DELETE("/projects/{projectId}/sprints/{sprintId}", {
          params: { path: { projectId, sprintId: sprint.id }, header: { "If-Match": ifMatch(sprint.version) } },
        }),
      ),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: sprintKeys.project(projectId) }),
        queryClient.invalidateQueries({ queryKey: itemKeys.project(projectId) }),
      ]),
  });
}

/**
 * Puts items into a sprint, or back in the backlog with a null sprintId:
 * one PATCH per item, one after the other. The first failure stops the
 * rest; either way the items are read again, so the screen shows what
 * was saved.
 */
export function usePlanItems(projectId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ items, sprintId }: { items: readonly WorkItem[]; sprintId: string | null }) => {
      for (const item of items) {
        if (item.sprintId === sprintId) continue;
        await unwrap(
          api.PATCH("/projects/{projectId}/items/{itemId}", {
            params: { path: { projectId, itemId: item.id }, header: { "If-Match": ifMatch(item.version) } },
            body: { sprintId },
          }),
        );
      }
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: itemKeys.project(projectId) }),
  });
}

/** Reloads the sprints, e.g. after a version conflict. */
export function useReloadSprints(projectId: string) {
  return useRefreshSprints(projectId);
}
