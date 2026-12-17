# M0-14 native acceptance — actual run and clock correction

Status: **BLOCKED, 5/8**. One authorized native campaign ran at
`7f3bcd45725e997172dafa9befbe74338f9e4ad6`. It passed 14 current-fixture
prerequisite phases, then failed authorization-retirement clock verification.
Physical retirement, retained restart and the resource window were not reached.
Accepted resource duration and sample count remain **0/0**. Task 5.1 is open,
Task 6.1 pending and Task 6.2 separately gated. No Gate 2 approval is claimed.

## Actual execution and cleanup

The owner confirmed exclusive host priority from **2026-12-07 14:07:16 UTC**
until **17:22:16 UTC**, including preparation and cleanup. The one authorized
`sudo -n modprobe loop` failed because sudo required a password. The owner then
manually loaded the verified matching stock module; the subsequent checks
confirmed `/sys/module/loop` and unchanged native guards. No additional
privileged command or workaround was used.

The actual native command ran **14:13:02.847956–14:22:41.571493 UTC**, exit 1,
under the original measurement lock and unchanged 10,800-second command ceiling.
Its fixture was `m014-native-dcbfd4c0`. Accepted workload artifacts, historical
five-mode results, immutable image and protected shared references were reused;
there was no build, host image load, retagging or Phase C repetition.

All 14 durable receipts from `source-startup` through `collector` passed in this
fixture, including native isolation, rollout, RBAC/admission, mapped App/Judge
sources, operator denials, firewall probes, shared tester listener and browser
use. Both dashboards and authenticated Explore passed, as did cookie denial
after revocation/expiry. The collector verified actual ingestion, rotation and
reconnect, bounded retries/backpressure recovery, exact sample-limit rejection
with healthy source, unknown unavailable observations and fresh recovery.
Actual rotation loss was **18,000/20,060**, backpressure loss **619/16,100**,
and recorded duplicate count zero; this is explicitly not lossless delivery.
`retained-before.json` captured a real historical log row and metric sample,
but there is **no after-restart comparison** in this attempt.

The production Journal transition recorded monitoring `ready` to `retired` and
operator presence `true` to `false` for the same operation. However, the runner
failed before observing the required post-transition HTTP 403. That state
transition alone does **not** pass authoritative access-revocation acceptance.

Independent cleanup passed at **14:24:00.954916 UTC**: owned containers,
network, loop devices and App/Judge cgroups absent; private work removed;
original owner absent; both protected image references unchanged; measurement
lock independently reacquired and released. The exclusive window was released
early at **14:25:26.991570 UTC**. During the 38 recorded passive host samples,
no unrelated guard conflict or reservation was observed. There was no resource
measurement, and no quantitative exclusive-resource acceptance is inferred.

Original command/exit, approval, module observations, host samples, failure,
retained-before capture and independent cleanup are in
[m0-14-native-completion/](m0-14-native-completion/). The complete 178-file
public native archive preserves original bytes, receipts, five screenshots and
diagnostics. [archive-index.json](m0-14-native-completion/archive-index.json)
records every member SHA256 and archive SHA256
`81a613cc2bd4a4f39cd8b8de1ec7604ccf4163190cf2e9aefdab8d11428a1bb9`.
No private work, image archive or credential material is included; no redaction
was needed by the recorded credential-pattern scan. Earlier failed evidence is
preserved separately and unchanged.

## Concrete failure and smallest correction

`native_retirement.verify_closure` compared the complete host and authority
clock dictionaries. Their recorded boot ID and `CLOCK_MONOTONIC` source agreed,
but namespace IDs differed: host `time:[4026531834]`, authority
`time:[4026533250]`. The exact error was
**`AssertionError: Unproven monotonic clock domain`**. The old record contains
no namespace offsets: it cannot retrospectively prove equal clocks or a passing
revocation interval.

Linux namespace clock offsets are relative to the initial time namespace.
Different namespace identities alone therefore do not prove different clock
values. The correction records actual kernel offsets and retains namespace
identities as provenance. See the [Linux time namespace documentation](https://man7.org/linux/man-pages/man7/time_namespaces.7.html).
Crucially, `/proc/self/timens_offsets` describes the namespace for children;
the correction requires active/children namespace equality and stable links
around the read. See [kernel implementation, proc_timens_show_offsets](https://github.com/torvalds/linux/blob/v6.12/kernel/time/namespace.c#L345).

Raw timestamps are compared only when boot identity, monotonic source and
complete typed kernel offset proof agree. Missing, malformed, unequal or
unbound proof fails closed. No inferred zero or offset normalization is used.
The authority proves stable identity around its actual Journal transition;
the host rechecks its identity after observation. Each correlated forward-auth
lease-decision record now carries its clock proof, checked before timestamp
comparisons. Security remains **started + 2 seconds**, observation
**started + 3 seconds**; backend loss, HTTP 404/502 and transport failure still
cannot satisfy authorization denial.

The focused 14-test suite reproduces the recorded namespace mismatch under
old equality and passes with explicitly supplied equal-offset proof. Its test
offsets are synthetic inputs, not a claim about historical runtime offsets.
It also covers wrong boot/source/offset, missing proof, current/children mismatch,
namespace changes during reads and an invalid earlier audit record concealed
by a later valid denial. All prior grant/status/timing negatives remain.
Actual outputs and tested hashes are in
[clock-correction/](m0-14-native-completion/clock-correction/).
Complete offline fixtures: **139 PASS**. Actual hosted-job composition locally:
**93 PASS**. Strict OpenSpec: **14/14 PASS**. These are offline checks; the
corrected actual native revocation and restart remain unverified.

This correction changes fixture clock evidence and adds its regression suite to
the existing hosted job. Production application, release readers, dashboards,
security policy, pins, resource budgets and all quantitative thresholds remain
unchanged. Reader package source stays
`8967a88503a02024f7542b260008d4e4d37ca8d3`; archive SHA256 stays
`796f1f6267799f88d7cc1cb09f89431a0f2253800a8fd72f00e270ebc767da24`.
No rebuild, installation or maintenance merge is implied.

## Remaining execution decision

The successful 14-phase subset and before-retirement capture remain reusable
historical evidence. They cannot become current-fixture resource prerequisites
for a replacement cluster: the unchanged gate requires all 16 receipts from
the same live original owner/fixture. The failed fixture has been cleaned up.

One additional fresh native campaign therefore requires one consolidated owner
decision for its runtime budget and exclusive host window. Proposed bounds stay
unchanged: up to 11,700 seconds total, a 10,800-second native-command ceiling,
cleanup reserve and continuous 1,800-second measurement with all existing
sampling/resource/query/storage thresholds. Reuse exact prepared artifacts;
refresh source preflight and guards, acquire the original lock, run the existing
scenario including real revocation, physical retirement and retained restart,
then independently verify cleanup. No privileged command, rebuild, reconciliation,
five-mode rerun or Phase C repeat is needed by this correction.

No additional native execution has started. Once all mandatory criteria pass,
continue the prepared Task 6.1 matrix/docs and consolidated checks under the
existing strategy. The 43-row handoff drafts remain outside the worktree; they
do not imply completion. M0-13/S2-FU-01–09 failures and deferred obligations,
M1-13 Task 2.6 withheld acceptance and the final canonical S2 gate remain intact.
