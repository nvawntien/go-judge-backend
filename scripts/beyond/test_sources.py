import io
import json
import stat
import unittest
import zipfile

from sources import exclusions, validate_zip


def bundle(names):
    out = io.BytesIO()
    with zipfile.ZipFile(out, "w") as archive:
        for name in names:
            archive.writestr(name, b"synthetic")
    return out.getvalue()


class SourceTests(unittest.TestCase):
    def test_pairs_and_crc(self):
        valid = bundle(["2.out", "2.in", "1.in", "1.out"])
        self.assertEqual(validate_zip(valid), 2)
        with self.assertRaises(zipfile.BadZipFile):
            validate_zip(valid.replace(b"synthetic", b"corrupted", 1))

    def test_reject_unsupported(self):
        link = zipfile.ZipInfo("1.out")
        link.external_attr = (stat.S_IFLNK | 0o777) << 16
        for names in ([], ["1.in"], ["2.in", "2.out"], ["1.in", "2.out"],
                      ["1.in", link], ["../1.in", "1.out"], ["1.in", "01.out"]):
            with self.subTest(names=names), self.assertRaises(ValueError):
                validate_zip(bundle(names))

    def test_interactive_rows_remain_excluded(self):
        rows = "".join(f"| {num} | Example |\n" for num in range(1000, 1086)).encode()
        marked = json.dumps({str(num): {} for num in range(1000, 1080)})
        self.assertIn("1085", exclusions(rows, marked))
        with self.assertRaises(ValueError):
            exclusions(rows, "{}")
