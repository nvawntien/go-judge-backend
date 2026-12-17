import datetime as dt
import json
import os
from pathlib import Path
import socketserver
import subprocess
import tempfile
import threading
import unittest
import uuid
from unittest.mock import patch

import fixture as f


class ClockTest(unittest.TestCase):
    def test_bound(self):
        start = 1770000000 * f.NS
        before = (start, 0)
        after = (start + 1000000, 1000000)
        result = f.observation(before, after, start, 1000000, None)
        self.assertEqual(result["Skew"], 12000000)
        parsed = dt.datetime.fromisoformat
        self.assertEqual(parsed(result["ValidUntil"]) - parsed(result["CheckedAt"]), dt.timedelta(seconds=5))
        for end, sample, error, previous in [
                (after, start, 0, None), (after, start, f.NS, None),
                (after, start - f.NS, 1, None), (after, start, 1, (start, before)),
                ((start + f.NS, 1), start, 1, None), ((start, 1), start, 1, None)]:
            with self.assertRaises(ValueError):
                f.observation(before, end, sample, error, previous)

    @patch.dict(os.environ, SYSTEM_ID="123", CLOCK_PASSWORD="fixture")
    @patch("fixture.select.select", return_value=([1], [], []))
    @patch("fixture.subprocess.Popen")
    def test_primary(self, run, ready):
        row = b"notification_db|contest_clock|123|t|1800000000000000\n"
        child = run.return_value
        child.stdin.write.side_effect = len
        child.stdout.read.side_effect = [row, row.replace(b"1800", b"1801")]
        primary = f.Primary()
        self.assertEqual(primary(), 1800000000000000000)
        self.assertEqual(primary(), 1801000000000000000)
        run.assert_called_once()
        self.assertEqual(child.stdin.write.call_count, 2)
        self.assertEqual(run.call_args.kwargs["env"]["PGSSLMODE"], "verify-full")
        child.stdout.read.side_effect = None
        for bad in [row.replace(b"|t|", b"|f|"), row.replace(b"123", b"124"), row[:-1], row + row, b""]:
            child.stdout.read.return_value = bad
            with self.assertRaises(ValueError):
                primary()

    @patch.dict(os.environ, SYSTEM_ID="123", CLOCK_PASSWORD="fixture")
    @patch("fixture.select.select", side_effect=[([], [], []), ([1], [], [])])
    @patch("fixture.subprocess.Popen")
    def test_late_response_cannot_cross_sessions(self, run, ready):
        from unittest.mock import MagicMock
        old, new = MagicMock(), MagicMock()
        run.side_effect = [old, new]
        for child in (old, new):
            child.__enter__.return_value = child
            child.stdin.write.side_effect = len
        new.stdout.read.return_value = b"notification_db|contest_clock|123|t|1800000000000000\n"
        ticks = [1800000000000000000 + n for n in (-f.NS, 0, 1000000)]
        with tempfile.TemporaryDirectory() as tmp, patch.object(f, "CLOCK", Path(tmp)/"health"), \
                patch.object(f, "kernel_error", return_value=1000000), \
                patch.object(f.time, "time_ns", side_effect=ticks), \
                patch.object(f.time, "monotonic_ns", side_effect=ticks), \
                patch.object(f.time, "sleep", side_effect=[None, StopIteration]):
            with self.assertRaises(StopIteration):
                f.monitor()
            self.assertEqual(json.loads(f.CLOCK.read_text())["CheckedAt"], f.utc(ticks[1]))
        old.stdout.read.assert_not_called()
        old.kill.assert_called_once()
        new.kill.assert_called_once()

    def test_slow_probe_withdraws_then_recovers(self):
        start = 1770000000 * f.NS
        ticks = [start + i * f.NS + j for i in range(3) for j in (0, 1000000)]
        samples = [start, start + f.NS, start + 2*f.NS]
        ticks[3] += 400000000
        with tempfile.TemporaryDirectory() as tmp, patch.object(f, "CLOCK", Path(tmp)/"health"), \
                patch.object(f, "kernel_error", return_value=1000000), \
                patch.object(f.Primary, "__call__", side_effect=samples), \
                patch.object(f.time, "time_ns", side_effect=ticks), \
                patch.object(f.time, "monotonic_ns", side_effect=ticks):
            observations = []

            def pause(_):
                observations.append(json.loads(f.CLOCK.read_text())["CheckedAt"] if f.CLOCK.exists() else None)
                if len(observations) == 3:
                    raise StopIteration

            with patch.object(f.time, "sleep", side_effect=pause), self.assertRaises(StopIteration):
                f.monitor()
            self.assertEqual(observations, [f.utc(samples[0]), None, f.utc(samples[2])])

    def test_slow_discontinuous_probe_terminates(self):
        self.assert_slow_integrity_failure(wall_jump=3_000_000, primary_offset=20_000_000)

    def test_slow_regressing_primary_terminates(self):
        self.assert_slow_integrity_failure(wall_jump=0, primary_offset=-1_000_000)

    def assert_slow_integrity_failure(self, wall_jump, primary_offset):
        start = 1770000000 * f.NS
        ticks = [start, start + 1_000_000, start + 20_000_000, start + 421_000_000]
        wall = ticks.copy()
        wall[-1] += wall_jump
        with tempfile.TemporaryDirectory() as tmp, patch.object(f, "CLOCK", Path(tmp)/"health"), \
                patch.object(f, "kernel_error", return_value=1_000_000), \
                patch.object(f.Primary, "__call__", side_effect=[start, start + primary_offset]) as probe, \
                patch.object(f.time, "time_ns", side_effect=wall), \
                patch.object(f.time, "monotonic_ns", side_effect=ticks), \
                patch.object(f.time, "sleep") as pause, \
                patch.object(Path, "replace", autospec=True, side_effect=Path.replace) as publish:
            with self.assertRaisesRegex(SystemExit, "clock unavailable"):
                f.monitor()
            self.assertEqual(probe.call_count, 2)
            pause.assert_called_once_with(1)
            publish.assert_called_once_with(f.CLOCK.with_suffix(".new"), f.CLOCK)
            self.assertFalse(f.CLOCK.exists())
            self.assertFalse(f.CLOCK.with_suffix(".new").exists())

    def test_timeout_retries_bounded_and_closed(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(f, "CLOCK", Path(tmp)/"health"), \
                patch.object(f, "kernel_error", return_value=1000000), \
                patch.object(f.Primary, "__call__", side_effect=subprocess.TimeoutExpired("psql", .4)) as probe, \
                patch.object(f.time, "sleep") as pause:
            with self.assertRaises(SystemExit):
                f.monitor()
            self.assertFalse(f.CLOCK.exists())
            self.assertEqual(probe.call_count, 3)
            self.assertEqual(pause.call_count, 2)

    def test_remove_stale(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(f, "CLOCK", Path(tmp)/"health"), \
                patch.object(f, "kernel_error", side_effect=ValueError):
            f.CLOCK.write_text("stale")
            with self.assertRaises(SystemExit):
                f.monitor()
            self.assertFalse(f.CLOCK.exists())


@unittest.skipUnless(os.getenv("SMTP_ATTEMPT"), "supply release smtp-attempt")
class SinkTest(unittest.TestCase):
    def test_real_helper(self):
        with tempfile.TemporaryDirectory() as tmp, socketserver.TCPServer(("127.0.0.1", 0), f.Sink) as server:
            server.receipts = Path(tmp)
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            try:
                for target, accept in [("contest-01@s2.invalid", True), ("contest-01@s2.invalid", False),
                                       ("contest-61@s2.invalid", False), ("test@outside.invalid", False)]:
                    exe = os.environ["SMTP_ATTEMPT"]
                    req = dict(SupervisorPID=os.getpid(), Deadline=f.utc(f.time.time_ns()+4*f.NS),
                               Config=dict(Host="127.0.0.1", Port=server.server_address[1], Security="none",
                                           From=f.SENDER.decode(), Timeout=2*f.NS, HelperPath=exe),
                               Fence=dict(Generation=1, **{k:str(uuid.uuid4()) for k in ("AttemptID","DeliveryID","OwnerID")}),
                               Message=dict(To=target, Subject="Synthetic contest", Body="Starting soon"))
                    proc = subprocess.run([exe], input=json.dumps(req).encode(), capture_output=True, timeout=5, check=True)
                    self.assertEqual(json.loads(proc.stdout)["Outcome"], "relay_accepted" if accept else "permanent_not_accepted")
                receipt, = server.receipts.iterdir()
                self.assertRegex(receipt.read_text(), "^[a-f0-9]{64}$")
            finally:
                server.shutdown()
                thread.join()
