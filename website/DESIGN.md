# AstraCode design contract — ASTRA · Editorial Technical Elegance

Authoritative, concise design contract for the website. Tokens live only in
`src/app/globals.css`; feature compositions live in CSS Modules beside the feature.
`design-system/astracode/MASTER.md` and its `pages/` overrides remain valid for
data-dense staff/contest screens and must not contradict this file.

**Promise:** Build your next level. **Pillars:** Astra Journey (Learn) · Astra Workspace
(Practice) · Astra Arena (Compete). These are experience names, not routes or API concepts.

## 1. Principles

- Refined, calm, precise. Elegance comes from type, proportion, spacing and restraint.
- Neutral surfaces first. Coral marks primary action, selection, focus, progress.
- Every value shown is read from an existing contract. Never fabricate progress, XP,
  statistics, testimonials, unlock rules or verdicts. Demo fixtures never ship.
- Status is never color alone: always label + icon/shape.
- One system, five layout modes (Public, Workspace, Focused coding, Learning, Management).

## 2. Color — Navy · Cream · Coral (owner reference, 2026-12-15)

Supersedes Muted Amethyst and the lavender interim. Navy `#14213D` is the foundation,
Cream `#F4EDE0` the supporting type/material, Coral `#FF6B5B` the accent (primary action,
current Journey node, focus, progress). 60/30/10 is an art-direction heuristic, not a rule
per screen. Coral is a signature, never a wallpaper.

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

**Landing art direction only:** layered coral/cream radial light, a fluted-glass pane
(backdrop blur + coral-catching flutes), fine grain, pointer-responsive light (rAF easing,
fine pointers only, off for reduced motion). Never behind dense tables, editors or reading.

## 3. Typography

Inter (`--font-sans`, Vietnamese subset) for UI; JetBrains Mono (`--font-mono`) for code,
IDs and technical metadata. No other families.

| Role | Size / line |
| --- | --- |
| Landing display | 44–72 / 1.05 (clamp) |
| Page heading | 28–32 / 36–40 |
| Section heading | 22–24 / 30–32 |
| Component heading | 15–18 / 22–26 |
| Reading | 16 / 28 (720–760px measure) |
| Body / controls | 15 / 24 · 14 / 20 |
| Dense tables, captions | 13 / 20 · 12 / 18 |
| Code | 14 / 22 |

Weights: 400 body, 500–560 labels, 600–620 headings. Tabular numerals (`.ac-tabular`) for
timers, scores, ranks, XP, counts. No uppercase label walls, no gradient text.

## 4. Space, shape, elevation, icons

4px base: 4 8 12 16 20 24 32 40 48 64 80 96 (`--space-*`). Radius: 6 small controls,
8 buttons/inputs, 12 cards/panels, 16 dialogs/sheets, circles for nodes/avatars.
Prefer borders and surface steps; shadows only for floating layers (`--shadow-lg`).
Icons: the in-house Lucide-geometry set in `components/ui.tsx` (`Icon.*`, 1.75 stroke).
No emoji as UI iconography.

## 5. Motion

Tokens: press 90ms, hover 120ms, tab 160ms, popover 180ms, accordion 200ms, modal 220ms,
drawer/sheet 240ms, progress 300ms, node completion 420ms, milestone 650ms.
`--ease-out` for entrances, `--ease-exit` for exits; transform/opacity only.
Allowed: press/hover feedback, focus rings, layer enter/exit, progress interpolation, one-shot
node completion + connector draw, restrained landing entrance. Forbidden: infinite glows,
floating/pulsing elements, parallax, large overshoot, motion in the editor or reading flow.
Every animation is disabled under `prefers-reduced-motion`.

## 6. Layout families

