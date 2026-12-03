import type { SVGProps } from "react";

/** The Solosprint mark: three stepped bars. Single ink, follows `color`. */
export function LogoMark({ title = "Solosprint", ...props }: SVGProps<SVGSVGElement> & { title?: string }) {
  return (
    <svg viewBox="0 0 64 64" fill="currentColor" role="img" aria-label={title} {...props}>
      <rect x="8" y="10" width="28" height="12" rx="6" />
      <rect x="18" y="26" width="28" height="12" rx="6" />
      <rect x="28" y="42" width="28" height="12" rx="6" />
    </svg>
  );
}
