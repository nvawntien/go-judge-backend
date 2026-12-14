"""Isolated S2 operator fixture. Run each mode in a separate unprivileged container."""
import ctypes
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import select
import socketserver
import subprocess
import sys
import time

CLOCK = Path("/health/primary.json")
SENDER = b"contest@s2.invalid"
COHORT = {b"contest-%02d@s2.invalid" % n for n in range(1, 61)}
NS = 1_000_000_000


class Timex(ctypes.Structure):
    # Linux x86_64 struct timex, zero modes means query only.
    _fields_ = [("modes", ctypes.c_uint), ("offset", ctypes.c_long),
                ("freq", ctypes.c_long), ("maxerror", ctypes.c_long),
                ("esterror", ctypes.c_long), ("status", ctypes.c_int),
                ("unused", ctypes.c_byte * 256)]


def kernel_error():
    t = Timex()
    if (platform.machine() != "x86_64" or ctypes.CDLL(None).adjtimex(ctypes.byref(t)) != 0
            or t.status & 0x40 or t.maxerror <= 0 or t.esterror < 0):
        raise ValueError("unbounded kernel clock")
    return max(t.maxerror, t.esterror) * 1000


class Primary:
    """One outstanding query. Discard the whole session on a missed response."""
    process = None

    def close(self):
        if self.process is not None:
            with self.process as child:
                child.kill()
            self.process = None

    def __call__(self):
        deadline = time.monotonic() + .4
        if self.process is None:
            env = dict(PATH="/usr/local/bin:/usr/bin:/bin", PGHOST="postgres.astracode-app.svc",
                       PGUSER="contest_clock", PGDATABASE="notification_db", PGSSLMODE="verify-full",
                       PGSSLROOTCERT="/trust/ca.crt", PGPASSWORD=os.environ["CLOCK_PASSWORD"],
                       PGOPTIONS="-c statement_timeout=200 -c search_path=pg_catalog")
            self.process = subprocess.Popen(
                ["psql", "-XAtqw", "-v", "ON_ERROR_STOP=1"], env=env, bufsize=0,
                stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
        child = self.process
        sql = b"""SELECT current_database(),current_user,astra_control.target_id(),
          NOT pg_is_in_recovery() AND current_setting('transaction_read_only')='off',
          (extract(epoch from clock_timestamp())*1000000)::bigint;\n"""
        if child.stdin.write(sql) != len(sql):
            raise ValueError("incomplete query")
        if not select.select([child.stdout], [], [], max(0, deadline - time.monotonic()))[0]:
            raise SlowSample("probe deadline exceeded")
        row = child.stdout.read(256)
        if not row.endswith(b"\n") or row.count(b"\n") != 1:
            raise ValueError("invalid primary response")
        db, user, ident, writable, micros = row.decode().strip().split("|")
        if (db != "notification_db" or user != "contest_clock" or writable != "t"
                or not re.fullmatch("[0-9]{1,20}", ident) or ident != os.environ["SYSTEM_ID"]):
            raise ValueError("wrong primary")
        return int(micros) * 1000


def utc(ns):
    return dt.datetime.fromtimestamp(ns / NS, dt.timezone.utc).isoformat(timespec="microseconds")


class SlowSample(ValueError):
    """A single probe exceeded its timing budget."""


def observation(before, after, sample, error, previous):
    start, mono = before
    end, finish = after
    if (finish <= mono or end <= start or error <= 0
            or abs((end - start) - (finish - mono)) > 2_000_000):
        raise ValueError("clock discontinuity")
    if previous:
        last, prior = previous
        if (sample <= last or start <= prior[0] or mono <= prior[1]
                or abs(start - prior[0] - (mono - prior[1])) > 2_000_000):
            raise ValueError("regression")
    if finish - mono > 400_000_000:
        raise SlowSample("probe deadline exceeded")
    # Include both ends of the measured interval and 10ms for drift and rounding.
    skew = max(abs(sample - start), abs(sample - end)) + error + 10_000_000
    if skew > 500_000_000:
        raise ValueError("skew budget exceeded")
    return dict(CheckedAt=utc(sample), ValidUntil=utc(sample + 5 * NS), Skew=skew)


def monitor():
    probe = Primary()
    try:
        monitor_primary(probe)
    finally:
        probe.close()


def monitor_primary(primary):
    previous = None
    misses = 0
    tmp = CLOCK.with_suffix(".new")
    CLOCK.unlink(missing_ok=True)
    while True:
        try:
            error = kernel_error()
            before = time.time_ns(), time.monotonic_ns()
            sample = primary()
            after = time.time_ns(), time.monotonic_ns()
            record = observation(before, after, sample, max(error, kernel_error()), previous)
            tmp.write_text(json.dumps(record))
            tmp.replace(CLOCK)
            previous = sample, after
            misses = 0
        except (subprocess.TimeoutExpired, SlowSample):
            # Withdraw evidence immediately. Keep the last good monotonic anchor
            # across independent probes and never extend its validity.
            CLOCK.unlink(missing_ok=True)
            tmp.unlink(missing_ok=True)
            primary.close()
            misses += 1
            if misses >= 3:
                raise SystemExit("clock probe deadline repeatedly exceeded") from None
        except Exception:
            CLOCK.unlink(missing_ok=True)
            tmp.unlink(missing_ok=True)
            raise SystemExit("clock unavailable") from None
        time.sleep(1)


class Sink(socketserver.StreamRequestHandler):
    timeout = 3

    def line(self):
        data = self.rfile.readline(4096)
        if not data.endswith(b"\r\n"):
            raise ValueError
        return data[:-2]

    def reply(self, data):
        self.wfile.write(data + b"\r\n")

    def handle(self):
        try:
            self.reply(b"220 isolated")
            if not self.line().startswith((b"EHLO ", b"HELO ")):
                raise ValueError
            self.reply(b"250 isolated")
            if self.line() != b"MAIL FROM:<" + SENDER + b">":
                raise ValueError
            self.reply(b"250 ok")
            rcpt = self.line()
            if not rcpt.startswith(b"RCPT TO:<") or not rcpt.endswith(b">"):
                raise ValueError
            recipient = rcpt[9:-1]
            if recipient not in COHORT:
                raise ValueError
            receipt = self.server.receipts / hashlib.sha256(recipient).hexdigest()
            if receipt.exists():
                raise ValueError
            self.reply(b"250 ok")
            if self.line() != b"DATA":
                raise ValueError
            self.reply(b"354 send")
            message = bytearray()
            while True:
                line = self.line()
                if line == b".":
                    break
                message.extend(line.removeprefix(b".") + b"\r\n")
                if len(message) > 65536:
                    raise ValueError
            headers, _, body = message.partition(b"\r\n\r\n")
            if not body.strip() or b"To: " + recipient not in headers.split(b"\r\n"):
                raise ValueError
            with receipt.open("x") as out:
                out.write(hashlib.sha256(message).hexdigest())
            self.reply(b"250 captured")
            if self.line() == b"QUIT":
                self.reply(b"221 closing")
        except ValueError:
            self.reply(b"550 refused")
        except OSError:
            return


if __name__ == "__main__":
    if sys.argv[1:] == ["clock"]:
        monitor()
    elif sys.argv[1:] == ["sink"]:
        with socketserver.TCPServer(("127.0.0.1", 1025), Sink) as server:
            server.receipts = Path("/receipts")
            server.serve_forever()
    else:
        raise SystemExit(2)
