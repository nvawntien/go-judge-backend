# Contest rating results and history

Uses the single AstraCode master guidance introduced by staff PR164; existing globals/components remain authoritative even before that documentation merges. Installed ui-ux-pro-max design generation, Next.js and UX searches were executed for this feature. Generated data-dense guidance maps to the existing violet theme, Instrument Sans/JetBrains Mono, spacing and buttons; marketing hero/CTA patterns are not appropriate here.

- Results show compact semantic tables/captions, canonical participant links and right-aligned tabular old/change/new values. Preserve public row order; never sort by eligible rating rank or calculate ratings.
- Loading/pending/applied/empty/unavailable are text states. Signed deltas and labels accompany green/red; zero has no implied gain/loss.
- History is an explicit paginated table and current authoritative value, not a fabricated chart or1500 fallback. No new chart dependency.
- Tables have bounded horizontal scrolling, visible focus, captions/column headers and native44px navigation. Exact IDs wrap; page-width overflow is forbidden.
- Use existing ErrorState/EmptyState/AppShell/Profile panel semantics; scope private data through existing Auth-bound source/coordinator and remove retired/hidden data.
- Verify1440/1024/768/390 in light/dark with actual local rendering; fixture screenshots are not backend acceptance.
