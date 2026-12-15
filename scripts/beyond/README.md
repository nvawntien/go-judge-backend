# Systems and DSA pilots

Use only the separate local Premium fixture documented in the Premium change.
Run the seed, Premium practice script and Premium browser checkout first. Set
`SOURCES` to the checkout directory containing the five repositories pinned
in `sources.py`. Set `MANIFEST` to a new private file outside the checkout.

```sh
umask 077
python3 -B -m unittest discover -s scripts/beyond
python3 -B scripts/beyond/sources.py "$SOURCES" "$MANIFEST"
python3 -B scripts/cses-local.py "$SOURCES" "$MANIFEST"
python3 -B scripts/beyond-local.py
python3 -B scripts/beyond-readings.py "$SOURCES" "$MANIFEST"
node scripts/beyond-browser.cjs
```

The offline inventory reads pinned Git objects, cross-checks the two checker
lists, validates package limits, contiguous pairs and CRCs, and records file
hashes. It never extracts archives or runs downloaded solutions. Hold any
package with missing or empty outputs for review. Candidate status alone
does not verify a task with Judge or authorize redistribution.

The local CSES importer uses task [1068](https://cses.fi/problemset/task/1068/)
and the pinned CSES-Problems-set collection by ntanthedev. The short adapted
statement credits CSES and retains [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).
Test packages remain private. No bulk publication, production import, or
downloaded reference execution is part of this workflow.

The original Go exercises cover time slices, longest-prefix routing, direct
mapping and idempotent seat reservations. The reading links identify the
pinned works of Pat Morin, CP-Algorithms contributors, the OSTEP authors and
Beej. Only the Quiz contributor eligibility observation is synthetic. Real
owner transactions publish the local Quiz and grade the learner. Reruns use
saved owner IDs and verify the existing submission instead of submitting
again. Resolve an interrupted write against its owner before resuming.
