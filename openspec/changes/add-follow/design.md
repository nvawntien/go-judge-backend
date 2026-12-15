## Decisions
Use Auth UUIDs, a unique directed edge and deterministic row locks for the two accounts. Validate both active and unsuspended inside the write transaction. Duplicate PUT and DELETE requests converge. A new edge has a fresh event identity, including after an intervening removal. Roll back if enqueue fails. No event on removal. Return only exact active public handles, with cursor pagination sorted in byte order and a maximum of 20 rows.

## Contracts
NON-BREAKING authenticated GET, PUT and DELETE /api/v1/me/following/{username} read, create or remove the viewer edge. Public GET /api/v1/users/{username}/connections accepts direction followers or following and an optional exclusive after handle. The viewer is derived only from trusted claims. Return no private user metadata.

NON-BREAKING astracode.auth.user-followed.v1 via astracode.auth.events uses the recipient UUID as subject and key. The payload carries only user_id and follower_id. Persist an immutable outbox fact and publication in the edge transaction and deduplicate on event identity. Delivery remains separate from follow state and has no external email effect.

Auth opt-in schema 5 follows schema 4. Roll forward only. Keep the older schema profile with routes disabled until selection.

BREAKING for closed readers of listMyNotifications. Adopt notification-rest-r2 in the website before enabling the consumer. Once a follow item exists, roll forward with a compatible reader even if intake is later disabled. Inbox kind user_followed has an empty reference and no reason or actor fields. Link to the viewer's profile so only current visible handles can be discovered. The existing Notification group adds the Auth topic under schema 7 and NOTIFICATION_ENABLE_FOLLOW=true with TLS and moderation. Follow has no worker for external delivery. New isolated deployments use AUTH_FOLLOW_ENABLED=true, the social gateway profile and NEXT_PUBLIC_FOLLOW_ENABLED=true. Leave selectors off until all owners, reader compatibility and ACLs are ready.

## Managed rollout
BREAKING for v7-only release readers. S2 v8 keeps the existing six migration owners and 20 images. Activate Auth 5 and Notification 7 together with Contest 3 only from verified v7 prefixes or an exact retry. Require the compatible website reader before opening Follow traffic. Bind only Auth to kafka-auth-tls and grant literal Auth publish and Notification read on astracode.auth.events. Keep existing groups and network isolation. No relay recovery actions for runtime. Preserve the GitOps selection hold and require forward recovery.
