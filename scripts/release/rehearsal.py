"""Protected operator's pre-merge S3 packager. No Azure or canonical catalog access."""

import argparse
import json
import os
from pathlib import Path
import tempfile

from build import build, output
from catalog import github, registry
from policy import Refused, canonical, rehearsal_evidence


def main(args):
    if output("git", "rev-parse", "HEAD", cwd=args.source) != args.reviewed_source:
        raise Refused("checkout differs from the owner-reviewed S3 candidate")
    run = github("actions/runs/" + str(args.run))
    jobs = []
    for page in range(1, 21):
        batch = github(
            f"actions/runs/{args.run}/attempts/{run['run_attempt']}/jobs?per_page=100&page={page}"
        )["jobs"]
        jobs.extend(batch)
        if len(batch) < 100:
            break
    else:
        raise Refused("unexpected check count")
    ci = rehearsal_evidence(
        run, jobs, args.reviewed_source, os.environ["GITHUB_REPOSITORY"],args.contract_version
    )
    executor_record = (
        json.loads(args.executor_receipt.read_text()) if args.executor_receipt else None
    )
    os.environ["GITHUB_RUN_ID"], os.environ["GITHUB_RUN_ATTEMPT"] = (
        ci["run"],
        ci["attempt"],
    )
    with tempfile.TemporaryDirectory() as tmp:
        record = build(
            args.source,
            "rehearsal",
            ci,
            dict(source=args.reviewed_source, rehearsal=True),
            os.environ["GITHUB_REPOSITORY"].lower() + "/rehearsal",
            Path(tmp),
            executor_record=executor_record,
            executor_source=args.reviewed_executor_source,
            archive=args.minio_archive,
        )
        registry("rehearsal").publish(record, archive=args.minio_archive)
        args.output.write_bytes(canonical(record))
    print("Verified rehearsal-only bundle " + record["bundle"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--contract-version",type=int,choices=(1,2,3),default=1)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--reviewed-source", required=True)
    parser.add_argument("--run", type=int, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--executor-receipt", type=Path)
    parser.add_argument("--reviewed-executor-source")
    parser.add_argument("--minio-archive", type=Path)
    main(parser.parse_args())
