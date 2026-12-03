# Solosprint — design system

Solosprint brings the rituals of an agile team (backlog, sprints, boards, burndown) to one person organizing their own life and work. The brand is calm, focused and quietly energetic: a tool that helps you finish things, not one that shouts about productivity. Tagline: **Agile tooling, for a team of one.**

## Voice

The product speaks like a good teammate at standup: short, concrete, encouraging without hype.

- Sentence case everywhere, including buttons and titles: "Start sprint", "Move to done".
- Verb first on actions. Name the object: "Add task", not "Add".
- Use the person's own level names (see Configurable labels): "3 tasks left in *Launch portfolio*", never hard-coded "PBIs".
- Numbers over adjectives: "4 of 9 done", not "Great progress!".
- No exclamation marks, no emoji in the UI, no guilt ("You're behind!"). Prefer "2 items carried over".

| Do | Don't |
| --- | --- |
| Sprint ends Friday · 5 of 8 done | You're crushing it! 🚀 |
| Carry 2 items to next sprint? | You failed to complete 2 items |
| Add goal | + New Epic |

## Configurable labels

The hierarchy is technical in code (Epic → Feature → PBI → Task) and named by the person in the UI. Two presets ship: **Agile** (Epic, Feature, PBI, Task) and **Personal** (Goal, Project, Deliverable, Task). UI copy always reads the configured label; nothing in the interface names a level directly.

## Colour

Two identity colours, used with restraint on a warm neutral ground.

- **brand** (tangerine) is momentum: the primary action, the active sprint, the app icon. One primary button per view. Text on a brand fill is **on-brand** (dark ink) in both themes, never white.
- **flow** (deep green) is completion: done items, progress, the burndown's actual line.
- **brand-soft** and **flow-soft** tint the current sprint and finished work. Text on them stays **ink**.
- **warning** and **danger** are states, never decoration, and always come with a word ("At risk", "Blocked").
- **line** is a hairline for dividers only; controls use **line-strong** so they meet 3:1.
- Focus: a 2px **brand-ink** ring with a 2px gap in the page colour.

Light is the primary theme; every token has a dark value. **brand** is a fill colour, never a text colour: it meets 3:1 for UI (3.26:1 on surface in light), and brand-coloured text always uses **brand-ink** (5.5:1). Brand alone never carries meaning: pair it with text or an icon.

## Type

- **Space Grotesk** (display, title): page titles, sprint names, big numbers on reports. Its squared curves echo the mark.
- **Inter** (heading, body, small, label): everything you read.
- **JetBrains Mono** (code): work item keys (`SS-142`), dates in tables, story points, burndown values. Use tabular numbers wherever figures align.

All three are free Google Fonts; load them from Google Fonts or self-host later.

## Shape and space

- Spacing on a 4px base: space-1 (4) through space-12 (48). Cards pad space-3, columns space-4, columns sit space-6 apart.
- Corners grow with the container: radius-sm for badges, radius-md for buttons and cards, radius-lg for columns and dialogs, radius-pill for status pills and progress.
- Flat surfaces separated by surface-raised and line. Shadows only on things that float (menus, a card being dragged).

## Logo

The mark is three rounded bars stepping down to the right: a burndown read as a staircase, and cards moving across a board. It is drawn in a single ink with `currentColor`, so it takes the colour of its context (ink on surface, on-brand on brand). See `assets/Logos/README.md` for each file.

- Clear space: at least the height of one bar around the mark.
- Minimum size: 16px for the mark, 96px wide for the lockup.
- Don't rotate it, add a fourth bar, outline it, or set it in brand on brand-soft.

## Iconography

Use a 24px outline icon set with a 1.75px stroke and rounded caps and joins (Lucide fits). Icons inherit text colour. No filled or duotone icons, no emoji.

## Motion

Short and functional: 120ms for hovers, 200ms ease-out for a card settling into a column. Respect reduced-motion and drop transitions entirely there.
