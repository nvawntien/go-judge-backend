## Ownership

Discussion owns posts, immutable review submissions, likes, discussion tags, comments, reports, receipts and outbox. Reuse Problem's decision validation and review transitions through a shared Go package and reuse staff controls. No calls into Problem's database. Auth owns visibility and follow edges. Notification owns preference checks and deduplication. No activity feed or external email.

## Safety

A separate plain-text teaser is an explicitly public field. Never derive previews from body Markdown. Server-owned tag classification applies the strongest selected tag. Premium tags require current membership for writing. Staff inspection is separate from personal posting rights. Anonymous and non-entitled readers see only title, teaser and a navigation reference on premium posts. Search operates only on accessible fields. Never include Markdown, reasons, search text or identities in logs. Render an allowlisted Markdown subset as escaped elements with syntax-highlighted fenced code. No raw HTML.

Serialize claim, decision, hide and interactions against the parent row. Freeze submitted content. A changes request permits a fresh immutable submission linked to that exact decision. A published post is never edited. Actor-scoped commands reject changed payloads. One report per viewer and comment, one active like per viewer and post. Remove only after a report. A removed parent is a tombstone for extant replies.

## Contracts

NON-BREAKING new Discussion routes under /api/v1/discussion, /api/v1/me/discussion and /api/v1/moderation/discussion. Require verified private claims and existing revocation checks. Paginate by 20, sort latest by publication and ID or popular by active likes then latest. New versioned interaction, publication and decision events include stable identifiers only. Reuse Auth user-followed. Coordinate closed Inbox readers before selecting new event intake. Apply forward Goose versions. Disable routes and stop intake before rollback, preserve decisions and delivery receipts.

### HTTP and event inventory

NON-BREAKING GET /api/v1/discussion/posts and GET /api/v1/discussion/posts/{post_id} are guest-safe. Authenticated reads use the parallel /api/v1/me/discussion prefix and GET /history. Staff reads are GET /api/v1/moderation/discussion/queue, /published and /reports. List parameters are q, tag, sort and page. Detail pages paginate comments. Every write uses POST and a UUID command_id. Personal routes under /api/v1/me/discussion accept /posts with title, teaser, body, tags, optional prior_id, and /posts/{post_id}/{like,unlike,comments,reports}. Comments use body and optional parent_id. Reports take comment_id. Staff use /api/v1/moderation/discussion/posts/{post_id}/{claim,decisions,hide,remove}. Decisions carry the existing decision_id, decision and corresponding review feedback fields. Removal takes comment_id. Only a reference receipt is returned.

NON-BREAKING astracode.discussion.events carries CloudEvents astracode.discussion.{approved,changes-requested,rejected,published,liked,commented,replied}.v1 keyed by post_id. Data contains post_id and user_id, plus comment_id on commented or replied. The published event identifies the author for follower fanout. No private feedback text, Markdown, title or teaser. Decision recipients read feedback through history. New DiscussionHandles method on private Auth resolves only visible public profile references via an explicit Discussion workload identity.

BREAKING for closed Notification REST readers. Seven discussion_* Inbox kinds carry an empty reference, no identity and no private content. Deploy readers before enabling intake. The seven event types form one additive post ordering cohort. Notification opts into the discussion schema extension separately from its existing event inventory. The producer maps the internal changes_requested decision to changes-requested on the wire. Existing Inbox readers must recognize new kinds before intake is enabled.
