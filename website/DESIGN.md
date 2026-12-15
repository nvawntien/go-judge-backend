# AstraCode design contract — ASTRA · Refined Technical Elegance

Authoritative, concise design contract for the website. Tokens live only in
`src/app/globals.css`; feature compositions live in CSS Modules beside the feature.
`design-system/astracode/MASTER.md` and its `pages/` overrides remain valid for
data-dense staff/contest screens and must not contradict this file.

**Promise:** Build your next level. **Pillars:** Astra Journey (Learn) · Astra Workspace
(Practice) · Astra Arena (Compete). These are experience names, not routes or API concepts.

## 1. Principles

- Refined, calm, precise. Elegance comes from type, proportion, spacing and restraint.
- Neutral surfaces first. Soft Lavender marks primary action, selection, focus, progress.
- Every value shown is read from an existing contract. Never fabricate progress, XP,
  statistics, testimonials, unlock rules or verdicts. Demo fixtures never ship.
- Status is never color alone: always label + icon/shape.
- One system, five layout modes (Public, Workspace, Focused coding, Learning, Management).

## 2. Color — Deep Navy · Warm Cream · Soft Lavender (60 / 30 / 10)

Owner direction (2026-12-15) supersedes Muted Amethyst. **60%** strong base (deep navy:
the dark canvas, and `.ac-inverse` featured blocks in light), **30%** warm cream/porcelain
neutral support, **10%** soft lavender signature (primary action, current node, selection,
focus, progress). Purple is a signature, never a wallpaper.

Core: Deep Navy `#16193D`, Cream `#F4EDED`, Soft Lavender `#A88BE8` (hover `#B59AF0`,
surface `#F2ECFB`). Ink `#1F2238`, muted `#6C6F85`.

| Token | Astra Night (dark, primary identity) | Astra Porcelain (light) |
| --- | --- | --- |
| `--bg` / `--surface` / `--surface2` / `--surface3` | `#101427` / `#171B31` / `#1E2440` / `#252C4C` | `#FBF8F4` / `#FFF` / `#F7F1EE` / `#EFE8E5` |
| `--border` / `--border-strong` (controls, ≥3:1) | `#2C3458` / `#6B7299` | `#E8E1E7` / `#8A8598` |
| `--text` / `--text2` / `--text3` | `#F8F5F2` / `#C8C4CE` / `#A3A0B4` | `#1F2238` / `#666A7E` / `#6C6F85` |
| `--accent` (fills) / `--accent-strong` (hover) | `#A88BE8` / `#B59AF0` | `#9479D8` / `#A28BE2` |
| `--accent-ink` (text on accent) | `#16193D` (6.1:1) | `#16193D` (4.8:1) |
| `--accent-fg` (lavender text/links) | `#A88BE8` (6.1:1) | `#6B4FC0` (6.0:1) |
| `--accent-soft` (lavender surface) | `#251F45` | `#F2ECFB` |
| success / warn / error / info (text) | `#B7E43B` `#E9B44C` `#F08990` `#8EA8FF` | `#4B6B12` `#8A5A06` `#B83A47` `#3557C9` |
| `--milestone` (champagne) | `#E9B44C` | `#8A5A06` |

Light accent is `#9479D8` rather than `#8F73D4`: the latter gives navy text only 4.49:1.
The suggested semantic hues (`#B7E43B`, `#E9B44C`, `#E86A73`, `#6B8DFF`) are 1.5–3.1:1 on
white, so on light they are fills/icons (`--success-solid`, `*-bg`) and darker variants
carry text. Each semantic color has a `*-bg` pair; `--error-ink` is the text on error fills.

`.ac-inverse` re-scopes tokens to Night values on a navy surface (`--inverse-bg`): used for the
Journey unit banner, the Overview continue block and the landing closing call.

Forbidden: neon/saturated violet, purple→blue gradients, glow, glassmorphism, mesh/orbs,
purple-filled surfaces, rainbow dashboards, tinted heavy shadows.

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

- **Level 1 Skill Map** (`/library`): roadmaps grouped by track; each row leads with a
  structural mini-map of its real prerequisite graph, progress ring and Continue action.
  Premium roadmaps show a Premium chip and membership notice (server decides access).
- **Level 2 Path** (`/library/[id]`): sticky unit banner (track, title, progress, Start/
  Continue for `roadmap.next`) above a centered zigzag lane (≤600px) of tactile circular
  nodes (64px; final sink 76px). Rows follow the longest-prerequisite depth from
  `levels()`; branches render side by side; skipped levels arc along the lane edge.
- **Node states** come only from `complete`, `locked`, `eligible`, `reading_done`,
  `solved_practice`, `access` and `roadmap.next`: Completed (soft green, check), Current
  (`next`, solid lavender + Start/Continue bubble), In progress (conic progress ring),
  Available (lavender outline on tinted surface), Locked (neutral, lock icon, reason).
- **Node detail**: every node is a button. Desktop opens a non-modal popover; <640px a
  bottom sheet. It shows activity type, reading/practice checklist, prerequisites and the
  action (Start / Continue / Review) or the lock reason / membership link. Escape restores
  focus to the node. The ordered list remains a screen-reader friendly curriculum.
- **Momentum**: Level, XP and current/best streak from `GET /api/v1/me/learning/achievements`
  (`LearnerStats`), shown in the path rail, Library heading and Overview. No level
  thresholds or "XP to next level" are derived on the client.
- **Completion**: when the backend reports a newly complete node (compared to the last view
  in this tab), the node checks in and its outgoing connector draws once; the newly
  recommended node rings once. First visits never animate.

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
