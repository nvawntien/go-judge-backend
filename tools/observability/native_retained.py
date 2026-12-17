"""Prove pre-retirement log and Prometheus observations survive retained restart.

Uses the existing private Grafana frame/Prometheus HTTP transports. Fresh logs,
fresh up=1, or an unrelated filesystem sentinel cannot satisfy these checks.
"""
import copy
import json
import time
import uuid
from pathlib import Path
from urllib.parse import urlencode

from native_evidence import identity, read_pass
from native_samples import LABELS, SELECTOR, number, stamp, target
from native_supervisor import atomic


MESSAGE = 'Synthetic fixture verdict'
LOG_FIELDS = ('environment', 'service', 'collector', 'event', 'timestamp',
              'submission_id', 'correlation_id', 'attempt_id')


def _log_query(expression, start='now-5m', end='now'):
    return {
        'from': start, 'to': end,
        'queries': [dict(refId='A', datasource=dict(type='victoriametrics-logs-datasource', uid='victorialogs'),
                         expr=expression, queryType='instant', maxLines=2,
                         intervalMs=1000, maxDataPoints=100)]}


def _logs(f, query, observations):
    observation = dict(service='grafana', path='/api/ds/query', request=copy.deepcopy(query))
    observations.append(observation)
    value = f.http('grafana', '/api/ds/query', auth='admin', method='POST', data=query)
    # All sources in this fixture are synthetic; reject a known excluded field
    # before preserving a response that should never contain it.
    assert 'M014_CENTRAL_SENSITIVE_SENTINEL' not in json.dumps(value), 'Excluded synthetic field reached retained query'
    observation['response'] = value
    assert isinstance(value, dict) and isinstance(value.get('results'), dict), 'Grafana results required'
    result = value['results'].get('A')
    assert isinstance(result, dict) and not result.get('error') and result.get('status', 200) == 200, 'Successful datasource result required'
    assert isinstance(result.get('frames'), list), 'Actual datasource frames required'
    rows = []
    for frame in result['frames']:
        fields = [field['name'] for field in frame['schema']['fields']]
        assert len(fields) == len(set(fields)), 'Duplicate Grafana fields'
        values = frame['data']['values']
        assert isinstance(values, list) and len(values) == len(fields), 'Complete Grafana columns required'
        assert all(isinstance(column, list) for column in values), 'Grafana column arrays required'
        assert len({len(column) for column in values}) <= 1, 'Mismatched Grafana column lengths'
        if not {'Time', 'Line', 'labels'} <= set(fields):
            continue
        rows.extend(dict(zip(fields, row)) for row in zip(*values))
    assert 1 <= len(rows) <= 2, 'Bounded actual retained log frame/row required'
    return rows


def _log_identity(row):
    labels = row['labels']
    assert isinstance(labels, dict) and row['Line'] == MESSAGE, 'Expected application message required'
    expected = dict(environment='s3', service='submission-service', collector='alloy', event='submission.verdict.persisted')
    assert all(labels.get(key) == value for key, value in expected.items()), 'Wrong retained log source/event'
    for key in ('correlation_id', 'attempt_id'):
        assert isinstance(labels.get(key), str) and str(uuid.UUID(labels[key])) == labels[key], 'Exact canonical log identity required'
    assert isinstance(labels.get('submission_id'), str) and labels['submission_id'].isdigit() and int(labels['submission_id']) > 0, 'Submission identity required'
    when = number(row['Time'])
    assert when >= 0 and abs(when - stamp(labels['timestamp']) * 1000) < 1, 'Original application log timestamp required'
    return dict(time_ms=when, message=row['Line'], labels=copy.deepcopy(labels))


