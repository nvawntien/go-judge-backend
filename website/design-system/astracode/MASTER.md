# AstraCode design system — existing primitives

Generated/persisted with **ui-ux-pro-max**, then mapped to the existing website. Query: `education developer tool SaaS dashboard data-dense productivity`. Data-Dense + Drill-Down informs hierarchy; existing AstraCode identity is authoritative. This guide is not another component library. Page overrides live in `pages/`.

## Identity and audited primitives

| Existing primitive | Use |
| --- | --- |
| Instrument Sans / --font-sans | Existing next/font headings, navigation, labels and body |
| JetBrains Mono / --font-mono | Code, exact IDs, technical metadata |
| --accent / --accent-fg / --accent-soft | Existing violet actions, links and selection, automatically themed |
| --bg / --surface / --surface2 | Page, section and editor/preview backgrounds |
| --text / --text2 | Essential labels/body and readable secondary text |
| --error / --warn / --success and existing background pairs | Status text plus color; never color alone |
| --space-1 through --space-10 | Existing4px spacing scale4/8/12/16/20/24/32/40 |
| --radius-sm / --radius-md / --radius-lg | Existing6/8/12px radii |
| --page-max / --shadow / --shadow-lg | Existing1240px width and restrained depth |

Keep all theme values in existing globals.css. No additional font imports, generated blue/amber palette, parallel tokens or copied .btn-* components.

## Shared audit and decisions

- AppShell/AdminShell already provide width, sticky navigation and responsive chrome. Preserve them; no floating-navbar replacement or website rewrite.
- Reuse ac-button/ac-input/ac-panel, AdminPageHeader/Loading/Forbidden, ErrorState/EmptyState/Skeleton and RichText. Existing AdminDialog supplies dialog/aria-modal semantics and keyboard focus trapping if a journey needs it; do not build a second dialog layer or add a publication approval gate. New CSS Modules compose these, not a second library.
- Existing global2px focus-visible outlines, offset, theme and reduced-motion rules remain. Native controls and order buttons support keyboard operation; no positive tabindex or drag-only editor.
- New touch controls use44px targets and mobile fields16px text. Labels stay visible, error text is linked to its group, and save/error status is announced.
- Use min-width:0 plus bounded overflow for tables/code/preview; never viewport-wide horizontal scrolling.

## Product layout

Task heading/state/next action first; semantic sections, compact16/20/24px spacing and restrained borders. No generated hero, oversized type, decorative metrics cards, gradients or motion. Staff metadata precedes ordered outline + selected-node form; reading preview sits beside editing only when space permits, then stacks. Wrap action rows. Competitions use semantic compact tables without altering authoritative order or calculating ratings.

Use on-blur/save validation and explicit Publish/Unpublish. No optimistic saved claim. Auth/API errors stay scoped with the accepted credential coordinator; suggested Next route loading/error patterns do not replace credential retirement or GET reconciliation. Missing backend means unavailable, never sample production data.

## Visual verification

Render actual Next pages at1440/1024/768/390px, light/dark. Inspect readable contrast, hierarchy, keyboard focus/order,44px controls, wrapped actions and no overflow. Response fixtures establish visual/source evidence only; deployment acceptance requires owning runtime/gateway.

## Skill application

Existing main-checkout website/.codex/skills/ui-ux-pro-max/SKILL.md read. Required generation used --design-system --persist -p AstraCode --page staff-learning -o website. Next.js routing/loading/errors, React controlled inputs/labels and UX focus/validation/keyboard/responsive searches executed. First landing-oriented output was rejected and regenerated for data-dense workspaces. Existing stack/framework/tokens take precedence over incompatible generic suggestions.
