import Link from "next/link";
import { ApiStatus } from "@/components/api-status";
import { LiveStatus } from "@/components/live-status";
import { LogoMark } from "@/components/logo";

/** The bar on every page: the way home, whether the API is up, and whether changes arrive live. */
export function AppHeader() {
  return (
    <header className="border-b border-line">
      <div className="mx-auto flex w-full max-w-6xl items-center justify-between gap-4 px-6 py-3">
        <Link href="/" className="flex items-center gap-2 rounded-sm">
          <LogoMark title="" aria-hidden className="size-7 text-brand" />
          <span className="font-display text-heading text-ink">Solosprint</span>
        </Link>
        <div className="flex items-center gap-2">
          <LiveStatus />
          <ApiStatus />
        </div>
      </div>
    </header>
  );
}
