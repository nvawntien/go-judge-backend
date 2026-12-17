# Contest live results — page guidance

Use the existing AstraCode master and rating/Contest page conventions. Installed UI/UX Pro Max design generation, Next.js and UX searches were reapplied during consolidation; no new visual system or redesign.

- Keep compact semantic standings with exact numeric identities/revisions, current-user text and horizontal scrolling contained by the results region.
- Show existing server pending/final states in text; never create ranks, finality, admission or rating from the browser clock.
- Retain last known rows on refresh failure with an explicit warning and retry. One visible pending request/timer; no unavailable-service retry loop or distracting motion.
- Final snapshots stop background updates, including an empty final. Current account/route changes retire stale responses.
- Keep existing keyboard focus, table headers and refresh controls. Ratings compose independently beside this controller; no second table/controller abstraction.

Real staging catalog404 currently blocks an actual two-learner standings demonstration. Existing response-fixture tests are source evidence only.
