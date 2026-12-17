## Why
Learning persistence and a confirmed HTTP contract now exist, but learners cannot discover or read roadmaps through the website.

## What Changes
- Add Library catalog, roadmap and node reading pages with follow and server-confirmed reading progress.
- Add signed-in Continue Learning to the existing home and reuse existing Auth, envelope client, safe RichText, layouts and styling.
- Preserve Guest/personal endpoint separation, account/route retirement, safe unavailable/locked states and server-owned completion.

## Capabilities
### New Capabilities
- `learning-website`: discoverable learner roadmap and reading journeys.
### Modified Capabilities
None.

## Impact
NON-BREAKING consumption of Codex4 PR15145873510 OpenAPI. Frontend files only; no gateway, backend, schema, flag or environment change. Practice facts and staff authoring remain owned dependencies; no fake practice links/IDs or completion endpoint.
