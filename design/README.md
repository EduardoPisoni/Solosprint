# Design

Solosprint's visual identity. The brand book (voice, colour, type, logo
rules) is in [`BRAND.md`](BRAND.md).

| File | What |
| --- | --- |
| `tokens.json` | **Source of truth**: colours (light and dark), type, spacing, radius |
| `BRAND.md` | Brand book |
| `logos/solosprint-mark.svg` | The mark, single ink (`currentColor`) |
| `logos/solosprint-lockup.svg` | Mark + wordmark, single ink |
| `logos/solosprint-app-icon.svg` | App icon, fixed colours (also `apps/web/src/app/icon.svg`) |

## How the web app consumes it

`scripts/build-tokens.mjs` turns `tokens.json` into
`apps/web/src/styles/tokens.css`, which `globals.css` imports. The generated
file holds:

- **CSS variables** for every token: `var(--surface)`, `var(--brand-ink)`,
  `var(--space-4)`. Light on `:root`; dark follows the OS, or is forced with
  `<html data-theme="dark">` (or `"light"`).
- **Tailwind utilities** through `@theme`:

  | Tokens | Utilities |
  | --- | --- |
  | colours | `bg-surface`, `bg-surface-raised`, `text-ink`, `text-ink-muted`, `bg-brand`, `text-on-brand`, `text-brand-ink`, `border-line`, `border-line-strong`, `bg-flow-soft`, ... |
  | type styles | `text-display`, `text-title`, `text-heading`, `text-body`, `text-small`, `text-label`, `text-code` (size, line height and weight) |
  | families | `font-display`, `font-sans`, `font-mono` |
  | radius | `rounded-sm`, `rounded-md`, `rounded-lg`, `rounded-pill` |

  Spacing tokens follow Tailwind's 4px scale, so `p-3` is `space-3` (12px)
  and `gap-6` is `space-6` (24px).

Fonts load with `next/font` in `app/layout.tsx` and reach the stacks through
`--nf-display`, `--nf-sans` and `--nf-mono`.

## Changing a token

1. Edit `design/tokens.json`.
2. Run `pnpm gen:tokens` in `apps/web` (or `node scripts/build-tokens.mjs`
   from the root).
3. Commit both files. CI fails if `tokens.css` is out of date.

Keep the rules from `BRAND.md` in mind: **brand** is a fill, never text
(use **brand-ink**); text on a brand fill is **on-brand**; warning and danger
always come with a word.
