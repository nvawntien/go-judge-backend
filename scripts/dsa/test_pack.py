import copy
import io
import json
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import Mock, patch

import release_check
import interviews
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

    def test_incremental_import_rejects_other_actions_and_changed_rows(self):
        row = dict(body=dict(track="dsa"))
        proofs = {"lesson": dict(definition=pack.digest(row))}
        rows = dict(lesson=row, reserved=row, interview=dict(body=dict(track="beyond-leetcode")))
        self.assertEqual(pack.scoped_problems("drafts", rows, proofs), {"lesson": row})
        for action in ("roadmap-publish", "design", "interview-submit", "quizzes", "judge"):
            with self.assertRaises(ValueError):
                pack.scoped_problems(action, rows, proofs)
        with self.assertRaises(ValueError):
            pack.scoped_problems("publish-staff", {"reserved": row}, proofs)
        row["body"]["title"] = "changed"
        with self.assertRaises(ValueError):
            pack.scoped_problems("publish-staff", rows, proofs)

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

    def test_interview_inbox_is_only_a_pointer(self):
        rid = "12345678-1234-4123-8123-123456789012"
        did = "23456789-1234-4123-8123-123456789012"
        pointer = dict(review_id=rid, decision_id=did)
        page = dict(items=[dict(reference=pointer)], total_pages=1)
        accepted = dict(pointer, content_kind="problem", subject="123", decision="approved")
        for state in ("rejected", "changes_requested", "approved"):
            api = Mock(side_effect=[page, dict(accepted, decision=state)])
            result = list(interviews.decisions(api, {rid: 123}))
            self.assertEqual(result, [(rid, did)] if state == "approved" else [])
            self.assertEqual([c.args[0] for c in api.call_args_list], ["GET", "GET"])
        api = Mock(return_value=accepted)
        self.assertEqual(list(interviews.decisions(api, {rid: 123, "other": 124}, {rid: did})), [(rid, did)])
        api.assert_called_once_with("GET", f"/content-reviews/{rid}/decisions/{did}")
        api = Mock(return_value=dict(accepted, subject="124"))
        with self.assertRaisesRegex(ValueError, "unrelated decision"):
            list(interviews.decisions(api, {rid: 123}, {rid: did}))
        api.assert_called_once_with("GET", f"/content-reviews/{rid}/decisions/{did}")

    def test_interview_retry_keeps_command_and_never_publishes(self):
        folder = self.root / "task"
        folder.mkdir()
        source = b"example"
        (folder / "solution.cpp").write_bytes(source)
        row = dict(reference_sha256=pack.digest(source), tests_sha256="abc")
        self.book.rows["problem/task"] = dict(id=7, state="confirmed", digest=pack.digest(row))
        self.book.rows["tests/task"] = dict(state="confirmed", digest="abc")
        api = Mock(side_effect=[TimeoutError(), {"review_id": "12345678-1234-4123-8123-123456789012"}])
        with self.assertRaises(TimeoutError):
            interviews.submit(api, self.book, "task", row, self.root)
        for _ in range(2):
            interviews.submit(api, self.book, "task", row, self.root)
        self.assertEqual(len(api.call_args_list), 2)
        self.assertEqual(api.call_args_list[0], api.call_args_list[1])
        self.assertEqual(api.call_args.args[:2], ("POST", "/admin/problems/7/reviews"))
        self.assertNotIn("publish/task", self.book.rows)

    def test_paid_courses_require_every_reviewed_activity(self):
        for course in edition.COURSES:
            kind = "design" if course == "system-design" else "problem"
            node = dict(id="topic", practice=[dict(kind=kind, id="1"), dict(kind="quiz", id="2")])
            body = dict(id="course", published=False, nodes=[node])
            for counts in [(2, 1), (1, 2)]:
                api = Mock(return_value=None)
                with patch.object(edition, "course_edition", return_value=(body, *counts)):
                    with self.assertRaisesRegex(ValueError, "incomplete roadmap|classified quizzes"):
                        edition.deliver(api, {}, self.book, "roadmap-draft", pack.digest(None),
                                        pack.digest((pack.PACK / "manifest.json").read_bytes()), course)
                api.assert_called_once_with("GET", "/admin/learning/roadmaps/course", expected=(200, 404))

    def test_portable_receipt_requires_local_exact_revision(self):
        row = dict(tests_sha256="t", reference_sha256="s")
        receipt = dict(definition=pack.digest(row), dataset="t", source="s", cases=3,
                       version=1, attempt_sha256="a" * 64)
        self.assertTrue(release_check.receipt_matches({"local": receipt}, row, 3))
        for bad in (dict(receipt, version=True), dict(receipt, attempt_sha256="z" * 64)):
            self.assertFalse(release_check.receipt_matches({"local": bad}, row, 3))
        with self.assertRaisesRegex(ValueError, "repeated Judge attempt"):
            release_check.validate_attempts({"one": {"local": receipt}, "two": {"local": receipt}})
        self.assertFalse(release_check.receipt_matches({"staging": receipt}, row, 3))
        self.assertFalse(release_check.receipt_matches({"local": receipt}, row, 4))
        self.assertFalse(release_check.receipt_matches({"local": receipt}, dict(row, changed=True), 3))

    def test_local_proof_cannot_mask_conflicting_or_unredacted_receipts(self):
        row = dict(tests_sha256="t", reference_sha256="s")
        local = dict(definition=pack.digest(row), dataset="t", source="s", cases=3,
                     version=1, attempt_sha256="a" * 64)
        other = dict(local, version=2, attempt_sha256="b" * 64)
        for target in ("premium-local", "staging"):
            self.assertTrue(release_check.receipt_matches({"local": local, target: other}, row, 3))
            for change in (dict(cases=2), dict(dataset="changed"), dict(definition="changed"),
                           dict(source="changed"), dict(extra_field="unexpected")):
                self.assertFalse(release_check.receipt_matches(
                    {"local": local, target: dict(other, **change)}, row, 3))

    def test_candidate_review_cannot_promote_or_change_inventory(self):
        review = dict(primary=pack.reviewed_catalog(), batches={}, programs=pack.digest(b"{}\n"),
                      application_moderation="pending", release="held",
                      status="Independent educational source checks only. Application moderation pending.")
        release_check.check_review(review, {}, b"{}\n")
        for change in (dict(application_moderation="approved"), dict(release="approved"),
                       dict(batches={"extra": {}}), dict(primary="other"), dict(programs="other")):
            with self.assertRaisesRegex(ValueError, "review scope"):
                release_check.check_review(dict(review, **change), {}, b"{}\n")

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

    def test_s1_requires_exact_protected_profile_before_login(self):
        pin = "sha256:" + "1" * 64
        profile = dict(origin="https://astracode.app", target="production", expected_plan=pin, login={})
        with patch.object(pack.Client, "call") as login:
            for cfg, provided in [(profile, None), (profile, pin+"1"),
                                  (dict(profile, origin="https://staging.astracode.app"), pin),
                                  (dict(profile, target="local"), pin)]:
                with self.assertRaises(ValueError):
                    pack.Client(cfg, "production", provided)
            login.assert_not_called()

    def test_s1_held_pack_rejected_before_authentication(self):
        from bundle import build
        archive = self.root / "held.tar"
        payload = self.root / "payload"
        target = payload / "s1"
        target.mkdir(parents=True)
        payload.chmod(0o700)
        data = {"content/astracode-v1/manifest.json": dict(version="candidate", application="a"*40,
                expected={}, files={}), "verification/review.json": dict(application_moderation="pending",
                release="held")}
        files = {}
        for name, body in data.items():
            f = payload / name
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_text(json.dumps(body))
            files[name] = pack.digest(f.read_bytes())
        pin = "sha256:"+"1"*64
        artifact = "sha256:"+build(payload, archive, files)
        profile = target / "profile.json"
        profile.write_text(json.dumps(dict(target="production", origin="https://astracode.app",
                expected_plan=pin, archive=str(archive), artifact_sha256=artifact)))
        profile.chmod(0o600)
        with patch.object(pack.Client, "call") as login, self.assertRaisesRegex(ValueError, "held content"):
            release_check.production_proofs(target, pin)
        login.assert_not_called()

    def test_production_does_not_submit_or_transfer_attempt_identity(self):
        self.book.data["target"] = ["production"]
        call = Mock()
        with self.assertRaisesRegex(ValueError, "ordinary submissions"):
            pack.judge(call, {}, self.book, self.root, True)
        call.assert_not_called()
        row = dict(body=dict(track="dsa"), reference_sha256="source", tests_sha256="tests")
        self.book.pack_proofs = {"x":dict(definition=pack.digest(row), dataset="tests",
                                        source="source", cases=7, version=88)}
        upload = dict(id=42, version=2, digest="tests", state="confirmed")
        self.book.rows["tests/x"] = upload
        self.assertEqual(pack.production_proof(self.book, "x", row),
                         dict(dataset_checksum="tests", testcase_version=2, passed_test_count=7))
        for delta in (dict(digest="different"), dict(state="pending"), dict(id=None)):
            self.book.rows["tests/x"] = dict(upload, **delta)
            with self.assertRaises(ValueError):
                pack.production_proof(self.book, "x", row)

    def test_target_and_auth_separation(self):
        for url in ("https://staging.astracode.app.example.org", "http://staging.astracode.app",
                    "https://astracode.app", "https://a@staging.astracode.app", "http://127.0.0.1"):
            with self.assertRaises(ValueError):
                pack.Client(dict(origin=url, target="staging"), "staging")

    def test_lecture_attachment_preserves_graph_and_blocks_duplicates(self):
        roadmap = json.loads(pack.SOURCE.read_bytes())
        before = copy.deepcopy(roadmap)
        edition.attach_lectures(roadmap)
        additions = 0
        for prior, node in zip(before["nodes"], roadmap["nodes"], strict=True):
            n = len(prior["resources"])
            additions += len(node["resources"]) - n
            self.assertEqual(dict(node, resources=node["resources"][:n]), prior)
        self.assertEqual(additions, 28)
        self.assertTrue(all(any("www.youtube.com/watch?v=" in r["url"] for r in n["resources"])
                            for n in roadmap["nodes"]))
        with self.assertRaisesRegex(ValueError, "duplicate lecture"):
            edition.attach_lectures(roadmap)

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
