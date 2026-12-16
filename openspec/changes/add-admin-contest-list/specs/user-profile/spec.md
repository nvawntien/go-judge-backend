## ADDED Requirements

### Requirement: Dedicated public-avatar bucket read policy isolation
Auth avatar object storage SHALL enforce that its configured target bucket is strictly the dedicated `avatars` bucket before checking, creating or updating any bucket policy. For the dedicated `avatars` bucket only, it SHALL apply a bucket policy granting anonymous `s3:GetObject` strictly on `arn:aws:s3:::avatars/users/*` without `s3:ListBucket` or anonymous write/delete permissions. Any non-`avatars` bucket configuration SHALL be rejected before mutating bucket state.

#### Scenario: Dedicated avatars bucket receives narrow object-read policy
- **WHEN** Auth initializes or ensures storage against the `avatars` bucket
- **THEN** the applied policy grants anonymous `s3:GetObject` only on `arn:aws:s3:::avatars/users/*` so uploaded profile avatars can be retrieved by exact object URL without enabling bucket listing

#### Scenario: Non-avatar bucket configuration is rejected without policy mutation
- **WHEN** Auth avatar storage is configured with any bucket name other than `avatars`, such as a private `testcases` bucket
- **THEN** initialization and bucket setup fail closed before any `MakeBucket` or `SetBucketPolicy` call is issued
