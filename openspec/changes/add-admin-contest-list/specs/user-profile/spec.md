## ADDED Requirements

### Requirement: Private dedicated avatar bucket and owning-service avatar delivery
Auth avatar object storage SHALL enforce that its configured target bucket is strictly the dedicated `avatars` bucket before checking or creating the bucket, and SHALL NOT apply anonymous bucket policies (`SetBucketPolicy`), keeping the `avatars` bucket private under least-privilege runtime credentials. Auth SHALL store uploaded avatar references under `/api/v1/avatars/users/{user_id}/{filename}` and expose a public read-only `GET /api/v1/avatars/users/{user_id}/{filename}` endpoint that streams the image with `X-Content-Type-Options: nosniff` only when `{user_id}` is a canonical non-zero UUID of an active, non-suspended account whose current `avatar_object_key` matches `users/{user_id}/{filename}`.

#### Scenario: Active account avatar is retrieved through Auth gateway endpoint
- **WHEN** a viewer requests `GET /api/v1/avatars/users/{user_id}/{filename}` matching an active, non-suspended account's current uploaded avatar
- **THEN** Auth reads the object from the private `avatars` bucket using its scoped storage credentials and returns the image with its verified MIME type

#### Scenario: Stale, suspended or non-avatar bucket access is rejected
- **WHEN** a request specifies a replaced avatar filename, an inactive or suspended account, a malformed path, or Auth is configured with any bucket name other than `avatars`
- **THEN** the HTTP read returns `404` without exposing object contents, and non-`avatars` bucket initialization fails closed before any storage call
