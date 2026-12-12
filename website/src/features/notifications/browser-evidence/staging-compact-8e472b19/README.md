# Compact Notification Center on staging

Chromium ran against the actual public staging site on the combined #212 HTTP/Realtime and #213 compact UI release. Normal User and Moderator sessions used the live gateway and Notification backend. The screenshots are cropped to the empty Notification Center and contain no account, session or ticket data.

| Release evidence | Exact value |
| --- | --- |
| Merged source | `8e472b19647b876096da25ca567f33319794d73e` |
| Canonical publication | [48996321716](https://github.com/nvawntien/astracode/actions/runs/48996321716) |
| Release receipt | `sha256:bee95f484b41d507a0062e1464d825db1f3e0f7150df153779e1c7c16977d17b` |
| Staging selection | [48997625184](https://github.com/nvawntien/astracode/actions/runs/48997625184) at `5fde35683a7a5c5d9d8c409e9f2e4ab77bcdeb2a` |
| Actual Argo revision | `e68efe8c87e61499f9fcd033c8cd69fa4d3a930f` with the same image selection |
| Actual Ready website image | `sha256:4dc098a41d7758f5bc09ea792b6af5773e915514503bd23d1b87a0cfb3ddb022` |
| Actual Ready Notification image | `sha256:f869e74fbda444dc52e121fa9b7baa91ef96209e2788b874a189c5921f77ee6d` |

[Platform readback](https://github.com/nvawntien/astracode/issues/94#issuecomment-7655631415) matched the verified canonical release receipt to the ready Pod image IDs and live ConfigMap.

| Viewport | User light | User dark | Moderator light | Moderator dark |
| --- | --- | --- | --- | --- |
| 1440px | [Screenshot](user-1440-light.png) | [Screenshot](user-1440-dark.png) | [Screenshot](moderator-1440-light.png) | [Screenshot](moderator-1440-dark.png) |
| 1024px | [Screenshot](user-1024-light.png) | [Screenshot](user-1024-dark.png) | [Screenshot](moderator-1024-light.png) | [Screenshot](moderator-1024-dark.png) |
| 768px | [Screenshot](user-768-light.png) | [Screenshot](user-768-dark.png) | [Screenshot](moderator-768-light.png) | [Screenshot](moderator-768-dark.png) |
| 390px | [Screenshot](user-390-light.png) | [Screenshot](user-390-dark.png) | [Screenshot](moderator-390-light.png) | [Screenshot](moderator-390-dark.png) |
| 375px | [Screenshot](user-375-light.png) | [Screenshot](user-375-dark.png) | [Screenshot](moderator-375-light.png) | [Screenshot](moderator-375-dark.png) |

The panel measured 416px at 1440, 1024 and 768px, 366px at 390px and 351px at 375px. Both mobile widths kept 12px gutters and every viewport remained free of horizontal overflow. Normal login, identity, empty Inbox, authoritative unread count, ticket, real SSE snapshot and logout passed for both roles. After logout, identity and Notification unread endpoints returned 401. The Moderator signed in after the User signed out in the same browser context.

Keyboard opening, visible Tab focus, Escape dismissal and restoration to the bell passed from the normal loaded panel for both accounts. [User focus screenshot](user-keyboard-focus.png) · [Moderator focus screenshot](moderator-keyboard-focus.png)

Taking Chromium offline exposed the deployed [network-unavailable state](user-network-unavailable.png). Restoring connectivity and selecting Retry produced a live no-store Inbox response and cleared the error. Retry removed its focused button and left focus on the document body, so Escape closed the panel without restoring bell focus in that path. This reproduced on the deployed image. No backend outage was induced. A separate Chromium test closed only its own TCP tunnel to the real staging host. HTTPS stayed end-to-end. The application requested a different live ticket, reopened SSE, and received a real snapshot. An authenticated read request for an absent item returned 404. [Sanitized reconnect result](reconnect.log).

[Sanitized Chromium result](chromium.log). The authorized genuine moderation event, successful read persistence, event-correlated reconnect, replay and populated account isolation remain open. The observed User had zero Accepted submissions in the normal account history.
