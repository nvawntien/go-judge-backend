"""Rehearse the smallest Quiz staging profile without publishing or selecting it."""
from pathlib import Path
import subprocess
import tempfile

import yaml

import build
import gitops
import quiz
from policy import Refused


def rehearse(root, source):
    # The caller provides an isolated source export. Do not write the checkout.
    if (root / ".git").exists():
        raise Refused("Quiz rehearsal requires a disposable source export")
    with tempfile.TemporaryDirectory() as directory:
        subprocess.run(["python3", "envoy/generate.py", "--notifications", "--membership",
                        "--quiz-moderation", "--output-dir", directory], cwd=root, check=True)
        generated = (Path(directory) / "envoy.prod.yaml").read_bytes()
    path = root / quiz.BOOTSTRAP
    if not path.exists():
        with path.open("xb") as output:
            output.write(generated)
    if not quiz.selected(root) or path.read_bytes() != generated:
        raise Refused("candidate differs from the generator")
    bound = build.render_bound(root, "staging", "s2", source, moderation=True)
    files, = [obj["data"] for obj in yaml.safe_load_all(bound)
              if obj["kind"] == "ConfigMap" and "envoy.yaml" in obj.get("data", {})]
    quiz.check_gateway(root, source, files)
    # Replace only the bound files. Offline images remain placeholders.
    snapshot = gitops.render(root, {
        "apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization",
        "resources": ["../../overlays/staging"],
        "components": ["../../components/on-demand", quiz.COMPONENT],
        "configMapGenerator": [{"name": "envoy-config", "namespace": "astracode-app",
                                "behavior": "replace",
                                "literals": [k + "=" + v for k, v in sorted(files.items())]}],
    })
    core, optional = gitops.split_snapshot(snapshot)
    quiz.check_snapshot(root, source, core, optional)
    return files


if __name__ == "__main__":
    root = Path(__file__).resolve().parents[2]
    sha = build.output("git", "rev-parse", "HEAD", cwd=root)
    with tempfile.TemporaryDirectory() as temp:
        rehearse(build.source_tree(root, sha, Path(temp)), sha)
    print("Offline Quiz rehearsal passed", sha, quiz.VERSIONS, quiz.website_args("canonical", "website", True))
    print("Managed readiness unverified. No publication, selection or deployment.")
