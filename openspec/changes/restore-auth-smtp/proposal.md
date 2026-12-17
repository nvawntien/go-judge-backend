## Why

S2 Auth has SMTP credentials but cannot reach the configured submission port under default-deny egress. The shared sender needs a bounded staging budget and unmistakable labeling.

## What Changes

- NON-BREAKING Auth transport configuration. Use one verified sender with separate per-slot Secrets, TLS host checks and narrow submission egress.
- Label and limit staging account messages. Keep existing public responses, token storage, endpoints and event contracts.

## Impact

Auth, its Redis admission adapter, shared SMTP dial target selection and S1/S2 operations. No Notification activation or database changes.
