"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, use, useContext, useState, type ReactNode } from "react";
import { Button, EmptyState, ErrorNotice, Spinner } from "@/components/ui";
import { ApiError, type Schemas } from "@/lib/api";
import { cx } from "@/lib/cx";
import { isProjectId, useProject } from "@/lib/projects";
import { ProjectFormDialog } from "./project-form-dialog";

type Project = Schemas["Project"];

const ProjectContext = createContext<Project | null>(null);

/**
 * The project of the page being shown, or null while the shell shows that it
 * is loading, missing or failed: a page renders nothing until it is there.
 */
export function useCurrentProject(): Project | null {
  return useContext(ProjectContext);
}

/**
 * Everything a project's pages share: loading the project, its header and
 * the tabs. Its pages read the project from {@link useCurrentProject}.
 *
 * `children` is always rendered, whatever the state: with Cache Components,
 * Next.js validates every segment for instant navigation and warns about a
 * page segment that its layout leaves out.
 */
export function ProjectShell({
  params,
  children,
}: {
  params: Promise<{ projectId: string }>;
  children: ReactNode;
}) {
  const { projectId } = use(params);
  // A malformed id would only earn a 400; it is a project that does not exist.
  const valid = isProjectId(projectId);
  const project = useProject(projectId, { enabled: valid });

  return (
    <div className="flex flex-col gap-8">
      {!valid || (project.error instanceof ApiError && project.error.status === 404) ? (
        <ProjectNotFound />
      ) : project.isPending ? (
        <div className="flex justify-center py-12 text-ink-muted">
          <Spinner label="Loading project" className="size-6" />
        </div>
      ) : project.isError ? (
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
      ) : (
        <ProjectHeader project={project.data} />
      )}
      <ProjectContext value={valid ? (project.data ?? null) : null}>{children}</ProjectContext>
    </div>
  );
}

function ProjectHeader({ project }: { project: Project }) {
  const [editing, setEditing] = useState(false);
  return (
    <header className="flex flex-col gap-4">
      <title>{`${project.key} · ${project.name} · Solosprint`}</title>
      <BackLink />
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <span className="w-fit rounded-pill bg-brand-soft px-2 py-0.5 font-mono text-code text-brand-ink">
            {project.key}
          </span>
          <h1 className="font-display text-title text-ink wrap-break-word">{project.name}</h1>
        </div>
        <Button onClick={() => setEditing(true)}>Edit project</Button>
      </div>
      <ProjectTabs projectId={project.id} />
      <ProjectFormDialog open={editing} onClose={() => setEditing(false)} project={project} />
    </header>
  );
}

function ProjectTabs({ projectId }: { projectId: string }) {
  const pathname = usePathname();
  const base = `/projects/${projectId}`;
  const tabs = [
    { href: base, label: "Overview" },
    { href: `${base}/board`, label: "Board" },
    { href: `${base}/backlog`, label: "Backlog" },
    { href: `${base}/sprints`, label: "Sprints" },
    { href: `${base}/reports`, label: "Reports" },
    { href: `${base}/activity`, label: "Activity" },
  ];

  return (
    // Scrolls sideways on narrow screens rather than widening the page. The
    // bottom rule is an inset shadow, which the current tab's border covers
    // without overflowing the scroll box.
    <nav aria-label="Project" className="flex gap-1 overflow-x-auto shadow-[inset_0_-1px_0_var(--color-line)]">
      {tabs.map((tab) => {
        const current = pathname === tab.href;
        return (
          <Link
            key={tab.href}
            href={tab.href}
            aria-current={current ? "page" : undefined}
            className={cx(
              "shrink-0 border-b-2 px-3 py-2 text-body whitespace-nowrap transition-colors duration-[120ms]",
              current ? "border-brand font-medium text-ink" : "border-transparent text-ink-muted hover:text-ink",
            )}
          >
            {tab.label}
          </Link>
        );
      })}
    </nav>
  );
}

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
