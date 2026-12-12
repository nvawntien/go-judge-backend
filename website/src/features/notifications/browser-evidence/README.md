# Notification Center browser evidence

Implementation [cb2074e4](https://github.com/nvawntien/astracode/commit/cb2074e4844d6dd7be5df43d7ecfc32d1747d2a8). Baseline [d0bd9de1](https://github.com/nvawntien/astracode/commit/d0bd9de1913b472dbd0b5c20038f27ec70bf17fd). Chromium ran the actual Next.js website with local synthetic API and SSE responses. The enabled captures use the production build of the exact implementation commit.

## Screenshots

| Viewport | Develop baseline | Light | Dark |
| --- | --- | --- | --- |
| 1440px | [Before](before-1440.png) | [After](after-1440-light.png) | [After](after-1440-dark.png) |
| 1024px | [Before](before-1024.png) | [After](after-1024-light.png) | [After](after-1024-dark.png) |
| 768px | [Before](before-768.png) | [After](after-768-light.png) | [After](after-768-dark.png) |
| 390px | [Before](before-390.png) | [After](after-390-light.png) | [After](after-390-dark.png) |
| 375px |  | [After](after-375-light.png) | [After](after-375-dark.png) |

- [Loading](after-loading.png), [empty](after-empty.png), [service unavailable](after-error.png), and [network retry](after-network.png)
- [Marking an item as read](after-pending.png), [loading another page](after-loading-more.png), and [reconnecting](after-reconnecting.png)
- [Disabled runtime](after-disabled-1440-light.png) and [the second account after signing out](after-account-switch.png)

The baseline panel measured 840px on desktop and extended 114px and 98px past the left edge at 768px and 390px. The revised panel measured 416px on desktop and 366px at 390px, with 12px mobile gutters and no viewport overflow. Both themes passed checks for the unread title, unread status, read body, and badge text contrast. The lowest measured ratio across those samples was 5.70:1. The error heading uses the normal text token on the semantic error surface.

Keyboard checks covered Tab, visible focus, Escape, focus restoration to the bell, retaining focus during and after a read, and scrolling the Inbox region with End. Chromium exercised Retry, the authoritative unread count after read, pagination, a reconnect using a new ticket, reduced-motion loading, disabled state, and normal sign-out/sign-in using two synthetic accounts. Unauthorized responses and late/retired-scope replies are also covered by the Notification tests. No real staging event was used in these captures.

## UI/UX Pro Max

Installed skill at `/home/vantien/Projects/go/go-judge-system/website/.codex/skills/ui-ux-pro-max/SKILL.md`. Read the complete skill, including the workflow, implementation guidance and pre-delivery checklist. Used AstraCode’s existing `website/design-system/astracode/MASTER.md` as the source for colors, Instrument Sans, spacing, components and theme tokens.

The data-dense dashboard guidance translated into one title and unread count, flat compact rows, a fixed desktop width and bounded scrolling. Existing violet and semantic status colors mark unread content and notification categories. Visible read/unread labels and accessible action names supplement color. The mobile panel gets viewport gutters, 44px controls, and a dynamic height bound. Restoring focus, avoiding a modal keyboard trap, respecting reduced motion, using explicit recovery states and retaining one scoped controller follow the React and UX searches. The generated marketing layout, palette and fonts were irrelevant to the embedded center.

Commands executed with `search` set to the installed skill’s `scripts/search.py`:

```sh
python3 "$search" 'education developer platform SaaS dashboard notification center data-dense compact productivity' --design-system --persist -p AstraCode --page notification-center -o /tmp/astracode-codex14-evidence
python3 "$search" 'developer platform data dense dashboard' --domain product -n 4
python3 "$search" 'notification dropdown focus state accessibility' --stack react -n 4
python3 "$search" 'client state loading error accessible layout' --stack nextjs -n 4
python3 "$search" 'notification dropdown dashboard realtime notification center' --domain ux -n 4
python3 "$search" 'dropdown popup menu' --domain web -n 4
python3 "$search" 'responsive mobile dropdown overflow layout' --domain ux -n 4
python3 "$search" 'accessibility modal focus keyboard screen reader touch target' --domain ux -n 4
python3 "$search" 'interaction feedback loading empty pending error recovery retry' --domain ux -n 4
python3 "$search" 'read unread status realtime connectivity notification batching' --domain ux -n 4
python3 "$search" 'realtime status connection notification' --domain ux -n 4
python3 "$search" 'contrast reduced motion' --domain ux -n 4
```

The broad notification/dropdown searches returned zero records. The narrower focus, responsive, feedback and realtime searches returned applicable guidance. The visual review used the checklist for semantic icons, readable text, hover and focus, keyboard order, light/dark contrast, edge spacing, responsive overflow and motion.

## Source verification

- Standard `make test-quick` and `make test` passed. The latter includes all 918 frontend tests in 48 files, TypeScript, the production build, Go checks, Compose and strict OpenSpec validation of all 40 items.
- A separate `NEXT_PUBLIC_NOTIFICATIONS_ENABLED=true npm run build` passed and served the production-build fixture screenshots above.
- ESLint passed with six existing warnings. Prettier passed for the Notification feature files and tooling/test gate. The full website formatting check reproduces the same 49 files on baseline develop and on this candidate.
- Forcing the activation flag across the whole unit-test process hits pre-existing unrelated mocks without the Notification credential source. The baseline reproduced this in the submission-page suite. The standard suite and enabled browser build use separate commands.
- [Responsive and contrast measurements](browser-production.log) and [account isolation run](browser-account-production.log) are from Chromium fixture runs. Staging activation and the real producer-to-Inbox witness are tracked in [Issue #96](https://github.com/nvawntien/astracode/issues/96) and [Issue #94](https://github.com/nvawntien/astracode/issues/94).
