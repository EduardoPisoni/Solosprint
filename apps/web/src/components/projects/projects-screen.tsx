"use client";

import Link from "next/link";
import { useState } from "react";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import type { Schemas } from "@/lib/api";
import { useProjects } from "@/lib/projects";
import { ProjectFormDialog } from "./project-form-dialog";

type Project = Schemas["Project"];

/** Which dialog is open: none, a new project, or the project with this id. */
type Editing = null | { mode: "create" } | { mode: "edit"; id: string };

export function ProjectsScreen() {
  const projects = useProjects();
  const [editing, setEditing] = useState<Editing>(null);

  // Look the project up in the list on each render, so a reload after a
  // version conflict hands the dialog the latest version.
  const editedProject =
    editing?.mode === "edit" ? projects.data?.find((p) => p.id === editing.id) : undefined;
  const close = () => setEditing(null);
  const create = () => setEditing({ mode: "create" });

  return (
    <section className="flex flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-col gap-1">
          <h1 className="font-display text-title text-ink">Projects</h1>
          <p className="text-body text-ink-muted">Each project has its own backlog, board and sprints.</p>
        </div>
        {projects.data && projects.data.length > 0 && (
          <Button variant="primary" onClick={create}>
            New project
          </Button>
        )}
      </header>

      {projects.isPending ? (
        <div className="flex justify-center py-12 text-ink-muted">
          <Spinner label="Loading projects" className="size-6" />
        </div>
      ) : projects.isError ? (
        <ErrorNotice
          error={projects.error}
          action={
            <Button size="sm" onClick={() => projects.refetch()} pending={projects.isFetching}>
              Try again
            </Button>
          }
        />
      ) : projects.data.length === 0 ? (
        <EmptyState
          title="No projects yet"
          description="A project holds a goal and everything it takes to get there. Start with one."
          action={
            <Button variant="primary" onClick={create}>
              Create your first project
            </Button>
          }
        />
      ) : (
        <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {projects.data.map((project) => (
            <li key={project.id}>
              <ProjectCard project={project} onEdit={() => setEditing({ mode: "edit", id: project.id })} />
            </li>
          ))}
        </ul>
      )}

      <ProjectFormDialog
        open={editing?.mode === "create" || (editing?.mode === "edit" && editedProject !== undefined)}
        onClose={close}
        project={editedProject}
      />
    </section>
  );
}

function ProjectCard({ project, onEdit }: { project: Project; onEdit: () => void }) {
  return (
    // The whole card opens the project: the title link stretches over it, and Edit sits above that.
    <article className="relative flex h-full flex-col gap-4 rounded-lg border border-line bg-surface-raised p-5 transition-colors duration-[120ms] hover:border-line-strong">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <span className="w-fit rounded-pill bg-brand-soft px-2 py-0.5 font-mono text-code text-brand-ink">
            {project.key}
          </span>
          <h2 className="truncate font-display text-heading text-ink" title={project.name}>
            <Link href={`/projects/${project.id}`} className="rounded-sm after:absolute after:inset-0 after:content-['']">
              {project.name}
            </Link>
          </h2>
        </div>
        <Button size="sm" variant="ghost" className="relative z-10" onClick={onEdit} aria-label={`Edit ${project.name}`}>
          Edit
        </Button>
      </div>

      <dl className="mt-auto flex flex-col gap-3 text-small">
        <div className="flex flex-col gap-1">
          <dt className="text-ink-muted">Levels</dt>
          <dd className="text-ink">{project.levels.join(" → ")}</dd>
        </div>
        <div className="flex flex-col gap-1">
          <dt className="text-ink-muted">Columns</dt>
          <dd className="text-ink">{project.columns.map((c) => c.name).join(" · ")}</dd>
        </div>
      </dl>
    </article>
  );
}
