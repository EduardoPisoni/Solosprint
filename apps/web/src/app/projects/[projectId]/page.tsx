import { Suspense } from "react";
import { Spinner } from "@/components/ui";
import { ProjectPage } from "@/components/projects/project-page";

// The project id is only known at request time, so with Cache Components the
// part that reads it renders inside Suspense; the rest is the static shell.
export default function Page({ params }: PageProps<"/projects/[projectId]">) {
  return (
    <main className="mx-auto w-full max-w-6xl flex-1 px-6 py-10">
      <Suspense
        fallback={
          <div className="flex justify-center py-12 text-ink-muted">
            <Spinner label="Loading project" className="size-6" />
          </div>
        }
      >
        <ProjectPage params={params} />
      </Suspense>
    </main>
  );
}
