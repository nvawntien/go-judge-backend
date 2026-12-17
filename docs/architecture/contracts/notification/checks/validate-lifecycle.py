#!/usr/bin/env python3
"""Reusable lifecycle/accounting audit; no remote approval inference."""
from repository import load_repository,validate_accounting,validate_review_coverage
from lifecycle import validate_program
model,_=load_repository()
count=validate_program(model);scenarios=validate_accounting(model);validate_review_coverage(model)
print(f'PASS lifecycle: 8 children/{count} tasks, unique ownership/{scenarios} scenarios, dependencies/evidence/contract/ADR/F-READY consistency')
print('Owner must actually verify hosted review/merge/staging evidence; this deterministic audit validates recorded structure and consistency only')
