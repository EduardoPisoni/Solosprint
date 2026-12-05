import { ApiStatus } from "@/components/api-status";
import { LogoMark } from "@/components/logo";
import { ProjectsScreen } from "@/components/projects/projects-screen";

export default function Home() {
  return (
    <div className="flex flex-1 flex-col">
      <header className="border-b border-line">
        <div className="mx-auto flex w-full max-w-6xl items-center justify-between gap-4 px-6 py-3">
          <span className="flex items-center gap-2">
            <LogoMark className="size-7 text-brand" />
            <span className="font-display text-heading text-ink">Solosprint</span>
          </span>
          <ApiStatus />
        </div>
      </header>
      <main className="mx-auto w-full max-w-6xl flex-1 px-6 py-10">
        <ProjectsScreen />
      </main>
    </div>
  );
}
