"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ifMatch, unwrap, type Schemas } from "@/lib/api";

type Project = Schemas["Project"];

export const projectKeys = {
  all: ["projects"] as const,
  list: () => [...projectKeys.all, "list"] as const,
  detail: (id: string) => [...projectKeys.all, "detail", id] as const,
};

/** Projects ordered by key, as the API returns them. */
export function useProjects() {
  return useQuery({
    queryKey: projectKeys.list(),
    queryFn: async () => (await unwrap(api.GET("/projects"))).projects,
  });
}

/**
 * One project. Opened from the list, it shows the list's copy at once and
 * refreshes in the background.
 */
export function useProject(projectId: string, { enabled = true }: { enabled?: boolean } = {}) {
  const queryClient = useQueryClient();
  return useQuery({
    enabled,
    queryKey: projectKeys.detail(projectId),
    queryFn: () => unwrap(api.GET("/projects/{projectId}", { params: { path: { projectId } } })),
    initialData: () =>
      queryClient.getQueryData<Project[]>(projectKeys.list())?.find((p) => p.id === projectId),
    initialDataUpdatedAt: () => queryClient.getQueryState(projectKeys.list())?.dataUpdatedAt,
  });
}

/** Puts a project the API just returned into the list, keeping key order. */
function storeProject(list: Project[] | undefined, project: Project): Project[] | undefined {
  if (!list) return list;
  const rest = list.filter((p) => p.id !== project.id);
  return [...rest, project].sort((a, b) => a.key.localeCompare(b.key));
}

export function useCreateProject() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: Schemas["CreateProject"]) => unwrap(api.POST("/projects", { body })),
    onSuccess: (project) => {
      queryClient.setQueryData<Project[]>(projectKeys.list(), (list) => storeProject(list, project));
      queryClient.setQueryData(projectKeys.detail(project.id), project);
    },
  });
}

export function useUpdateProject() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ project, body }: { project: Project; body: Schemas["UpdateProject"] }) =>
      unwrap(
        api.PATCH("/projects/{projectId}", {
          params: { path: { projectId: project.id }, header: { "If-Match": ifMatch(project.version) } },
          body,
        }),
      ),
    onSuccess: (project) => {
      queryClient.setQueryData<Project[]>(projectKeys.list(), (list) => storeProject(list, project));
      queryClient.setQueryData(projectKeys.detail(project.id), project);
    },
  });
}
