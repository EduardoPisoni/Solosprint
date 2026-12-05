import { Suspense } from "react";
import { Spinner } from "@/components/ui";
import { ProjectShell } from "@/components/projects/project-shell";

// Not async: the project id is only known at request time, so with Cache
// Components it is read inside Suspense and the rest stays the static shell.
export default function ProjectLayout({ children, params }: LayoutProps<"/projects/[projectId]">) {
  return (
    <main className="mx-auto w-full max-w-6xl flex-1 px-6 py-10">
      <Suspense
        fallback={
          <div className="flex justify-center py-12 text-ink-muted">
            <Spinner label="Loading project" className="size-6" />
          </div>
        }
      >
        <ProjectShell params={params}>{children}</ProjectShell>
      </Suspense>
    </main>
  );
}
