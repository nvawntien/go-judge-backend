"""Exercise the Job coordinator's retry and fencing decisions."""

import copy
import unittest
from unittest.mock import patch

from migration_job import MigrationJob
from node_state import RecoveryRequired


class Jobs(unittest.TestCase):
    def setUp(self):
        self.old = {
            "metadata": {"uid": "old", "resourceVersion": "1"},
            "spec": {"suspend": False},
            "status": {"startTime": "before"},
        }
        self.events = []
        self.retired = False
        self.job = self.old
        self.observations = iter(
            [
                {
                    "containers": [
                        {
                            "workload": "migrate",
                            "job_uid": "new",
                            "uid": "pod",
                            "container": "ctr",
                        }
                    ]
                },
                {
                    "containers": [],
                    "exited": [
                        {
                            "workload": "migrate",
                            "job_uid": "new",
                            "uid": "pod",
                            "container": "ctr",
                            "exit_code": 0,
                            "finished_at": 1,
                        }
                    ],
                },
            ]
        )
        self.adapter = MigrationJob(
            self,
            lambda attempt, values: self.events.append(("credentials", values)),
            lambda uid, job: self.events.append(("permit", (uid, job))),
            lambda: self.events.append(("revoke", None)),
            lambda: {
                "metadata": {"labels": {"astracode.io/template": "migrate"}},
                "spec": {},
            },
            lambda uid: self.retired,
            lambda: next(self.observations),
        )

    def retire_migration(self, obj):
        self.assertEqual(obj["metadata"], self.old["metadata"])
        self.events.append(("delete", obj["metadata"]["uid"]))
        self.job = None

    def call(self, *args, patch=None, body=None):
        if args[0] == "get":
            return copy.deepcopy(self.job)
        if args[0] == "create":
            self.assertTrue(body["spec"]["suspend"])
            self.job = {
                "metadata": {"uid": "new", "resourceVersion": "2"},
                "spec": body["spec"],
            }
        if args[0] == "patch":
            metadata = patch["metadata"]
            if "resourceVersion" in metadata and metadata["resourceVersion"] != self.job["metadata"]["resourceVersion"]:
                raise RecoveryRequired("resourceVersion conflict")
            if "uid" in metadata and metadata["uid"] != self.job["metadata"]["uid"]:
                raise RecoveryRequired("Job UID changed")
            self.job["status"] = {"succeeded": 1}
        return copy.deepcopy(self.job)

    def test_stale_job_refuses_credentials(self):
        with self.assertRaises(RecoveryRequired):
            self.adapter("attempt", {"auth": "synthetic"}, lambda: None)
        self.assertNotIn(("delete", "old"), self.events)
        self.assertNotIn(("credentials", {"auth": "synthetic"}), self.events)
        self.assertIn(("revoke", None), self.events)

    def test_confirmed_exit_allows_fresh_job(self):
        self.retired = True
        with patch("migration_job.time.sleep"):
            self.adapter("attempt", {"auth": "synthetic"}, lambda: None)
        self.assertEqual(
            self.events,
            [
                ("delete", "old"),
                ("credentials", {"auth": "synthetic"}),
                ("permit", ("pod", "new")),
                ("revoke", None),
                ("credentials", None),
            ],
        )

    def test_lost_lease_revokes_and_erases_attempt(self):
        self.retired = True
        count = 0

        def lease():
            nonlocal count
            count += 1
            if count == 4:
                raise RecoveryRequired("lease lost")

        with self.assertRaises(RecoveryRequired):
            self.adapter("attempt", {"auth": "synthetic"}, lease)
        self.assertEqual(self.events[-2:], [("revoke", None), ("credentials", None)])
        self.assertFalse(any(name == "permit" for name, _ in self.events))

    def test_reference_advance_follows_confirmed_old_job_deletion(self):
        self.retired = True
        def advance():
            self.assertIsNone(self.job)
            self.events.append(("reference", "new"))
        self.adapter.prepare_template = advance
        with patch("migration_job.time.sleep"):
            self.adapter("attempt", {"auth": "synthetic"}, lambda: None)
        self.assertLess(self.events.index(("delete", "old")), self.events.index(("reference", "new")))
        self.assertLess(self.events.index(("reference", "new")), self.events.index(("credentials", {"auth": "synthetic"})))

    def test_unconfirmed_deletion_never_advances_the_reference(self):
        self.retired = True
        self.adapter.prepare_template = lambda: self.events.append(("reference", "new"))
        self.retire_migration = lambda obj: self.events.append(("delete", "old"))
        with patch("migration_job.time.monotonic", side_effect=[0, 31]):
            with self.assertRaisesRegex(RecoveryRequired, "deletion unconfirmed"):
                self.adapter("attempt", {"auth": "synthetic"}, lambda: None)
        self.assertNotIn(("reference", "new"), self.events)
        self.assertNotIn(("credentials", {"auth": "synthetic"}), self.events)

    def test_status_update_during_secret_delivery_does_not_block_unsuspend(self):
        self.retired = True
        deliver = self.adapter.deliver_secret
        def delivery(attempt, values):
            deliver(attempt, values)
            if values is not None:
                # The Job controller records Suspended status after creation.
                self.job["metadata"]["resourceVersion"] = "3"
        self.adapter.deliver_secret = delivery
        with patch("migration_job.time.sleep"):
            self.adapter("attempt", {"auth": "synthetic"}, lambda: None)
        self.assertIn(("permit", ("pod", "new")), self.events)

    def test_replaced_job_is_never_unsuspended_or_authorized(self):
        self.retired = True
        deliver = self.adapter.deliver_secret
        def delivery(attempt, values):
            deliver(attempt, values)
            if values is not None:
                self.job["metadata"].update(uid="replacement", resourceVersion="3")
        self.adapter.deliver_secret = delivery
        with self.assertRaises(RecoveryRequired):
            self.adapter("attempt", {"auth": "synthetic"}, lambda: None)
        self.assertFalse(any(name == "permit" for name, _ in self.events))
        self.assertEqual(self.events[-2:], [("revoke", None), ("credentials", None)])


if __name__ == "__main__":
    unittest.main()
