import unittest
from unittest.mock import patch,MagicMock
import native_loop
class PrivateLoopDevices(unittest.TestCase):
 def test_noop_unrelated_commands(self):
  with patch.object(native_loop.os,'mknod') as create:
   native_loop.prepare(('findmnt','--json'));create.assert_not_called()
 def test_host_or_nonprivate_dev_never_written(self):
  with patch.object(native_loop.os,'geteuid',return_value=0),patch.object(native_loop.Path,'exists',return_value=True),patch.object(native_loop.subprocess,'check_output',return_value='devtmpfs\n'),patch.object(native_loop.os,'mknod') as create:
   with self.assertRaises(ValueError):native_loop.prepare(('mount','-o','loop,nodev'))
   create.assert_not_called()