| Family | Use | Shell |
| --- | --- | --- |
| Public | Landing, auth, public discovery | `features/home/Landing` nav (60px), 1200px editorial grid |
| Workspace | Overview, Learn, Practice, Compete discovery, profile, notifications | `AppShell layout="workspace"`: sidebar 240 / rail 64, header 56, content ≤1280 |
| Focused coding | Problem and contest solving | `Header variant="focus"` (48px), resizable split ≈42/58, mobile tab switch |
| Learning | Roadmap path, reading, quiz | Workspace shell + sticky unit banner; reading 720–760px with outline ≥1280px |
| Management | Admin, moderation, contributions | `AdminShell`; dense tables, filters, explicit confirmations |

## 7. Astra Journey (Learning Tree)

- **Experience A — Learning Library** (`/library`): roadmaps grouped by track; each row leads with a
  structural mini-map of its real prerequisite graph, skill count, actual progress ring and Start/Continue action.
  Premium roadmaps show a Premium chip and membership notice (server decides access).
- **Experience B & C — Full Skill Map & Guided Learning Path** (`/library/[id]`): sticky unit banner
  (track, title, progress, Start/Continue for `roadmap.next`) above a view switcher between the
  **Guided Path** (tactile circular nodes in a responsive zigzag/branching lane, grouped with
  presentation-only unit landmarks when helpful) and the **Full Skill Map** (complete DAG overview of
  all skills and prerequisite edges with search, zoom, fit-to-view, locate-current and unit jump).
- **Node states** come only from `complete`, `locked`, `eligible`, `reading_done`,
  `solved_practice`, `access` and `roadmap.next`: Completed (muted sage green, check), Current
  (`next`, solid coral + Start/Continue bubble), In progress (conic progress ring),
  Available (soft coral/neutral outline on surface), Locked (neutral, lock icon, reason).
- **Node detail**: every node is a button. Desktop opens a non-modal popover; <640px a
  bottom sheet. It shows activity type, reading/practice checklist, prerequisites and the
  action (Start / Continue / Review) or the lock reason / membership link. Escape restores
  focus to the node. The ordered list remains a screen-reader friendly curriculum.
- **Reading & Resources** (`/library/[id]/nodes/[node]`): 720–760px reading column, section outline,
  classified resources (Video / Documentation / Book where URL metadata supports it), and click-to-load
  YouTube preview cards (no autoplay, no preloaded third-party embeds, external link fallback).
- **Momentum**: Level, XP and current/best streak from `GET /api/v1/me/learning/achievements`
  (`LearnerStats`), shown in the path rail, Library heading and Overview. No level
  thresholds or "XP to next level" are derived on the client.
- **Completion**: when the backend reports a newly complete node (compared to the last view
  in this tab), the node checks in and its outgoing connector draws once; the newly
  recommended node rings once. First visits never animate.
- **Development Design Lab** (`/design-preview` and `/design-preview/learning`): development-only
  preview surfaces backed by offline fixtures (`NODE_ENV !== 'production'`), strictly returning 404
  and excluded from client runtime in production builds.

## 8. Astra Workspace and Arena

Problem lists are dense tables, not cards. The coding workspace keeps Run/Submit always
reachable, distinguishes run status from submission verdict, and colors verdicts
semantically (Accepted success, Wrong Answer error, TLE warn) with label + icon. Editor
syntax uses deep navy / warm paper (`--code-bg`) with mixed hues; never all-purple. Contests
communicate urgency through clear time and state, tabular numerals, no flashing; standings
preserve the server's order, penalties and freeze rules.

## 9. Accessibility and responsive

WCAG 2.2 AA. Visible 2px focus ring (`--accent`). Touch targets ≥44px on touch layouts.
Verify at 1920, 1440, 1280, 1024, 768, 390, 320. No page-level horizontal scroll; tables and
code scroll within their own frame. Mobile layouts are recomposed (sheets, tab switches,
stacked rails), never shrunk.

## 10. Acceptance

A screen is done only when it uses these tokens, handles loading/empty/error/permission
states, works in both themes, keyboard and mobile, keeps every existing capability, and has
been inspected in a real browser with screenshot evidence plus passing tests.
