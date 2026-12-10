"use client";

import { useCurrentProject } from "@/components/projects/project-shell";
import type { Schemas } from "@/lib/api";
import { useProjectItems } from "@/lib/items";
import { useSprints } from "@/lib/sprints";
import { HistoryList } from "./history-list";

/** Everything that happened in a project, newest first. */
export function ProjectActivity() {
  const project = useCurrentProject();
  return project && <Activity project={project} />;
}

function Activity({ project }: { project: Schemas["Project"] }) {
  // Names of items and sprints; rows read fine without them while they load.
  const items = useProjectItems(project.id);
  const sprints = useSprints(project.id);

  return (
    <section aria-labelledby="activity" className="flex flex-col gap-3">
      <h2 id="activity" className="font-display text-heading text-ink">
        Activity
      </h2>
      <HistoryList
        context={{ project, items: items.data ?? [], sprints: sprints.data ?? [] }}
        emptyTitle="No activity yet"
        emptyDescription="Changes to the project, its items and its sprints show up here."
      />
    </section>
  );
}
