"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ifMatch, unwrap, type Schemas } from "@/lib/api";
import { applyMove } from "./dnd";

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

/**
 * Moves an item (new parent, new place among siblings, or both). The list
 * shows the move at once; the fresh read afterwards brings the real ranks
 * and versions, and puts the item back if the API refused the move.
 */
export function useMoveItem(projectId: string) {
  const queryClient = useQueryClient();
  const key = itemKeys.project(projectId);
  return useMutation({
    mutationFn: ({ item, body }: { item: WorkItem; body: Schemas["UpdateItem"] }) =>
      unwrap(
        api.PATCH("/projects/{projectId}/items/{itemId}", {
          params: { path: { projectId, itemId: item.id }, header: { "If-Match": ifMatch(item.version) } },
          body,
        }),
      ),
    onMutate: async ({ item, body }) => {
      // A read in flight would land after this and undo the move on screen.
      await queryClient.cancelQueries({ queryKey: key });
      queryClient.setQueryData<WorkItem[]>(key, (items) => items && applyMove(items, item.id, body));
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: key }),
  });
}

/** Reloads the items, e.g. after a version conflict. */
export function useReloadItems(projectId: string) {
  return useRefreshItems(projectId);
}
