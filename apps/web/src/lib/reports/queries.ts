"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@/lib/api";

/** Finished sprints the velocity chart shows. */
export const VELOCITY_SPRINTS = 6;

export const reportKeys = {
  all: ["reports"] as const,
  /** Every report of a project; live updates invalidate this. */
  project: (projectId: string) => [...reportKeys.all, projectId] as const,
  burndown: (projectId: string, sprintId: string, tz: string) =>
    [...reportKeys.project(projectId), "burndown", sprintId, tz] as const,
  velocity: (projectId: string, tz: string) => [...reportKeys.project(projectId), "velocity", tz] as const,
};

/**
 * A sprint's burndown, with days ending at midnight in `tz`. Waits for
 * `tz`, which is only known in the browser. Switching sprints keeps the
 * last chart on screen until the next one arrives.
 */
export function useBurndown(projectId: string, sprintId: string | undefined, tz: string | null) {
  return useQuery({
    queryKey: reportKeys.burndown(projectId, sprintId ?? "", tz ?? ""),
    queryFn: () =>
      unwrap(
        api.GET("/projects/{projectId}/sprints/{sprintId}/burndown", {
          params: { path: { projectId, sprintId: sprintId! }, query: { tz: tz! } },
        }),
      ),
    enabled: sprintId !== undefined && tz !== null,
    placeholderData: keepPreviousData,
  });
}

/** The last finished sprints' velocity, oldest first. */
export function useVelocity(projectId: string, tz: string | null) {
  return useQuery({
    queryKey: reportKeys.velocity(projectId, tz ?? ""),
    queryFn: async () =>
      (
        await unwrap(
          api.GET("/projects/{projectId}/velocity", {
            params: { path: { projectId }, query: { tz: tz!, limit: VELOCITY_SPRINTS } },
          }),
        )
      ).sprints,
    enabled: tz !== null,
  });
}
