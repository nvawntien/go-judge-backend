import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import bundle
from pack import digest


class Restore(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.base = Path(folder.name)
        self.tar = self.base / "candidate.tar"
        self.target = self.base / "clean"
        (self.base / "sample.md").write_bytes(b"sample")
        self.sha = bundle.build(self.base, self.tar, {"sample.md": digest(b"sample")})

    def test_verify_before_restore_and_preserve_existing_ledger(self):
        with patch("release_check.check") as check:
            with self.assertRaisesRegex(ValueError, "outer digest"):
                bundle.restore(self.tar, "0" * 64, self.target)
            self.assertFalse(self.target.exists())
            check.assert_not_called()
            self.assertEqual(bundle.restore(self.tar, self.sha, self.target), 1)
            check.assert_called_once()
            payload = self.target / "payload"
            self.assertEqual((payload / "sample.md").read_bytes(), b"sample")
            ledger = payload / "ledger.json"
            ledger.write_bytes(b"preserve")
            with self.assertRaises(FileExistsError):
                bundle.restore(self.tar, self.sha, self.target)
            self.assertEqual(ledger.read_bytes(), b"preserve")

    def test_incomplete_release_leaves_no_payload(self):
        with self.assertRaises(FileNotFoundError):
            bundle.restore(self.tar, self.sha, self.target)
        self.assertFalse(self.target.exists())

    def test_refuse_shared_parent(self):
        self.base.chmod(0o755)
        with self.assertRaisesRegex(ValueError, "private parent"):
            bundle.restore(self.tar, self.sha, self.target)
        self.assertFalse(self.target.exists())


class StageDrafts(unittest.TestCase):
    def test_save_without_admission_and_reuse_identity(self):
        import json
        from pack import Ledger, PACK, SOURCE
        from proposals import quizzes
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp)
            ledger = Ledger(path, "local")
            self.addCleanup(ledger.lock.close)
            node = json.loads(SOURCE.read_bytes())["nodes"][0]["id"]
            (path / "questions.json").write_text(json.dumps({"test": dict(
                track="dsa", question="Distinct?", options=["A", "B", "C", "D"],
                correct_option=1, explanation="Reason")}))
            (path / "objectives.json").write_text(json.dumps({"test": node}))
            calls = []

            def api(method, route, body):
                calls.append(method)
                self.assertTrue(route.endswith("/draft"))
                return dict(quiz_id=route.split("/")[2], revision_id=body["revision_id"])

            with patch("coursework.summarize", return_value=json.loads((PACK / "programs.json").read_bytes())):
                quizzes(api, ledger, path, 1)
                quizzes(api, ledger, path, 1)
                self.assertEqual(calls, ["PUT"])
                row = ledger.rows["quiz/test"]
                self.assertNotIn("submitted", row)
                row.update(saved=False, saving=True)
                with self.assertRaisesRegex(ValueError, "uncertain"):
                    quizzes(api, ledger, path, 1)
                self.assertEqual(calls, ["PUT"])

    def test_interview_drafts_only_upload_and_never_queue_judging(self):
        import zipfile
        import interviews
        from pack import Ledger, digest
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp)
            ledger = Ledger(path, "local")
            self.addCleanup(ledger.lock.close)
            task = path / "task"
            task.mkdir()
            (task / "solution.cpp").write_bytes(b"sample")
            with zipfile.ZipFile(task / "tests.zip", "w") as archive:
                archive.writestr("1.in", "input")
                archive.writestr("1.out", "output")
            rows = {"task": dict(tags=[interviews.ATTRIBUTION["slug"]],
                                 tests_sha256=digest((task / "tests.zip").read_bytes()),
                                 reference_sha256=digest(b"sample"))}
            with patch("interviews.exercises", return_value=(path, rows, "checked")), \
                    patch("interviews.taxonomy", return_value={interviews.ATTRIBUTION["slug"]: {}}), \
                    patch("interviews.drafts") as save, patch("interviews.submit") as submit:
                with self.assertRaisesRegex(ValueError, "reviewed batch"):
                    interviews.run(None, ledger, path, "os", {}, "interview-drafts", 1, "wrong")
                save.assert_not_called()
                interviews.run(None, ledger, path, "os", {}, "interview-drafts", 1, "checked")
                save.assert_called_once()
                self.assertEqual(save.call_args.args[1], rows)
                submit.assert_not_called()
