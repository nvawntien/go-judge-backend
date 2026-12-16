import copy
import io
import json
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import Mock

import edition
import pack
import proposals


class ContentPack(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.book = pack.Ledger(self.root, "local")
        self.addCleanup(self.book.lock.close)

    def test_uncertain_write_blocks_second_request_after_restart(self):
        send = Mock(side_effect=TimeoutError)
        with self.assertRaises(TimeoutError):
            self.book.once("draft", {}, send)
        self.book.lock.close()
        restart = pack.Ledger(self.root, "local")
        self.addCleanup(restart.lock.close)
        with self.assertRaises(ValueError):
            restart.once("draft", {}, send)
        send.assert_called_once()

    def test_no_duplicate_tags_or_activation(self):
        tags, _ = pack.validate()
        items = []
        def api(method, path, body=None):
            if method == "POST":
                items.append(dict(body, id=len(items)+1))
                return items[-1]
            return {"items": items}
        for _ in range(2):
            pack.taxonomy(api, tags, self.book, True, 77)
        self.assertEqual(len(items), len(tags))
        items[-1]["is_active"] = False
        with self.assertRaises(ValueError):
            pack.taxonomy(api, tags, self.book, True, 77)

    def test_supplemental_batch_is_pinned_and_dsa_only(self):
        tags, existing = pack.validate()
        for name in ("../work-range", "reserve1", "work-os-code", "unknown"):
            with self.assertRaises(ValueError):
                pack.supplemental(self.root, name, tags, existing)
        folder = self.root / "work-range"
        folder.mkdir()
        (folder / "rows.json").write_text("[]")
        with self.assertRaisesRegex(ValueError, "hash mismatch"):
            pack.supplemental(self.root, folder.name, tags, existing)

    def test_pairs(self):
        for filenames in (["1.in"], ["1.in", "2.out"], ["../1.in", "1.out"], ["1.in", "1.out"]):
            buf = io.BytesIO()
            with zipfile.ZipFile(buf, "w") as z:
                for name in filenames:
                    z.writestr(name, "1")
            if filenames == ["1.in", "1.out"]:
                self.assertEqual(pack.package(buf.getvalue()), 1)
            else:
                with self.assertRaises(ValueError):
                    pack.package(buf.getvalue())

    def test_stable_command_ids_and_conflict(self):
        first = proposals.commands(self.book, "quiz/foo", {"rev": 1}, ["id"])
        self.assertEqual(first, proposals.commands(self.book, "quiz/foo", {"rev": 1}, ["id"]))
        with self.assertRaises(ValueError):
            proposals.commands(self.book, "quiz/foo", {"rev": 2}, ["id"])

    def test_target_and_auth_separation(self):
        for url in ("https://staging.astracode.app.example.org", "http://staging.astracode.app",
                    "https://astracode.app", "https://a@staging.astracode.app", "http://127.0.0.1"):
            with self.assertRaises(ValueError):
                pack.Client(dict(origin=url, target="staging"), "staging")

    def test_resource_coverage(self):
        resources = pack.index(json.loads((pack.PACK/"resources.json").read_bytes()), "url")
        nodes = json.loads(pack.SOURCE.read_bytes())["nodes"]
        for n in nodes + [json.loads((pack.PACK/"os.json").read_bytes())]:
            self.assertGreaterEqual(len({r["url"] for r in n["resources"]}), 2)
            for r in n["resources"]:
                info = resources[r["url"]]
                self.assertTrue(info["available"] and info["title"] and info["author"])
                self.assertTrue(any(x["node"] == n["id"] and x["section"] == r["title"]
                                    for x in info["attachments"]))

    def test_no_hidden_practice_submission(self):
        call = Mock(return_value={"is_hidden": True})
        self.book.rows["problem/x"] = {"id": 5}
        (self.root/"x").mkdir()
        (self.root/"x/solution.cpp").write_bytes(b"test")
        with self.assertRaisesRegex(ValueError, "isolated"):
            pack.judge(call, {"x": {"reference_sha256": pack.digest(b"test")}}, self.book, self.root, True)
        call.assert_called_once_with("GET", "/admin/problems/5")

    def test_no_unverified_practice(self):
        _, rows = pack.validate()
        fifo = dict(slug="fifo-component", title="FIFO component", track="dsa", judge_mode="cpp-queue-v1", id=88)
        self.book.rows["publish/seal-the-calibration-window"] = {"id": 33}
        with self.assertRaises((ValueError, KeyError)):
            edition.edition(Mock(return_value=fifo), rows, self.book)

    def test_partial_roadmap_is_never_written(self):
        _, rows = pack.validate()
        fifo = dict(slug="fifo-component", title="FIFO component", track="dsa", judge_mode="cpp-queue-v1", id=88)
        for action in ("roadmap-draft", "roadmap-publish"):
            call = Mock(side_effect=[fifo, None])
            with self.assertRaisesRegex(ValueError, "incomplete roadmap"):
                edition.deliver(call, rows, self.book, action, pack.digest(None), pack.digest(pack.SOURCE.read_bytes()))
            self.assertEqual([c.args[0] for c in call.call_args_list], ["GET", "GET"])

    def test_manifest_is_current(self):
        from manifest import inventory
        self.assertEqual(json.loads((pack.PACK / "manifest.json").read_bytes()), inventory())

    def test_unconfirmed_publication_never_submits(self):
        call = Mock(return_value={})
        self.book.rows["problem/x"] = {"id": 7}
        self.book.rows["publish/x"] = {"state": "pending"}
        (self.root/"x").mkdir()
        (self.root/"x/solution.cpp").write_bytes(b"example")
        with self.assertRaisesRegex(ValueError, "isolated"):
            pack.judge(call, {"x": {"reference_sha256": pack.digest(b"example")}}, self.book, self.root, True)
        call.assert_called_once_with("GET", "/admin/problems/7")

    def test_private_catalog_must_match_reviewed_bytes(self):
        (self.root / "full-problems.json").write_text("[]")
        with self.assertRaisesRegex(ValueError, "protected content drift"):
            pack.validate(self.root)

    def test_local_proof_never_transfers_to_premium_or_changed_dsa(self):
        _, rows = pack.validate()
        self.book.data["target"] = ["staging"]
        for key in ("dispatch-ledger", "four-night-reserve"):
            row = rows[key]
            call = Mock()
            local = {key: pack.digest(row if key == "dispatch-ledger" else dict(row, objective="changed"))}
            with self.assertRaisesRegex(ValueError, "verified Judge receipt"):
                pack.publish_staff(call, {key: row}, self.book, pack.reviewed_catalog(), local)
            call.assert_not_called()

    def test_quiz_binding_requires_exact_learner_projection(self):
        item = dict(question="Synthetic", options=["a","b","c","d"], track="dsa")
        row = proposals.commands(self.book, "quiz/check", item, ["quiz_id", "revision_id"])
        row["submitted"] = True
        current = dict(item, **row["ids"])
        self.assertIsNone(proposals.verified_quiz(Mock(return_value=None), row, item))
        self.assertEqual(proposals.verified_quiz(Mock(return_value=current), row, item), current["quiz_id"])
        for change in (dict(revision_id="other"), dict(correct_option=1), dict(track="beyond-leetcode")):
            with self.assertRaises(ValueError):
                proposals.verified_quiz(Mock(return_value=dict(current, **change)), row, item)

    def test_transient_read_retry_never_repeats_mutation(self):
        c = object.__new__(pack.Client)
        c.local = True
        c.base = "http://127.0.0.1"
        c.session = Mock()
        success = Mock(status_code=200)
        success.json.return_value = {"data": "ok"}
        with unittest.mock.patch("pack.time.sleep"):
            c.session.request.side_effect = [Mock(status_code=502), success, Mock(status_code=503), success]
            self.assertEqual(c.call("GET", "/test"), "ok")
            with self.assertRaises(RuntimeError):
                c.call("POST", "/test")
            self.assertEqual(c.session.request.call_count, 3)

    def test_bundle_is_repeatable_and_rejects_ledger_and_drift(self):
        import bundle
        d = self.root
        (d / "topic.md").write_bytes(b"original")
        files = {"topic.md": pack.digest(b"original")}
        first = bundle.build(d, d/"one.tar", files)
        self.assertEqual(bundle.build(d, d/"two.tar", files), first)
        self.assertEqual(bundle.verify(d/"two.tar", first), 1)
        for key in ("ledger.json", "local/profile.json", ".env", "../key.json", "/key.json"):
            with self.assertRaises(ValueError):
                bundle.build(d, d/"unsafe.tar", {key: "x"})
        with self.assertRaises(ValueError):
            bundle.verify(d/"two.tar", "wrong")
