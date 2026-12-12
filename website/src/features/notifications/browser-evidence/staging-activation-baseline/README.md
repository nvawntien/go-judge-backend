# Staging activation baseline

These Chromium screenshots show the actual AstraCode staging website after publisher activation in [PR #211](https://github.com/nvawntien/astracode/pull/211). The selected source was `ea9faef301d3a2c3cfd6d4524b3284d1055e0fee` at GitOps revision `fed95329d9eb941a5daa3287c54cb376d9f72362`. The selected website digest was `sha256:c58e04975ed18ca9b850a7235e2146f3d21ecd911c2f480a6d55b06abef317d8`. Actual live browser behavior was verified independently of that desired image record.

- [User light](user-1440-light.png) and [User dark](user-1440-dark.png)
- [Moderator light](moderator-1440-light.png) and [Moderator dark](moderator-1440-dark.png)

Normal User and Moderator login and identity passed. The browser opened the empty Inbox and observed successful Inbox, unread count, ticket and SSE snapshot responses. Logout retired the session and the identity endpoint returned 401. Screenshots are cropped to the empty Inbox dialog.

This is the activation baseline before the compact UI from [PR #213](https://github.com/nvawntien/astracode/pull/213). The final UI digest, responsive acceptance and the genuine moderation, read persistence, reconnect, replay and populated cross-account witness remain open.
