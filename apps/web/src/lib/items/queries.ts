"use client";

import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@/lib/api";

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
