"""The maintenance installer accepts only the exact approved compatible source."""
import sys
from pathlib import Path
import unittest
sys.path.insert(0,str(Path(__file__).resolve().parents[2]/'infra/azure/lifecycle'))
import reader_package as package

class HostPackage(unittest.TestCase):
    def test_deterministic_exact_role_inventory_source_hash_and_no_v1_only_downgrade(self):
        source='1'*40
        read=lambda name:('synthetic fixture bytes for '+name).encode()
        raw=package.encode(source,read)
        self.assertEqual(raw,package.encode(source,read))
        manifest,files=package.decode(raw,package.sha(raw),source)
        self.assertEqual(set(files),set(package.inventory(manifest['format'])))
        for sha,revision in [('0'*64,source),(package.sha(raw),'2'*40)]:
            with self.assertRaises(ValueError):package.decode(raw,sha,revision)
        with self.assertRaises(ValueError):package.manifest_check(dict(manifest,formats=package.FORMATS[:1]))
