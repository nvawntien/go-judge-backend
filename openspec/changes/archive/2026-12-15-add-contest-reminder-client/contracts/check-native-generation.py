#!/usr/bin/env python3
"""Compile exact approved r2 bytes on a permitted executor before committing outputs."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[4]
SOURCE = Path("proto/contest/v1/reminder_authorization.proto")
EXPECTED = "08309cdfcc07e4959ccb30bda488a685155a23143a4a947029f096047c23a383"


def run(args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--protoc", required=True)
    parser.add_argument("--output", required=True)
    args = parser.parse_args()
    compiler = Path(args.protoc).resolve()
    output = Path(args.output).resolve()
    if output.exists():
        raise SystemExit("generation output must be a fresh directory")
    if hashlib.sha256((ROOT / SOURCE).read_bytes()).hexdigest() != EXPECTED:
        raise SystemExit("approved native source hash mismatch")
    candidate = ROOT / "openspec/changes/add-contest-reminder-client/contracts/reminder-authorization-r2.candidate.proto"
    if candidate.read_bytes() != (ROOT / SOURCE).read_bytes():
        raise SystemExit("promoted source differs from the reviewed artifact")
    for command, expected in [
        ([str(compiler), "--version"], "libprotoc 36.1"),
        (["protoc-gen-go", "--version"], "protoc-gen-go v1.36.11"),
        (["protoc-gen-go-grpc", "--version"], "protoc-gen-go-grpc 1.6.2"),
        (["go", "env", "GOVERSION"], "go1.25.8"),
    ]:
        if subprocess.check_output(command, text=True).strip() != expected:
            raise SystemExit("unpinned generation tool")
    with tempfile.TemporaryDirectory(prefix="reminder-native-generation-") as folder:
        snapshots = []
        directories = []
        for name in ["first", "second"]:
            directory = Path(folder) / name
            directory.mkdir()
            run([
                str(compiler), "-I", str(ROOT),
                "-I", str(compiler.parent.parent / "include"),
                "--go_out=" + str(directory), "--go_opt=module=go-judge-system",
                "--go-grpc_out=" + str(directory), "--go-grpc_opt=module=go-judge-system",
                str(SOURCE),
            ], cwd=ROOT)
            files = sorted(directory.rglob("*.go"))
            if len(files) != 2:
                raise SystemExit("unexpected generated file inventory")
            snapshots.append({str(p.relative_to(directory)): p.read_bytes() for p in files})
            directories.append(directory)
        if snapshots[0] != snapshots[1]:
            raise SystemExit("native generation is not reproducible")
        for name, data in snapshots[0].items():
            committed = ROOT / name
            if not committed.is_file() or committed.read_bytes() != data:
                raise SystemExit("committed native output differs from pinned generation: " + name)
        env = dict(os.environ, GOTOOLCHAIN="local", GOWORK="off")
        files = [str(p) for p in sorted(directories[0].rglob("*.go"))]
        run(["go", "test", "-mod=readonly", *files], cwd=ROOT / "pkg", env=env)
        shutil.copytree(directories[0], output)
        for name, data in sorted(snapshots[0].items()):
            print(hashlib.sha256(data).hexdigest(), name)
    print("PASS exact r2 source, pinned tools, repeated byte equality and generated Go compile")


if __name__ == "__main__":
    main()