def _prom(f, expression, at, observations, labels):
    path = '/api/v1/query?' + urlencode(dict(query=expression, time=at))
    observation = dict(service='prometheus', path=path, expression=expression, evaluation_time=at)
    observations.append(observation)
    value = f.http('prometheus', path)
    observation['response'] = value
    assert isinstance(value, dict) and value.get('status') == 'success', 'Successful Prometheus historical query required'
    data = value['data']
    assert data['resultType'] == 'vector' and isinstance(data['result'], list) and len(data['result']) == 1, 'Exact historical metric sample required'
    row = data['result'][0]
    assert row['metric'] == labels, 'Exact historical metric identity required'
    pair = row['value']
    assert isinstance(pair, list) and len(pair) == 2 and abs(number(pair[0]) - at) <= .001, 'Fixed metric evaluation time required'
    number(pair[1])
    return row


def capture(f, before_path):
    """Write one pre-retirement PASS proof; do not overwrite an older capture."""
    before_path = Path(before_path)
    assert not before_path.exists(), 'Never overwrite retained capture'
    proof = dict(status='RUNNING', fixture=identity(f.meta), observations=[])
    try:
        initial = _logs(f, _log_query('service:"submission-service" collector:"alloy" _time:5m | limit 1'), proof['observations'])
        selected = _log_identity(initial[0])
        labels = selected['labels']
        expression = ' '.join(key + ':' + json.dumps(labels[key]) for key in LOG_FIELDS) + ' | limit 2'
        exact = _log_query(expression, str(int(selected['time_ms']) - 1000), str(int(selected['time_ms']) + 1000))
        assert all(_log_identity(row) == selected for row in _logs(f, exact, proof['observations'])), 'Exact pre-retirement log selector required'
        proof['log'] = dict(record=selected, exact_query=exact)
        original = target(f)
        at = time.time()
        assert original['health'] == 'up' and original['lastError'] == '' and at - 70 <= stamp(original['lastScrape']) <= at, 'Fresh original Auth target required'
        up = _prom(f, 'up' + SELECTOR, at, proof['observations'], dict(LABELS, __name__='up'))
        sample = _prom(f, 'timestamp(up' + SELECTOR + ')', at, proof['observations'], LABELS)
        actual = number(sample['value'][1])
        assert number(up['value'][1]) == 1 and stamp(original['lastScrape']) - .001 <= actual <= at and at - actual <= 70, 'Corresponding fresh successful sample required'
        proof['prometheus'] = dict(evaluation_time=at, target=original, up=up, sample_timestamp=sample)
        proof.update(status='PASS', captured_wall_time=time.time(), scope='Actual pre-retirement log record and historical metric; no sentinel/fresh-data substitution')
        return proof
    except BaseException as error:
        proof.update(status='BLOCKED', error=type(error).__name__ + ': ' + str(error))
        raise
    finally:
        atomic(before_path, proof)


def verify(f, before_path, after_path):
    """Query the same old record and fixed historical sample after retained resume."""
    after_path = Path(after_path)
    assert not after_path.exists(), 'Never overwrite retained verification'
    proof = dict(status='RUNNING', fixture=identity(f.meta), observations=[])
    try:
        before = read_pass(before_path)
        assert before['fixture'] == proof['fixture'], 'Same native fixture required'
        assert time.time() >= before['captured_wall_time'], 'Retained proof must follow capture'
        rows = _logs(f, before['log']['exact_query'], proof['observations'])
        assert all(_log_identity(row) == before['log']['record'] for row in rows), 'Original persisted log record not retained'
        original = before['prometheus'];at = original['evaluation_time']
        up = _prom(f, 'up' + SELECTOR, at, proof['observations'], dict(LABELS, __name__='up'))
        sample = _prom(f, 'timestamp(up' + SELECTOR + ')', at, proof['observations'], LABELS)
        assert up == original['up'] and sample == original['sample_timestamp'], 'Original persisted metric sample not retained'
        proof.update(status='PASS', verified_wall_time=time.time(), log=before['log']['record'], prometheus=dict(evaluation_time=at, up=up, sample_timestamp=sample), scope='Same pre-retirement centralized log and historical Prometheus sample returned after retained restart')
        return proof
    except BaseException as error:
        proof.update(status='BLOCKED', error=type(error).__name__ + ': ' + str(error))
        raise
    finally:
        atomic(after_path, proof)
