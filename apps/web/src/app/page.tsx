import { ApiStatus } from "@/components/api-status";
import { LogoMark } from "@/components/logo";

export default function Home() {
  return (
    <main className="flex flex-1 flex-col items-center justify-center gap-4 px-6 text-center">
      <LogoMark className="size-16 text-brand" />
      <h1 className="font-display text-title text-ink">Solosprint</h1>
      <p className="max-w-md text-body text-ink-muted">
        Agile tooling, for a team of one.
      </p>
      <p className="rounded-pill bg-brand-soft px-3 py-1 font-mono text-code text-brand-ink">
        The board is on its way
      </p>
      <ApiStatus />
    </main>
  );
}
