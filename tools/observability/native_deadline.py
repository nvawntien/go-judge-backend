"""Monotonic assertion deadlines, separate from authorization decision times."""
import time,subprocess


def request_with_deadline(command, timeline, run, *, deadline=None, clock=None, utc=None):
    clock = time.monotonic if clock is None else clock
    utc = time.time if utc is None else utc
    start = clock();started_utc=utc()
    remaining = 8.0 if deadline is None else min(8.0, deadline - start)
    if remaining <= 0:
        raise AssertionError('No request budget remains')
    try:
        response = run([*command, '--max-time', str(remaining)], capture_output=True, text=True,timeout=remaining + .25)
    except subprocess.TimeoutExpired as error:
        response = subprocess.CompletedProcess(command,124,(error.stdout.decode() if isinstance(error.stdout,bytes) else error.stdout) or '',(error.stderr.decode() if isinstance(error.stderr,bytes) else error.stderr) or 'outer transport timeout')
    finish = clock()
    value = dict(exit=response.returncode, status=response.stdout, error=response.stderr)
    timeline.append(dict(started_monotonic=start, finished_monotonic=finish,
                         started_utc=started_utc, request_budget_seconds=remaining,
                         deadline=deadline, timely=deadline is None or finish <= deadline, **value))
    return value


def until_status(request, expected, timeout=2, *, deadline=None, clock=time.monotonic, sleep=time.sleep):
    start = clock()
    end = min(start + timeout, deadline) if deadline is not None else start + timeout
    while clock() < end:
        value = request(deadline=end)
        if clock() <= end and value['exit'] == 0 and value['status'] == str(expected):
            return clock() - start
        if clock() < end:
            sleep(min(.025, end - clock()))
    raise AssertionError('Authorization HTTP observation exceeded assertion deadline')
