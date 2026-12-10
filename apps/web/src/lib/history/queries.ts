"use client";

import { useInfiniteQuery } from "@tanstack/react-query";
import { api, unwrap } from "@/lib/api";

/** Entries per page. */
export const HISTORY_PAGE_SIZE = 30;

export const historyKeys = {
  all: ["history"] as const,
  /** Every history list of a project; live updates invalidate this. */
  project: (projectId: string) => [...historyKeys.all, projectId] as const,
  list: (projectId: string, entityId?: string) => [...historyKeys.project(projectId), entityId ?? "all"] as const,
};

/**
 * The history of a project, or of one entity in it, newest first. More
 * pages load with `fetchNextPage` while `hasNextPage`.
 */
export function useHistory(projectId: string, entityId?: string) {
  return useInfiniteQuery({
    queryKey: historyKeys.list(projectId, entityId),
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET("/projects/{projectId}/history", {
          params: {
            path: { projectId },
            query: { entityId, before: pageParam, limit: HISTORY_PAGE_SIZE },
          },
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.nextBefore ?? undefined,
    select: (data) => data.pages.flatMap((page) => page.entries),
  });
}
