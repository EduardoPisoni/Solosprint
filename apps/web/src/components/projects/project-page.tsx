"use client";

import Link from "next/link";
import { use, useState } from "react";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import { useProjectItems } from "@/lib/items/queries";
import { isProjectId, percentDone, summarizeProject, useProject } from "@/lib/projects";
import { cx } from "@/lib/cx";
import { ProjectFormDialog } from "./project-form-dialog";

type Project = Schemas["Project"];

/** A project's home: what it is, and what it holds. */
export function ProjectPage({ params }: { params: Promise<{ projectId: string }> }) {
  const { projectId } = use(params);
  // A malformed id would only earn a 400; it is a project that does not exist.
  return isProjectId(projectId) ? <ProjectView projectId={projectId} /> : <ProjectNotFound />;
}

function ProjectView({ projectId }: { projectId: string }) {
  const project = useProject(projectId);
  const [editing, setEditing] = useState(false);

  if (project.isPending) {
    return (
      <div className="flex justify-center py-12 text-ink-muted">
        <Spinner label="Loading project" className="size-6" />
      </div>
    );
  }
  if (project.isError) {
    if (project.error instanceof ApiError && project.error.status === 404) return <ProjectNotFound />;
    return (
      <div className="flex flex-col gap-6">
        <BackLink />
        <ErrorNotice
          error={project.error}
          action={
            <Button size="sm" onClick={() => project.refetch()} pending={project.isFetching}>
              Try again
            </Button>
          }
        />
      </div>
    );
  }

  const p = project.data;
  return (
    <div className="flex flex-col gap-8">
      <title>{`${p.key} · ${p.name} · Solosprint`}</title>
      <header className="flex flex-col gap-3">
        <BackLink />
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex min-w-0 flex-col gap-1">
            <span className="w-fit rounded-pill bg-brand-soft px-2 py-0.5 font-mono text-code text-brand-ink">
              {p.key}
            </span>
            <h1 className="font-display text-title text-ink wrap-break-word">{p.name}</h1>
          </div>
          <Button onClick={() => setEditing(true)}>Edit project</Button>
        </div>
      </header>

      <Overview project={p} />

      <ProjectFormDialog open={editing} onClose={() => setEditing(false)} project={p} />
    </div>
  );
}

function Overview({ project }: { project: Project }) {
  const items = useProjectItems(project.id);

  if (items.isPending) {
    return (
      <div className="flex justify-center py-12 text-ink-muted">
        <Spinner label="Loading items" className="size-6" />
      </div>
    );
  }
  if (items.isError) {
    return (
      <ErrorNotice
        error={items.error}
        action={
          <Button size="sm" onClick={() => items.refetch()} pending={items.isFetching}>
            Try again
          </Button>
        }
      />
    );
  }

  const summary = summarizeProject(project, items.data);
  const percent = percentDone(summary);

  return (
    <div className="flex flex-col gap-8">
      <section aria-labelledby="progress" className="flex flex-col gap-3">
        <h2 id="progress" className="font-display text-heading text-ink">
          Progress
        </h2>
        {summary.total === 0 ? (
          <EmptyState
            title="Nothing planned yet"
            description={`Break the project into ${project.levels.map((l) => l.toLowerCase()).join(", ")} items. They will show up here.`}
          />
        ) : (
          <div className="flex flex-col gap-2 rounded-lg border border-line bg-surface-raised p-5">
            <p className="text-body text-ink">
              <span className="font-display text-title">{percent}%</span>{" "}
              <span className="text-ink-muted">
                done · {summary.done} of {summary.total} items
              </span>
            </p>
            <div
              role="progressbar"
              aria-label="Items done"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={percent}
              className="h-2 overflow-hidden rounded-pill bg-surface"
            >
              <div className="h-full rounded-pill bg-flow" style={{ width: `${percent}%` }} />
            </div>
          </div>
        )}
      </section>

      <div className="grid grid-cols-1 gap-8 lg:grid-cols-2">
        <section aria-labelledby="levels" className="flex flex-col gap-3">
          <h2 id="levels" className="font-display text-heading text-ink">
            Levels
          </h2>
          <ol className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface-raised">
            {summary.levels.map((l) => (
              <li key={l.level} className="flex items-center justify-between gap-4 px-5 py-3">
                <span className="flex items-center gap-3">
                  <span className="font-mono text-code text-ink-muted">L{l.level + 1}</span>
                  <span className="text-body text-ink">{l.label}</span>
                </span>
                <span className="font-mono text-code text-ink">{l.count}</span>
              </li>
            ))}
          </ol>
        </section>

        <section aria-labelledby="columns" className="flex flex-col gap-3">
          <h2 id="columns" className="font-display text-heading text-ink">
            Board columns
          </h2>
          <ol className="flex flex-col divide-y divide-line rounded-lg border border-line bg-surface-raised">
            {summary.columns.map((c) => (
              <li key={c.id} className="flex items-center justify-between gap-4 px-5 py-3">
                <span className="flex min-w-0 items-center gap-3">
                  <span className="truncate text-body text-ink">{c.name}</span>
                  {/* The category only adds something when the name does not already say it. */}
                  {c.name.toLowerCase() !== categoryLabel[c.category].toLowerCase() && (
                    <span className="text-small text-ink-muted">{categoryLabel[c.category]}</span>
                  )}
                </span>
                <span className={cx("font-mono text-code", c.overLimit ? "text-danger" : "text-ink")}>
                  {c.count}
                  {c.wipLimit !== undefined && <span className="text-ink-muted"> / {c.wipLimit}</span>}
                  {c.overLimit && <span className="ml-2 font-sans text-small">over limit</span>}
                </span>
              </li>
            ))}
          </ol>
        </section>
      </div>
    </div>
  );
}

const categoryLabel: Record<Schemas["Category"], string> = {
  todo: "To do",
  in_progress: "In progress",
  done: "Done",
};

function BackLink() {
  return (
    <Link href="/" className="w-fit rounded-sm text-small text-ink-muted hover:text-ink">
      ← Projects
    </Link>
  );
}

function ProjectNotFound() {
  return (
    <div className="flex flex-col gap-6">
      <title>Project not found · Solosprint</title>
      <BackLink />
      <EmptyState
        title="Project not found"
        description="It may have been deleted, or the link is wrong."
        action={
          <Link
            href="/"
            className="inline-flex h-10 items-center rounded-md bg-brand px-4 text-body font-medium text-on-brand hover:brightness-95"
          >
            See all projects
          </Link>
        }
      />
    </div>
  );
}
