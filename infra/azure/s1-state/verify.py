"""Single-use readback and bounded lease probe. No AzureRM provider or CLI session."""
import base64
from email.utils import formatdate
import json
import os
from pathlib import Path
import subprocess
import tempfile
import urllib.error
import urllib.parse
import urllib.request
import uuid
import xml.etree.ElementTree as ET

SUBJECT = ("repository_id:1157203560:environment:s1-state:ref:refs/heads/main:"
           "workflow_ref:nvawntien/astracode/.github/workflows/s1-state.yml@refs/heads/main")
AUDIENCE = "api://AzureADTokenExchange"
STORE = "https://astras4state.blob.core.windows.net"
KEY = STORE + "/s1-tfstate/terraform.tfstate"


def require(ok):
    if not ok:
        raise ValueError("state verification stopped")


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def call(url, token=None, form=None, method="GET", headers=None):
    req = urllib.request.Request(url, method=method, headers=headers or {},
        data=urllib.parse.urlencode(form).encode() if form else None)
    if urllib.parse.urlsplit(url).hostname.endswith(".blob.core.windows.net"):
        req.add_header("x-ms-date", formatdate(usegmt=True))
    if token:
        req.add_unredirected_header("Authorization", "Bearer " + token)
    try:
        return urllib.request.build_opener(NoRedirect()).open(req, timeout=20)
    except urllib.error.HTTPError as error:
        return error


def validate_claims(claims):
    require(claims["iss"] == "https://token.actions.githubusercontent.com" and
            claims["aud"] == AUDIENCE and claims["sub"] == SUBJECT and
            claims["event_name"] == "workflow_dispatch" and claims["ref"] == "refs/heads/main"
            and claims["workflow_ref"] == SUBJECT.split("workflow_ref:")[1])


def assertion():
    url = os.environ["ACTIONS_ID_TOKEN_REQUEST_URL"]
    parsed = urllib.parse.urlsplit(url)
    require(parsed.scheme == "https" and parsed.hostname.endswith(".actions.githubusercontent.com"))
    with call(url + ("&" if parsed.query else "?") + urllib.parse.urlencode({"audience": AUDIENCE}),
              os.environ["ACTIONS_ID_TOKEN_REQUEST_TOKEN"]) as r:
        require(r.status == 200)
        token = json.load(r)["value"]
    validate_claims(json.loads(base64.urlsafe_b64decode(token.split(".")[1]+"==")))
    return token


def exchange(tenant, client, jwt, scope):
    with call("https://login.microsoftonline.com/"+tenant+"/oauth2/v2.0/token", method="POST", form={
            "grant_type":"client_credentials", "client_id":client, "scope":scope+"/.default",
            "client_assertion_type":"urn:ietf:params:oauth:client-assertion-type:jwt-bearer",
            "client_assertion":jwt}) as r:
        require(r.status == 200)
        return json.load(r)["access_token"]


