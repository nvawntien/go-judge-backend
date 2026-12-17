# AstraCode design contract — ASTRA · Editorial Technical Elegance

Authoritative design contract for the website. Tokens live only in `src/app/globals.css`;
feature compositions live in CSS Modules beside each feature.

**Promise:** Build your next level. **Pillars:** Astra Journey (Learn) · Astra Workspace
(Practice & System Design Studio) · Astra Arena (Compete). These are experience names, not
routes or API concepts.

## Principles

- Refined, calm, precise. Elegance comes from type, proportion, spacing and restraint.
- Neutral surfaces first. Coral marks primary action, selection, focus, progress.
- Every value shown is read from an existing contract. Never fabricate progress, XP,
  statistics, testimonials, unlock rules or verdicts. Demo fixtures never ship to production.
- Status is never color alone: always label + icon/shape.
- One system, five layout modes (Public, Workspace, Focused coding, Learning, Management).

## Colors

Navy `#14213D` is the foundation, Cream `#F4EDE0` the supporting type/material, Coral
`#FF6B5B` the accent (primary action, current Journey node, active canvas selection, focus,
progress). 60/30/10 is an art-direction heuristic, not a mechanical percentage per screen.
Coral is a signature, never a wallpaper. Zero purple, indigo or lavender.

| Token | Astra Night (dark) | Astra Day (light) |
| --- | --- | --- |
| `--bg` / `--surface-deep` / `--surface` / `--surface2` | `#14213D` / `#101A30` / `#1C2A45` / `#263650` | `#FBF7F2` / `#F6EFE8` / `#FFFFFF` / `#F6EFE8` |
| `--navy-tint` | `#1D2D4C` | `#EEF2FA` |
| `--text` / `--text2` / `--text3` | `#F4EDE0` / `#BCC5D2` / `#9BA9BD` | `#14213D` / `#5F6780` / `#626A82` |
| `--border` / `--border-strong` | `#344561` / `#7E8DA4` | `#E8DED5` / `#8C8275` |
| `--accent` / hover | `#FF6B5B` / `#FF8173` | `#FF6B5B` / `#F85A49` |
| `--accent-ink` (text on coral) | `#14213D` (5.7:1) | `#14213D` (5.7:1; 5.0 on hover) |
| `--accent-fg` (coral text) | `#FF8F82` (6.3:1) | `#B8412F` (5.5:1) |
| `--accent-display` (display-size coral) | `#FF6B5B` | `#E4513D` (3.6:1, large text) |
| `--accent-soft` | `rgba(255, 107, 91, 0.14)` | `#FFF0EC` |
| success / warn / error / info | `#8FD3A0` `#F2C879` `#F47C8F` `#9DB8FF` | `#2E6B3F` `#8A5A06` `#B4234A` `#2F4FA8` |

Cream text on coral is 2.4:1 and is never used. Error is crimson/pink, distinct from brand
coral, and always paired with label + icon. `.ac-inverse` gives navy blocks inside light pages.
Layered coral/cream radial light and fluted glass belong to public brand heroes and Premium
banners — never behind dense tables, code editors, architecture whiteboards or reading prose.

## Typography

IBM Plex Sans (`--font-sans`, full Latin + Vietnamese subsets, paired with `-apple-system,
BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif`) for compact,
LeetCode-caliber application UI and editorial headings; JetBrains Mono (`--font-mono`) strictly
for source code, editor content, runtime/memory measurements, diagram connectors and secondary
technical IDs/UUIDs — never for ordinary prose, handles, tags or UI statistics. Tabular numerals
(`.ac-tabular` / `font-variant-numeric: tabular-nums`) for timers, scores, rubric points, ranks,
XP and counts.

| Role | Size / line |
| --- | --- |
| Landing display | 44–72 / 1.05 (clamp) |
| Page heading | 22–26 / 28–32 |
| Section heading | 17–20 / 24–28 |
| Component heading | 14–16 / 20–24 |
| Reading | 16 / 28 (720–760px measure) |
| Body / controls | 14 / 21 · 13.5 / 20 |
| Dense tables, captions | 13 / 19 · 12 / 18 |
| Code | 13.5–14 / 22 |

