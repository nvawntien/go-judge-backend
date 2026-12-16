import json
import unittest
from unittest.mock import Mock, call

from import_local import ADMIN, SOURCE, create_once, prepare


class CurriculumTest(unittest.TestCase):
    def setUp(self):
        self.body = json.loads(SOURCE.read_text())

    def test_graph(self):
        self.assertEqual(sum(len(n["prerequisites"]) for n in self.body["nodes"]), 98)
        for index, deps in [(0, ["capstone"]), (1, ["growth"]), (1, ["missing"]),
                            (1, ["contracts", "contracts"])]:
            with self.subTest(index=index, deps=deps), self.assertRaises(ValueError):
                body = json.loads(SOURCE.read_text())
                body["nodes"][index]["prerequisites"] = deps
                prepare(body, None)
        self.body["nodes"][1]["id"] = "contracts"
        with self.assertRaises(ValueError):
            prepare(self.body, None)

    def test_wrong_catalog_and_reading_only(self):
        with self.assertRaises(ValueError):
            prepare(self.body, {"slug": "fifo-component", "track": "beyond-leetcode"})
        self.assertFalse(any(n["practice"] for n in prepare(self.body, None)["nodes"]))

    def test_no_overwrite(self):
        for old in [dict(self.body, title="Other"), dict(self.body, published=True)]:
            api = Mock(return_value=old)
            with self.assertRaises(ValueError):
                create_once(api, self.body)
            api.assert_called_once_with("GET", ADMIN + "/" + self.body["id"], (200, 404))

    def test_lost_ack_then_repeat(self):
        api = Mock(side_effect=[None, TimeoutError(), self.body])
        with self.assertRaises(TimeoutError):
            create_once(api, self.body)
        self.assertEqual(create_once(api, self.body), "unchanged")
        self.assertEqual(api.call_args_list.count(call("POST", ADMIN, (200, 201), self.body)), 1)
