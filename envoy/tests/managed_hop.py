"""Local data-plane equivalent of base/ingress.yaml, using its TLS/lease policy.

File-provider configuration substitutes for Kubernetes CRD discovery; this tests
actual Traefik HTTP forwarding/private peer classification, not a live cluster.
"""
from pathlib import Path
import json
import socket
import shutil
import ssl
import subprocess
import time
import yaml

# K3s v1.35.10+k3s1 manifests/traefik.yaml selects this exact amd64 image.
TRAEFIK_IMAGE = "rancher/mirrored-library-traefik@sha256:10cc4f33663c9d71049b71775d0b2ac67c18f7ade489ce9d826acc292d7eb82a"
K3S_SOURCE = "https://github.com/k3s-io/k3s/blob/v1.35.10%2Bk3s1/manifests/traefik.yaml"


def start_managed_hop(fixture, docker):
    directory = fixture.directory
    root = Path(__file__).resolve().parents[2]
    resources = list(yaml.safe_load_all((root / "infra/kubernetes/base/ingress.yaml").read_text()))
    tls = next(r for r in resources if r["kind"] == "TLSOption" and r["metadata"]["name"] == "tester-mtls")["spec"]
    forward = next(r for r in resources if r["kind"] == "Middleware" and r["metadata"]["name"] == "tester-session")["spec"]["forwardAuth"]
    route = next(r for r in resources if r["kind"] == "IngressRoute" and r["metadata"]["name"] == "tester")["spec"]
    assert tls["clientAuth"]["clientAuthType"] == "RequireAndVerifyClientCert"
    assert forward["trustForwardHeader"] is False and forward["address"].endswith("/check")
    assert route["routes"][0]["services"] == [{"name": "envoy", "port": 8080}]
    assert (root / "infra/azure/cloud-init/k3s-release").read_text().split()[0] == "v1.35.10+k3s1"
    def openssl(*args):
        subprocess.run(["openssl", *args], cwd=directory, check=True, capture_output=True)
    openssl("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", "ca.key", "-out", "ca.crt", "-subj", "/CN=disposable-fixture", "-days", "1", "-addext", "basicConstraints=critical,CA:TRUE", "-addext", "keyUsage=critical,keyCertSign,cRLSign", "-addext", "subjectKeyIdentifier=hash")
    for name, cn, usage in (("server", "localhost", "serverAuth"), ("client", "operator-fixture", "clientAuth")):
        openssl("req", "-newkey", "rsa:2048", "-nodes", "-keyout", name + ".key", "-out", name + ".csr", "-subj", "/CN=" + cn)
        (directory / "ext.cnf").write_text("basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\nsubjectKeyIdentifier=hash\nauthorityKeyIdentifier=keyid,issuer\nextendedKeyUsage=" + usage + "\nsubjectAltName=DNS:localhost\n")
        openssl("x509", "-req", "-in", name + ".csr", "-CA", "ca.crt", "-CAkey", "ca.key", "-CAcreateserial", "-out", name + ".crt", "-days", "1", "-extfile", "ext.cnf")
    # Real lease handler, with a synthetic local authority instead of host RPC.
    # Revocation and expiry exercise its actual two-second bounded cache.
    (directory / "grant.json").write_text(json.dumps({"tester": True, "until": "2099-01-01T00:00:00Z"}))
    (directory / "lease_fixture.py").write_text('''import json, socket, sys
sys.path.insert(0, "/lifecycle")
from edge_lease import serve
class Authority:
    def call(self, action):
        assert action == "tester"
        with open("/fixture/grant.json") as stream: return json.load(stream)
serve(socket.gethostbyname(socket.gethostname()), Authority)
''')
    lease_name = fixture.network + "-lease"
    docker("run", "-d", "--name", lease_name, "--network", fixture.network,
           "-v", f"{directory}:/fixture:ro", "-v", f"{root / 'infra/azure/lifecycle'}:/lifecycle:ro",
           "python:3.12.12-slim", "python", "/fixture/lease_fixture.py")
    fixture.containers.append(lease_name)
    config = {"http": {"routers": {}, "services": {}, "middlewares": {"session": {"forwardAuth": {"address": f"http://{lease_name}:18080/check", "trustForwardHeader": forward["trustForwardHeader"]}}}},
              "tls": {"certificates": [{"certFile": "/fixture/server.crt", "keyFile": "/fixture/server.key"}], "options": {"tester": {"minVersion": tls["minVersion"], "clientAuth": {"caFiles": ["/fixture/ca.crt"], "clientAuthType": tls["clientAuth"]["clientAuthType"]}}}}}
    entrypoints = []
    for mode, port in (("dev", 8443), ("prod", 8444)):
        config["http"]["routers"][mode] = {"entryPoints": [mode], "rule": "Host(`localhost`)", "middlewares": ["session"], "service": mode, "tls": {"options": "tester"}}
        config["http"]["services"][mode] = {"loadBalancer": {"servers": [{"url": f"http://{fixture.network}-{mode}:8080"}]}}
        entrypoints += [f"--entrypoints.{mode}.address=:{port}"]
    traefik_dir = directory / "traefik"
    traefik_dir.mkdir(mode=0o755)
    for filename in ("ca.crt", "server.crt", "server.key"):
        shutil.copyfile(directory / filename, traefik_dir / filename)
        (traefik_dir / filename).chmod(0o644)  # Disposable synthetic fixture only.
    dynamic = traefik_dir / "traefik.yaml"
    dynamic.write_text(yaml.safe_dump(config))
    name = fixture.network + "-traefik"
    docker("run", "-d", "--name", name, "--network", fixture.network, "-p", "127.0.0.1::8443", "-p", "127.0.0.1::8444",
           "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "-v", f"{traefik_dir}:/fixture:ro",
           TRAEFIK_IMAGE, "--providers.file.filename=/fixture/traefik.yaml", "--log.level=ERROR", *entrypoints)
    fixture.containers.append(name)
    fixture.traefik_ip = json.loads(docker("inspect", name))[0]["NetworkSettings"]["Networks"][fixture.network]["IPAddress"]
    fixture.managed_tls = ssl.create_default_context(cafile=str(directory / "ca.crt"))
    fixture.managed_tls.load_cert_chain(str(directory / "client.crt"), str(directory / "client.key"))
    for mode, port in (("dev", 8443), ("prod", 8444)):
        fixture.ports["managed-" + mode] = int(docker("port", name, str(port) + "/tcp").rsplit(":", 1)[1])
        last_result = "none"
        for _ in range(80):
            try:
                last_result = fixture.request("GET", "/envoy-health", mode="managed-" + mode)
                if last_result[0] == 200:
                    break
            except (OSError, ssl.SSLError) as exc:
                last_result = repr(exc)
            time.sleep(.1)
        else:
            raise RuntimeError("Traefik failed readiness: " + str(last_result) + docker("logs", name) + docker("logs", lease_name))
