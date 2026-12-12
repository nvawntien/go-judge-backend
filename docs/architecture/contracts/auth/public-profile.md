# Public profile identity — NON-BREAKING additive response

Approved by the Orchestrator for this release;decision recorded in
[Issue1297645648465](https://github.com/nvawntien/astracode/issues/129#issuecomment-7645648465).
Owning change: `expose-public-profile-identity`,MODIFIED user-profile requirement.

Existing GET `/api/v1/users/{username}/profile` keeps the existing success/error
HTTP/envelope `{status,code,msg,data}` and current Auth eligibility. ONLY successful
active/non-suspended publicly visible profiles add required `data.id`:canonical
lowercase hyphenated nonzero UUID string from the resolved owning account.

All current public fields remain. Email,role,activation/suspension flags,password,
tokens,private avatar object keys and other private data remain excluded. Missing,
inactive,unverified,suspended/hidden accounts return the same existing not-found
without profile data or ID. Source failure/malformed stored identity produces the
existing sanitized internal error,no partial profile. No route or endpoint added;
search/discovery/statistics DTOs and session/JWT/authentication stay unchanged.

The UUID is a public resource identifier,NEVER an authentication credential or
an authorization grant. Browser identity/header/body fields cannot select it;
Auth's resolved account owns the value. Codex3 consumes `profile.id` for existing
Contest rating/profile history endpoints on `/u/{username}`. Those endpoints
independently recheck current Auth visibility EVERY read;profile success does not
grant ongoing rating access. Preserve actual unavailable503 vs visible unrated1500. Existing profile.rating is
unchanged legacy data;it is not a fallback for an unavailable Contest rating.

No migration,env variable,feature flag,secret,service,proto/event,gateway or
deployment change. Normal source review/required CI applies before integration.
