# Corrective native run — original output and lease deadline diagnosis

Result: **BLOCKED**, source `a50750f5e13730d454f1eae7c7a3a3f6d9f650dc`. Window started 2026-12-08 13:18:12.060969 UTC, expiry 14:03:12.060969 UTC. The existing baseline-only runner passed source startup, early clock proof and operator setup. During actual authoritative retirement, requests returned 200 and then 502; no correlated403 acceptance passed. Physical retirement, retained restart and normal-operation observations were not reached. Task5.1 remains open;5/8. No additional runtime was started.

Original CRI output was captured for nine container attempts. All four original monitoring containers report **`workload stopped`**, the launch guard's fail-closed path after permit validation failure, rather than a backend application error. The [lease timeline](m0-14-corrective-native-attempt/lease-timeline.json) correlates exact containerID/PodUID with renewals and original CRI timestamps:

| Component | Last relevant attestation expiry UTC | Guard stop UTC | Observation |
| --- | --- | --- | --- |
| Alloy | 13:21:12.996984 | 13:21:13.124269 | Next successful renewal was13:21:13.098892, already0.102s past prior expiry; renewing cannot revive a guard already closing. |
| VictoriaLogs | 13:21:13.678281 | 13:21:13.920105 | Stop0.242s after expiry, within guard polling/scheduling margin. |
| Grafana | 13:21:14.652502 | 13:21:14.800501 | Stop0.148s after expiry. |
| Prometheus | 13:21:15.609213 | 13:21:15.863396 | Stop0.254s after expiry, approximately the250ms polling interval plus scheduling. |

The concrete runtime failure is shared supervisor closure with missed attestation-bound renewal deadlines. Per-row exception isolation fixed the earlier abort vulnerability, but the remaining serialized renewal cycle consumed peer lease time: the Alloy replacement arrived after its previous attestation expired, and other peers subsequently missed deadlines. Original backend output contains no preceding application fatal/panic explanation for these exits. Exact internal validation error codes were not logged by the guard; individual validation branches beyond the observed expiry gaps are not reconstructed. Earlier historical attempts remain unattributed in their original scope.

The fixture now uses exactly four independent component workers, retaining per-container identity, double inspection, PID namespace, image/config and current storage verification. One slow peer cannot consume another peer's renewal schedule. Five-second attestation bounds, signer cap, launch guard, production code and resource limits remain unchanged. Offline concurrency coverage blocks one worker and verifies another renews before release. No production scheduling change is included.

The private log observer worked, but its root-owned0700 output caused host-side copying and private-work cleanup to fail. This was a fixture ownership defect. The owner corrected access to the exact captured directory; all log hashes were verified, evidence copied and residual private work removed. Both the original UNVERIFIED cleanup and subsequent PASS are preserved. Future capture ownership is transferred only for the fixed observer directory and known output files to the existing fixture owner, preserving0700/0600 permissions and rejecting symlinks.

Independent cleanup finally passed **13:24:36.937271 UTC**; owned containers/network/cgroups/loop devices and private work were absent, both workload references intact, and the lock independently reacquired/released. The window was released immediately at **13:24:45.125360 UTC**. No further runtime is authorized by this result.

The [106-file original-output archive](m0-14-corrective-native-attempt/archive-index.json) SHA256 is `41c505bfc81d0d06d9d27863f51cf6817cfdbeca3d6221078ed4c24288a7738e`. Original recovered CRI files, renewal evidence, authority timeline and cleanup receipts are adjacent. Credential-pattern scan passed before publication; private keys and image archives are excluded. No prior failure was overwritten or relabeled.
