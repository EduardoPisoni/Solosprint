"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ifMatch, unwrap, type Schemas } from "@/lib/api";

type WorkItem = Schemas["WorkItem"];

export const itemKeys = {
  all: ["items"] as const,
  project: (projectId: string) => [...itemKeys.all, projectId] as const,
};

/** Every item of a project, in rank order. */
export function useProjectItems(projectId: string) {
  return useQuery({
    queryKey: itemKeys.project(projectId),
    queryFn: async () =>
      (await unwrap(api.GET("/projects/{projectId}/items", { params: { path: { projectId } } }))).items,
  });
}

/**
 * After any write the project's items are read again: a move changes the
 * rank, and a new parent rewrites the whole subtree, so patching the cache
 * by hand would have to repeat the API's rules. The returned promise
 * settles once the fresh list is in, so the dialog closes on current data.
 */
function useRefreshItems(projectId: string) {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: itemKeys.project(projectId) });
}

export function useCreateItem(projectId: string) {
  const refresh = useRefreshItems(projectId);
  return useMutation({
    mutationFn: (body: Schemas["CreateItem"]) =>
      unwrap(api.POST("/projects/{projectId}/items", { params: { path: { projectId } }, body })),
    onSuccess: refresh,
  });
}

export function useUpdateItem(projectId: string) {
  const refresh = useRefreshItems(projectId);
  return useMutation({
    mutationFn: ({ item, body }: { item: WorkItem; body: Schemas["UpdateItem"] }) =>
      unwrap(
        api.PATCH("/projects/{projectId}/items/{itemId}", {
          params: { path: { projectId, itemId: item.id }, header: { "If-Match": ifMatch(item.version) } },
          body,
        }),
      ),
    onSuccess: refresh,
  });
}

export function useDeleteItem(projectId: string) {
  const refresh = useRefreshItems(projectId);
  return useMutation({
    mutationFn: ({ item, subtree }: { item: WorkItem; subtree: boolean }) =>
      unwrap(
        api.DELETE("/projects/{projectId}/items/{itemId}", {
          params: {
            path: { projectId, itemId: item.id },
            header: { "If-Match": ifMatch(item.version) },
            query: subtree ? { subtree: true } : {},
          },
        }),
      ),
    onSuccess: refresh,
  });
}

/** Reloads the items, e.g. after a version conflict. */
export function useReloadItems(projectId: string) {
  return useRefreshItems(projectId);
}
