import io
import unittest
from unittest.mock import patch
import verify


class Response(io.BytesIO):
    def __init__(self, status, **headers):
        super().__init__(b'{"error":{"code":"AuthorizationFailed"}}')
        self.status = status
        self.headers = {"Content-Length":"120", **headers}


class Test(unittest.TestCase):
    def test_first_install_requires_empty_history(self):
        for previous in (b"<Blob/>",b""):
            reads = []
            def call(url,token,method="GET",headers=None):
                if url == verify.KEY and not reads:
                    return Response(404, **{"x-ms-error-code":"BlobNotFound"})
                if "s1-tfstate?" in url:
                    r = Response(200)
                    r.write(b"<EnumerationResults><Blobs>"+previous+b"</Blobs></EnumerationResults>")
                    r.seek(0)
                    return r
                return Response(403, **{"x-ms-error-code":"AuthorizationPermissionMismatch"})
            with patch.object(verify,"call",call),patch("builtins.print"),self.assertRaises(ValueError):
                verify.probe("storage","arm",("a","b"),lambda: reads.append(1),first=True)
            self.assertEqual(reads, [] if previous else [1])

    def test_subject(self):
        claims = dict(iss="https://token.actions.githubusercontent.com",aud=verify.AUDIENCE, sub=verify.SUBJECT,
                      event_name="workflow_dispatch",ref="refs/heads/main", workflow_ref=verify.SUBJECT.split("workflow_ref:")[1])
        verify.validate_claims(claims)
        for key, value in (("ref","refs/heads/develop"), ("workflow_ref", "wrong"),
                           ("sub",verify.SUBJECT.replace("s1-state","production")),
                           ("event_name","pull_request"), ("aud","wrong")):
            with self.assertRaises(ValueError):
                verify.validate_claims(dict(claims,**{key:value}))

    def test_lease_and_negative_boundaries(self):
        for fault in ("ok", "cross_slot", "existing_lease", "uncertain", "changed", "missing", "drift"):
            actions = []
            reads = []
            def call(url, token, method="GET", headers=None):
                if url.startswith("https://management.azure.com"):
                    return Response(403)
                if not url.startswith(verify.KEY):
                    return Response(200 if fault=="cross_slot" else 403,
                                    **{"x-ms-error-code":"AuthorizationPermissionMismatch"})
                if fault=="missing":
                    return Response(404)
                if fault=="drift" and reads:
                    return Response(200, ETag="different", **{"x-ms-lease-status":"unlocked"})
                if method=="PUT":
                    action=headers["x-ms-lease-action"]
                    actions.append(action)
                    if action=="acquire":
                        self.assertEqual(headers["x-ms-lease-duration"],"15")
                        return Response(201, **{"x-ms-lease-id":headers["x-ms-proposed-lease-id"]})
                    return Response(200)
                if len(actions)==1 and fault=="uncertain":
                    raise TimeoutError()
                locked = fault=="existing_lease" or len(actions)==1
                return Response(200, ETag="other" if fault=="changed" and actions else "original",
                                **{"x-ms-lease-status":"locked" if locked else "unlocked"})
            with patch.object(verify,"call",call), patch("builtins.print"):
                if fault=="ok":
                    verify.probe("storage","arm",("a","b"),lambda:reads.append(1))
                else:
                    with self.assertRaises((TimeoutError,ValueError)):
                        verify.probe("storage","arm",("a","b"),lambda:reads.append(1))
            self.assertEqual(reads, [] if fault in ("cross_slot","existing_lease","missing") else [1])
            self.assertEqual(actions,[] if fault in ("cross_slot","existing_lease","missing","drift") else ["acquire","release"])


if __name__ == "__main__":
    unittest.main()
