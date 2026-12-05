import type { ButtonHTMLAttributes } from "react";
import { cx } from "@/lib/cx";
import { Spinner } from "./spinner";

type Variant = "primary" | "secondary" | "ghost" | "danger";
type Size = "sm" | "md";

const variants: Record<Variant, string> = {
  // One primary button per view (BRAND.md). Text on brand is on-brand, never white.
  primary: "bg-brand text-on-brand hover:brightness-95",
  secondary: "border border-line-strong bg-surface-raised text-ink hover:bg-surface",
  ghost: "text-ink-muted hover:bg-surface-raised hover:text-ink",
  // Danger is a state, so it reads as a word in danger ink, not a red slab.
  danger: "border border-danger text-danger hover:bg-surface-raised",
};

const sizes: Record<Size, string> = {
  sm: "h-8 px-3 text-small",
  md: "h-10 px-4 text-body",
};

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: Variant;
  size?: Size;
  /** Shows a spinner and blocks clicks while an action runs. */
  pending?: boolean;
};

export function Button({
  variant = "secondary",
  size = "md",
  pending = false,
  disabled,
  className,
  children,
  type = "button",
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      disabled={disabled || pending}
      aria-busy={pending || undefined}
      className={cx(
        "inline-flex items-center justify-center gap-2 rounded-md font-medium transition-[background-color,filter] duration-[120ms]",
        "disabled:cursor-not-allowed disabled:opacity-50",
        variants[variant],
        sizes[size],
        className,
      )}
      {...props}
    >
      {pending && <Spinner label="Working" className="size-3.5" />}
      {children}
    </button>
  );
}
