import subprocess
import tempfile
import unittest
from pathlib import Path

from pilot import PILOT


class PilotTest(unittest.TestCase):
    def test_catalog(self):
        self.assertEqual({x.topic for x in PILOT}, {
            "Operating Systems", "Networking", "Computer Architecture", "Low-Level Design"
        })
        self.assertEqual(len(PILOT), len({x.key for x in PILOT}))
        for lesson in PILOT:
            with self.subTest(topic=lesson.topic):
                self.assertEqual(len(set(lesson.options)), 4)
                self.assertIn(lesson.answer, range(1, 5))
                self.assertTrue(lesson.explanation.strip() and lesson.reading.strip())
                self.assertGreaterEqual(len(lesson.examples), 4)
                self.assertEqual(len(dict(lesson.examples)), len(lesson.examples))

    def test_original_references(self):
        # Only compile the reviewed local constants. Never execute imported code here.
        with tempfile.TemporaryDirectory() as work:
            source = Path(work) / "main.go"
            binary = Path(work) / "reference"
            for lesson in PILOT:
                with self.subTest(topic=lesson.topic):
                    source.write_text(lesson.solution())
                    subprocess.run(["go", "build", "-o", binary, source], check=True, timeout=90)
                    for stdin, expected in lesson.examples:
                        result = subprocess.run([binary], text=True, input=stdin+"\n",
                                                capture_output=True, timeout=3, check=True)
                        self.assertEqual(result.stdout, expected+"\n")
                        self.assertEqual(result.stderr, "")


if __name__ == "__main__":
    unittest.main()
