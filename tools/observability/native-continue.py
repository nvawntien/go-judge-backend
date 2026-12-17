#!/usr/bin/env python3
"""Inspect an interrupted historical run; never manufacture execution provenance.

The old orphan-adoption path had no original owner/collector exit records. New
runs use native-acceptance's durable supervisor and clean up on interruption.
An independently authorized recovery design would be needed for owner adoption.
"""
import argparse,json
from pathlib import Path
from native_retirement import classify


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output',type=Path,required=True)
    # Retain the old CLI solely so existing invocations fail closed clearly.
    parser.add_argument('--attachment',type=Path,required=True)
    parser.add_argument('--browser-module',required=True)
    parser.add_argument('--browser-executable',required=True)
    args=parser.parse_args()
    attached=json.loads(args.attachment.read_text())
    timeline=args.output/'continuation-request-timeline.json'
    rows=json.loads(timeline.read_text()) if timeline.exists() else []
    print(json.dumps(dict(status='BLOCKED',fixture=attached.get('fixture'),
        observations=[dict(status=r.get('status'),classification=classify(r.get('status'))) for r in rows],
        resource_gate='CLOSED',reason='Historical artifact revalidation cannot replace original supervised execution; automatic orphan adoption disabled')))
    return 1

if __name__=='__main__':raise SystemExit(main())
