"""Synthetic provenance is generated ONLY for this enrolled disposable fixture.

Never use this test helper to approve real inventories. Runtime verifier has no
manifest-generation or auto-approval mode.
"""
import copy
import hashlib
import json
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CONTAINER = sys.argv[1]
label = subprocess.check_output(["docker", "--context", "default", "inspect", "--format",
    '{{index .Config.Labels "astracode.disposable.content-tracks"}}', CONTAINER], text=True).strip()
assert label == "true", "not an enrolled disposable fixture"


def sql(owner, query, role="postgres"):
    return subprocess.run(["docker", "--context", "default", "exec", "-i", CONTAINER,
        "psql", "-XqAt", "-v", "ON_ERROR_STOP=1", "-U", role,
        "-d", f"{owner}_inventory_fixture"], input=query, text=True, capture_output=True, check=True).stdout


sql("problem", "CREATE ROLE inventory_reader LOGIN; ALTER ROLE inventory_reader SET default_transaction_read_only=on;")
for owner in ["problem", "submission"]:
    sql(owner, "GRANT CONNECT ON DATABASE " + owner + "_inventory_fixture TO inventory_reader; GRANT USAGE ON SCHEMA public TO inventory_reader; GRANT SELECT ON ALL TABLES IN SCHEMA public TO inventory_reader;")
sql("problem", "INSERT INTO problems(title_slug,title,description,difficulty,time_limit,memory_limit,author_id,deleted_at) SELECT 'inventory-'||n,'Synthetic DSA '||n,'Synthetic','easy',1,128,'synthetic',CASE WHEN n=2 THEN now() END FROM generate_series(1,2) n;")
sql("submission", "INSERT INTO submissions(problem_id,problem_name,user_id,username,language,source_code,status) SELECT n,'Synthetic DSA '||n,'synthetic','synthetic','cpp','synthetic','AC' FROM generate_series(1,2) n;")


def snapshot(owner):
    return sql(owner, (ROOT / "scripts/content-track-inventory" / (owner + ".sql")).read_text(), "inventory_reader")


def digest(raw):
    return hashlib.sha256(raw.encode()).hexdigest()


def fixture_provenance(p, s):
    # Explicit synthetic provenance; deliberately not inferred by the verifier.
    return {"format": 1, "review_reference": "disposable-fixture-independent-owner-review",
        "problem_snapshot_sha256": digest(p), "submission_snapshot_sha256": digest(s),
        "problems": {r["id"]: {"track": "dsa", "evidence": "known synthetic DSA seed"} for r in json.loads(p)["problems"]},
        "associations": [{"problem_id": r["problem_id"], "title_sha256": r["title_sha256"], "track": "dsa", "evidence": "known synthetic DSA history"} for r in json.loads(s)["associations"]]}


with tempfile.TemporaryDirectory(prefix="m103-inventory-") as work:
    directory = Path(work)

    def check(name, p, s, manifest, success, expected=None):
        raw = json.dumps(manifest, sort_keys=True)
        for filename, value in [("problem.json", p), ("submission.json", s), ("provenance.json", raw)]:
            (directory / filename).write_text(value)
        result = subprocess.run([sys.executable, str(ROOT / "scripts/content-track-inventory/verify.py"),
            "--problem", str(directory / "problem.json"), "--submission", str(directory / "submission.json"),
            "--provenance", str(directory / "provenance.json"), "--expected-provenance-sha256", expected or digest(raw)], capture_output=True, text=True)
        assert (result.returncode == 0) == success, (name, result.stdout, result.stderr)
        assert ("PASS:" in result.stdout) if success else ("STOP:" in result.stderr and "Orchestrator" in result.stderr)
        print("PASS inventory case:", name)

    p, s = snapshot("problem"), snapshot("submission")
    assert any(r["soft_deleted"] for r in json.loads(p)["problems"])
    manifest = fixture_provenance(p, s)
    check("compatible DSA including soft-deleted Problem association", p, s, manifest, True)
    check("unverified review digest blocks activation", p, s, manifest, False, "0" * 64)
    missing = copy.deepcopy(manifest); missing["associations"].pop()
    check("missing historical provenance blocks activation", p, s, missing, False)
    unknown = copy.deepcopy(manifest); unknown["problems"]["2"]["track"] = "unknown"
    check("unverified soft-deleted Problem provenance blocks activation", p, s, unknown, False)
    for classification in ["beyond-leetcode", "system-design", None]:
        changed = json.loads(p); changed["problems"][0]["track"] = classification
        changed_raw = json.dumps(changed)
        check("stored unsupported/non-DSA classification blocks activation", changed_raw, s, fixture_provenance(changed_raw, s), False)
    no_check = json.loads(p); no_check["checks_valid"] = False
    no_check_raw = json.dumps(no_check)
    check("missing validated CHECK fence blocks activation", no_check_raw, s, fixture_provenance(no_check_raw, s), False)
    # Import incompatible historical metadata into the disposable Submission DB.
    sql("submission", "INSERT INTO submissions(problem_id,problem_name,user_id,username,language,source_code,status) VALUES(1,'Synthetic imported PREMIUM title','synthetic','synthetic','cpp','synthetic','AC');")
    imported = snapshot("submission")
    check("changed inventory invalidates reviewed snapshots", p, imported, manifest, False)
    premium = fixture_provenance(p, imported)
    for row in premium["associations"]:
        if row["title_sha256"] == hashlib.sha256(b"Synthetic imported PREMIUM title").hexdigest():
            row["track"] = "beyond-leetcode"; row["evidence"] = "synthetic import provenance identifies premium"
    check("imported premium association blocks activation despite DSA Problem CHECK", p, imported, premium, False)
    unverified = copy.deepcopy(premium)
    unverified["associations"] = [r for r in unverified["associations"] if r["track"] == "dsa"]
    check("unknown imported history is not assumed safe", p, imported, unverified, False)
    sql("submission", "INSERT INTO submissions(problem_id,problem_name,user_id,username,language,source_code,status) VALUES(999,'Synthetic orphan','synthetic','synthetic','cpp','synthetic','AC');")
    orphan = snapshot("submission")
    check("unresolved imported identity blocks activation", p, orphan, fixture_provenance(p, orphan), False)
    assert snapshot("problem") == p and snapshot("submission") == orphan, "verification modified inventory"
    # Prove owning exporter credential cannot mutate either database.
    for owner, table in [("problem", "problems"), ("submission", "submissions")]:
        try:
            sql(owner, f"BEGIN READ ONLY; DELETE FROM {table}; COMMIT;", "inventory_reader")
        except subprocess.CalledProcessError as error:
            assert "read-only transaction" in error.stderr
        else:
            raise AssertionError("inventory credential wrote data")
    print("PASS inventory exports are read-only; verifier preserved incompatible history; no activation performed.")