def probe(storage, arm, subscriptions, readback, first=False):
    headers = {"x-ms-version":"2023-11-03"}
    for account, container in [("astras4state",x+"-tfstate") for x in ("s2","s3","s4","s5")] + [
            ("astras4backup","recovery"), ("astras4receipts","canonical-releases")]:
        url = f"https://{account}.blob.core.windows.net/{container}?restype=container&comp=list&maxresults=1"
        with call(url, storage, headers=headers) as r:
            require(r.status == 403 and r.headers.get("x-ms-error-code") in
                    ("AuthorizationPermissionMismatch", "AuthorizationFailure"))
    for sub in subscriptions:
        with call("https://management.azure.com/subscriptions/"+sub+"/resourcegroups?api-version=2022-09-01", arm) as r:
            require(r.status == 403 and json.load(r)["error"]["code"] == "AuthorizationFailed")
    print("Other state, backup, receipt and resource group listings denied")
    with call(KEY, storage, method="HEAD", headers=headers) as r:
        if first:
            require(r.status == 404 and r.headers.get("x-ms-error-code") == "BlobNotFound")
            etag = None
        else:
            require(r.status == 200 and r.headers["x-ms-lease-status"] == "unlocked"
                    and int(r.headers["Content-Length"]) > 0)
            etag = r.headers["ETag"]
    if first:
        url = STORE+"/s1-tfstate?restype=container&comp=list&include=deleted,versions,snapshots&maxresults=1"
        with call(url, storage, headers=headers) as r:
            require(r.status == 200)
            result = ET.fromstring(r.read(65536))
            require(result.tag == "EnumerationResults" and result.find("Blobs") is not None
                    and len(result.find("Blobs")) == 0 and not result.findtext("NextMarker"))
    readback()
    with call(KEY, storage, method="HEAD", headers=headers) as r:
        require(r.status == 200 and r.headers["x-ms-lease-status"] == "unlocked"
                and int(r.headers["Content-Length"]) > 0 and (first or r.headers["ETag"] == etag))
        etag = r.headers["ETag"]
    lease = str(uuid.uuid4())
    url = KEY+"?comp=lease"
    with call(url, storage, method="PUT", headers={**headers, "If-Match":etag,
              "x-ms-lease-action":"acquire", "x-ms-proposed-lease-id":lease, "x-ms-lease-duration":"15"}) as r:
        require(r.status == 201 and r.headers["x-ms-lease-id"] == lease)
    try:
        with call(KEY, storage, method="HEAD", headers=headers) as r:
            require(r.status == 200 and r.headers["x-ms-lease-status"] == "locked")
    finally:
        with call(url, storage, method="PUT", headers={**headers, "x-ms-lease-action":"release",
                  "x-ms-lease-id":lease}) as r:
            require(r.status == 200)
    with call(KEY, storage, method="HEAD", headers=headers) as r:
        require(r.status == 200 and r.headers["x-ms-lease-status"] == "unlocked" and r.headers["ETag"] == etag)
    print("S1 backend lease acquired and released with unchanged ETag")


def main():
    client, tenant, sub, target = [str(uuid.UUID(os.environ[k])) for k in
        ("STATE_CLIENT", "STATE_TENANT", "STATE_SUBSCRIPTION", "TARGET_SUBSCRIPTION")]
    require(sub != target and not any(k.startswith(("ARM_", "TF_")) for k in os.environ))
    jwt = assertion()
    storage = exchange(tenant, client, jwt, "https://storage.azure.com")
    arm = exchange(tenant, client, jwt, "https://management.azure.com")
    require(os.environ["FIRST_INSTALL"] in ("true", "false"))
    probe(storage, arm, (sub, target), lambda: read_backend(tenant, client, sub),
          first=os.environ["FIRST_INSTALL"] == "true")


def backend(tenant, client, sub):
    return dict(use_cli="false", use_oidc="true", use_azuread_auth="true",
                storage_account_name="astras4state", container_name="s1-tfstate",
                key="terraform.tfstate", tenant_id=tenant, client_id=client, subscription_id=sub)


def read_backend(tenant, client, sub):
    with tempfile.TemporaryDirectory(dir=os.environ["RUNNER_TEMP"]) as tmp:
        Path(tmp, "main.tf").write_text('terraform {\n required_version = "= 1.13.5"\n backend "azurerm" {}\n}\n')
        config = backend(tenant, client, sub)
        binary = str(Path(os.environ["RUNNER_TEMP"],"terraform"))
        for args in (["init","-input=false", *[f"-backend-config={k}={v}" for k,v in config.items()]],
                     ["state","pull"]):
            # State and Terraform diagnostics never enter step output or artifacts.
            subprocess.run([binary, *args], cwd=tmp, stdout=subprocess.DEVNULL,
                           stderr=subprocess.DEVNULL, timeout=90, check=True)
        print("Terraform S1 backend initialized and read")



if __name__ == "__main__":
    try:
        main()
    except Exception:
        raise SystemExit("State proof failed. Keep S1 provisioning closed.") from None
