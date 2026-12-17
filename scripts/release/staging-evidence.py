"""Assemble bounded acceptance from operator observations after functional verification."""
import argparse
from datetime import datetime, timezone
import json
from pathlib import Path
from cluster_check import applications, client, runtime

from policy import digest
from production import SNAPSHOT, require, validate_evidence
from promote_gitops import snapshot

APPS = ("astracode-staging", "astracode-staging-notification")


def collect(selection, observations, kube):
    snaps = snapshot(selection)
    release = json.loads(snaps["release.json"])
    apps = applications(kube, "staging")
    observed = apps[APPS[0]]["revision"]
    require(snapshot(observed) == snaps, "observed snapshot differs")
    running = runtime(kube, release)
    require(observations["selection"] == selection and observations["observed"] == observed
            and observations["bundle"] == release["bundle"], "fixture results belong to another selection")
    data = dict(selection=selection, observed=observed, applications=apps, running=running,
                hooks=observations["hooks"], release=release, verified_at=observations["verified_at"],
                snapshots={n:digest(b) for n,b in snaps.items()}, profile=observations["profile"],
                limitations=observations["limitations"], checks=observations["checks"])
    validate_evidence(data, selection, snaps, observed, datetime.now(timezone.utc))
    return data


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument("selection")
    parser.add_argument("observations",type=Path)
    parser.add_argument("--context",required=True)
    parser.add_argument("--cluster-uid",required=True)
    args=parser.parse_args()
    kube = client(args.context, args.cluster_uid)
    print(json.dumps(collect(args.selection,json.loads(args.observations.read_text()),kube),sort_keys=True))


if __name__ == "__main__":
    main()
