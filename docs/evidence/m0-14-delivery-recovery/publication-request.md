# Exact-source fallback publication — owner authorized and executed once

Historical request, explicitly approved by the owner and completed as attempt2:
**one** adopt-or-publish execution for canonical V1 source
`0855e6bb8cf66af1484294952048c0170c427dc7`, the actual develop merge of PR93.
No VM startup, staging dispatch, host installation or deployment is included.

The full canonical caller inventory has only two successful publication jobs:
the old schema1/1/1 V1 and the accepted schema1/2/1 V2. The original0855 run
`47650595178` succeeded in verification but **skipped publication** and has no
canonical release artifact. The earliest successful reconciler was a synthetic
receipt probe, with discovery/candidate/publication skipped. Source0855 has no
verified compatible receipt in this inventory. S4 receipt absence remains
unverified with the local restricted identity; absence is not fabricated.

## Proposed execution under fresh approval

1. Read back unchanged protected main
   `ec92d937f024acf8a7858a2a72ab4a3fcb72edbb`, original run/source/push/develop
   identity, no competing publisher, and both existing enable flagsfalse.
2. Temporarily set only `M013_PUBLICATION_ENABLED=true`. Leave deliveryfalse.
   Rerun **all jobs** of original push run47650595178 once, using
   `gh run rerun 47650595178 --repo nvawntien/astracode` without `--failed` or a
   job ID. This retains the original event/ref/source while resolving the
   reusable `release-candidate.yml@main` through the compatible main reader.
   [GitHub rerun semantics](https://docs.github.com/en/actions/reference/workflows-and-actions/reusing-workflow-configurations)
   and [original event identity](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs).
   Read actual referenced-workflow SHA/run attempt before accepting output.
3. Require all exact-source verification and strict OpenSpec jobs to succeed.
   Use the existing protected `canonical-publication` Environment; approval
   must be explicitly covered by the owner's publication decision. No approval
   is implied by this preparation record and no formal review is fabricated.
4. Existing `catalog.py prepare` first verifies/adopts a receipt if present;
   otherwise resolves unique merged-develop provenance and builds only the exact
   source through the existing publisher. No bulk `discover`/reconcile and no
   source-tag substitution. Preserve conditional receipt creation and full
   image/bundle verification. The existing executor Environment configuration
   selects old sourcea72fb5ba40162e6bdba34276846125b90d73c131 and digest
   `sha256:203df472ee2db09f46b1c8f90085e0bb52aa0c998565d7c84bb509c22d4f6f0e`;
   byte-identical executor inputs were verified offline. Do not rebuild it.
5. Verify actual strict V1 envelope/source/receipt/bundle, all13 exact images,
   owning versions1/2/1, every SQL hash, version marker and catalog fingerprint
   against `source-compatibility.json`. Verify S2 configuration digest
   `sha256:eb92ff19386d5d0ade733497d01e7736575ec5481303f92d7c2ff07c6d92f8fd`,
   public dependency pins and reused executor. Read back the actual S4 receipt
   and OCI descriptors using the existing authorized publisher, recording bytes,
   digest, immutable origin and CI/run attempt. No fake receipt or verified
   runtime history is generated. Restore publicationfalse on every exit and
   independently read back both flagsfalse. No automatic retry after invocation.

## Why approval is needed

This is a new canonical publication, explicitly excluded from the preparation
directive. The bundle, receipt hash and built application image digests cannot
be supplied truthfully before the protected publisher runs. They remain null in
the offline proof. The current candidate V2 stays unchanged; no republication.

After actual publication verification, freeze those real identities for a
focused independent review of the forward-fallback binding and the **single**
consolidated S2 operating request. Do not start the pair while this dependency is
unresolved. No authority to merge the new host correction is inferred here.

## Actual disposition

Executed once; run47650595178/attempt2 PASS (21 successes/two intentional skips).
Actual bundle `sha256:b79f0f041eb1a6d86015d546371cdd552c5c381e4a2ea63bfd9b040fecd3ad78`;
receipt SHA256 `828a29223ad0b12dd8d6e671588f49796ca9958cc0602b4d2dec8eefaf997955`.
See publisher-provenance.json and bridge-publication-verification.json. The
publisher acknowledged conditional S4 creation; independent post-write S4 GET
was not performed by the existing workflow and is not claimed. Actual App
managed-reader retrieval remains live pre-admission. Both flagsfalse verified.
No further publication or startup is authorized by this historical approval.
