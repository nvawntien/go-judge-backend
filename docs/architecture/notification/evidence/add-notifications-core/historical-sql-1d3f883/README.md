# Preserved original SQL evidence

Lossless base64 copies of the seven surviving local text logs from `/tmp/astracode-notification-pg.7tmEQlrl`.
The [manifest](manifest.json) records their SHA256 values. Decode each value in [logs.base64.json](logs.base64.json)
to recover the exact original bytes, including original trailing whitespace. Original files are not normalized. The original [receipt](../owning-sql.json)
and source `1d3f8835b0936c28ca100489fd1b678a68f7d393` remain historical and unchanged.

`receipt.txt` records requested 1container/1CPU/512MiB/300s/tmpfs limits and successful cleanup.
`cleanup.log` contains the removed container identity. Schema and version tests passed at that source;
Goose up/down/up passed. No additional inspection of that removed container is possible now.

**Missing original measurements:** no start/end timestamps for the complete supervisor, monotonic elapsed
duration, or observed Docker resource inspection were retained. SQL test durations and migration timestamps
are not whole-window duration. File mtimes cannot establish it. Do not infer or reconstruct missing measurements.
The earlier receipt declares limits; it does not prove observed cgroup settings or measured five-minute compliance.

This evidence proves neither corrective schema2/harness bytes nor staging/runtime correctness. New SQL
acceptance is pending a fresh separately authorized run. New fixture supervision records actual elapsed time,
observed container resource configuration, source/identity, independent cleanup and overall result even on failure.