## Components

- **Primitives (`src/components/ui.tsx` & `src/app/globals.css`):** `.ac-button` (`primary`,
  `secondary`, `ghost`, `danger`, `sm` with 90ms tactile press), `.ac-input` / `.ac-select`,
  `.ac-panel`, `.ac-data-frame`, `Card`, `EmptyState`, `ErrorState`, `SkeletonBar`,
  `CodePath`, and in-house 1.75-stroke `Icon.*` SVGs (no emoji iconography).
- **Shells (`src/components/AppShell.tsx`, `src/components/Header.tsx`, `src/components/admin/AdminShell.tsx`):**
  - **Horizontal Learner & Public Navigation (`58px` sticky bar):** Used across Landing and all
    ordinary learner-facing pages regardless of the signed-in user's role. Left brand (`Logo` +
    `Wordmark`); click-operated primary dropdowns (`Learn`, `Practice`, `Compete`, `Community`)
    with Coral active-group underlines and full keyboard navigation; right action cluster with
    Global Search (`⌘K`), identical `36×36px` (`44×44px` mobile) Theme and Notification icon
    buttons (unread count badge positioned absolutely so button geometry never shifts), and a
    borderless, chevron-free clickable Profile trigger (`Avatar` + conditional gold/amber
    `Premium` badge on `--milestone` / `--milestone-bg` shown strictly when authoritative
    membership is active). Below `1024px`, a temporary accessible off-canvas navigation drawer
    replaces the desktop dropdowns.
  - **Focused Workspaces (`AppShell layout="focus"`, `48px` bar):** Compact focus header with
    contextual back link and zero persistent vertical sidebar for Coding Workspace
    (`/problems/[slug]`), Active Contest Arena (`/contests/[id]/problems/[problemId]`), and
    System Design Studio (`/system-design`).
  - **Management Console (`AdminShell` on `/admin/**` only):** Dedicated vertical operational
    sidebar (`Overview`, `Authoring & Review`, `Operations`) with role-aware visibility and
    `Back to AstraCode`.
- **Astra Journey (`src/features/learning/JourneyViews.tsx`, `src/features/learning/FullSkillMap.tsx`):**
  Learning Library grouped across DSA, System Design and Beyond LeetCode tracks; 52-node /
  98-edge Full Skill Map and Guided Path; 740px Reading column with click-to-load YouTube
  lectures; authoritative `LearnerStats` (Level, XP, Streak).
- **System Design Studio (`src/app/system-design/page.tsx`, `src/features/learning/Board.tsx`):**
  Technical architecture whiteboard with Navy/Porcelain dot-grid canvas, component palette,
  immediate pointer-captured node dragging and arrow-key nudging (zero drag latency), coral
  selection and connection states, rubric breakdown (`5 × 20` human-reviewed points = `100 XP`),
  contributor proposal drawer and independent staff grading workspace.
- **Workspace & Arena (`src/app/problems/[slug]/page.tsx`, `src/features/contests/ContestCatalog.tsx`):**
  42% statement / 58% editor split, semantic verdicts, Active/Upcoming/Finished contest
  sections, non-flashing tabular countdown and sticky-rank standings tables.

## Motion & Accessibility

Motion tokens: press 90ms, hover 120ms, tab 160ms, popover 180ms, modal 220ms, drawer/sheet
240ms, progress 300ms, node completion 420ms, milestone 650ms. Transform/opacity only; never
animate whiteboard pointer dragging or code typing in real editors; respect
`prefers-reduced-motion`. WCAG 2.2 AA contrast, visible 2px `--accent` focus ring, ≥44px
touch targets on mobile, and zero page-level horizontal overflow across 1920px down to 320px.
Development previews (`/design-preview/**`) return 404 in production builds.
