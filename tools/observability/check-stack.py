#!/usr/bin/env python3
"""Exercise locked components locally with synthetic data and bounded containers."""

import argparse
import base64
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen
import zipfile

ROOT = Path(__file__).resolve().parent
LOCK = json.loads((ROOT / 'components.lock.json').read_text())
CONTRACT = json.loads((ROOT / 'contract.json').read_text())


def command(*args):
    return subprocess.check_output(args, text=True).strip()


def request(url, data=None, auth=None):
    headers = {}
    if data is not None:
        data = json.dumps(data).encode()
        headers['Content-Type'] = 'application/json'
    if auth:
        headers['Authorization'] = 'Basic ' + base64.b64encode(auth.encode()).decode()
    with urlopen(Request(url, data, headers), timeout=10) as response:
        return response.read().decode()


def wait_for(check, description):
    deadline = time.monotonic() + 90
    while time.monotonic() < deadline:
        try:
            result = check()
            if result:
                return result
        except (HTTPError, URLError, ConnectionError, TimeoutError):
            pass
        time.sleep(1)
    raise RuntimeError('Timed out waiting for ' + description)


def run(output, plugin_archive, browser_module):
    plugin_bytes = plugin_archive.read_bytes()
    if hashlib.sha256(plugin_bytes).hexdigest() != LOCK['plugin']['sha256']:
        raise ValueError('Plugin checksum differs from lock')
    output.mkdir(parents=True, exist_ok=True)
    prefix = 'm014-fixture-' + secrets.token_hex(4)
    work = Path(tempfile.mkdtemp(prefix=prefix + '-'))
    containers = []
    image = None
    network_created = False
    evidence = {'scope': 'local synthetic Task 1.1 compatibility fixture', 'lock': LOCK,
                'started_utc': datetime.now(timezone.utc).isoformat(), 'checks': {}}
    password = secrets.token_hex(24)
    correlation = '12345678-1234-4234-8234-123456789abc'
    try:
        with zipfile.ZipFile(plugin_archive) as archive:
            for info in archive.infolist():
                target = (work / 'plugin' / info.filename).resolve()
                if not target.is_relative_to(work / 'plugin'):
                    raise ValueError('Unsafe plugin archive path')
            archive.extractall(work / 'plugin')
        plugin_dir = work / 'plugin' / LOCK['plugin']['id']
        plugin_info = json.loads((plugin_dir / 'plugin.json').read_text())
        assert plugin_info['info']['version'] == LOCK['plugin']['version']
        assert plugin_info['dependencies']['grafanaDependency'] == LOCK['plugin']['grafana_dependency']
        assert (plugin_dir / 'MANIFEST.txt').is_file()
        for executable in plugin_dir.glob('*linux_amd64'):
            executable.chmod(0o755)
        for path in (work / 'plugin').rglob('*'):
            os.utime(path, (0, 0))
        os.utime(work / 'plugin', (0, 0))
        dockerfile = ('FROM ' + LOCK['components']['grafana_base']['image'] + '\n'
                      'ARG SOURCE_DATE_EPOCH=0\nCOPY --chown=472:0 plugin/ /var/lib/grafana/plugins/\n')
        (work / 'Dockerfile').write_text(dockerfile)
        image = prefix + '-grafana'
        subprocess.run(['docker', 'build', '--network=none', '--build-arg', 'SOURCE_DATE_EPOCH=0', '-q', '-t', image, str(work)], check=True)
        image_id = command('docker', 'image', 'inspect', image, '--format', '{{.Id}}')
        assert hashlib.sha256(dockerfile.encode()).hexdigest() == LOCK['derived_grafana']['recipe_sha256']
        evidence['derived_grafana'] = {'local_image_config_digest': image_id,
                                     'recipe_sha256': hashlib.sha256(dockerfile.encode()).hexdigest(),
                                     'registry_publication': False}
        command('docker', 'network', 'create', '--internal', prefix)
        network_created = True
        for name in ['alloy', 'victorialogs', 'prometheus', 'grafana']:
            (work / name).mkdir()
            (work / name).chmod(0o777)
        (work / 'logs').mkdir()
        (work / 'logs' / 'fixture.log').touch()
        (work / 'alloy.conf').write_text('''logging { level = "info" }
local.file_match "fixture" {
  path_targets = [{__path__ = "/fixture/*.log"}]
}
loki.source.file "fixture" {
  targets = local.file_match.fixture.targets
  forward_to = [loki.write.fixture.receiver]
}
loki.write "fixture" {
  endpoint { url = "http://victorialogs:9428/insert/loki/api/v1/push?_stream_fields=environment,service&_msg_field=message" }
}
''')
        (work / 'prometheus.yml').write_text('''global:
  scrape_interval: 60s
scrape_configs:
  - job_name: fixture
    static_configs:
      - targets: ["victorialogs:9428", "alloy:12345"]
''')
        (work / 'provisioning').mkdir()
        (work / 'provisioning' / 'datasources').mkdir()
        (work / 'provisioning' / 'datasources' / 'fixture.yaml').write_text('''apiVersion: 1
datasources:
  - name: VictoriaLogs
    uid: victorialogs
    type: victoriametrics-logs-datasource
    access: proxy
    url: http://victorialogs:9428
    isDefault: true
  - name: Prometheus
    uid: prometheus
    type: prometheus
    access: proxy
    url: http://prometheus:9090
''')

        def start(name, port, mounts, args=(), env=(), selected_image=None):
            limits = CONTRACT['resources'][name]
            container = prefix + '-' + name
            containers.append(container)
            argv = ['docker', 'run', '-d', '--name', container, '--network', prefix,
                    '--network-alias', name, '--memory', str(limits['memory_limit_mib']) + 'm',
                    '--cpus', str(limits['cpu_limit_m'] / 1000)]
            for source, destination, readonly in mounts:
                argv.extend(['-v', str(source) + ':' + destination + (':ro' if readonly else '')])
            for value in env:
                argv.extend(['-e', value])
            argv.append(selected_image or LOCK['components'][name]['image'])
            argv.extend(args)
            command(*argv)
            settings = json.loads(command('docker', 'inspect', container))[0]['NetworkSettings']
            address = settings['Networks'][prefix]['IPAddress']
            return 'http://' + address + ':' + str(port)

        vl = start('victorialogs', 9428, [(work / 'victorialogs', '/data', False)],
                   ['-storageDataPath=/data', '-retentionPeriod=3d',
                    '-retention.maxDiskSpaceUsageBytes=1536MiB', '-storage.minFreeDiskSpaceBytes=128MiB',
                    '-memory.allowedBytes=128MiB'])
        prom = start('prometheus', 9090, [(work / 'prometheus', '/prometheus', False),
                     (work / 'prometheus.yml', '/etc/prometheus/prometheus.yml', True)],
                     ['--config.file=/etc/prometheus/prometheus.yml', '--storage.tsdb.retention.time=3d',
                      '--storage.tsdb.retention.size=1GB'])
        alloy = start('alloy', 12345, [(work / 'alloy', '/var/lib/alloy', False),
                      (work / 'alloy.conf', '/etc/alloy/config.alloy', True), (work / 'logs', '/fixture', True)],
                      ['run', '--server.http.listen-addr=0.0.0.0:12345', '--storage.path=/var/lib/alloy', '/etc/alloy/config.alloy'])
        grafana = start('grafana', 3000, [(work / 'grafana', '/var/lib/grafana/data', False),
                        (work / 'provisioning', '/etc/grafana/provisioning', True)],
                        env=['GF_SECURITY_ADMIN_PASSWORD=' + password, 'GF_PATHS_DATA=/var/lib/grafana/data',
                             'GF_PLUGINS_PREINSTALL_DISABLED=true', 'GF_PLUGINS_PUBLIC_KEY_RETRIEVAL_DISABLED=true',
                             'GF_ANALYTICS_REPORTING_ENABLED=false', 'GF_ANALYTICS_CHECK_FOR_UPDATES=false',
                             'GF_LIVE_MAX_CONNECTIONS=0'], selected_image=image_id)
        for address, endpoint in [(vl, '/health'), (prom, '/-/ready'), (alloy, '/-/ready'), (grafana, '/api/health')]:
            wait_for(lambda: request(address + endpoint), endpoint)
        evidence['checks']['four_components_ready'] = True
        auth = 'admin:' + password
        plugin_settings = json.loads(request(grafana + '/api/plugins/' + LOCK['plugin']['id'] + '/settings', auth=auth))
        evidence['plugin_signature'] = plugin_settings.get('signature')
        assert evidence['plugin_signature'] == 'valid', plugin_settings
        evidence['checks']['plugin_signature_valid'] = True
        health = json.loads(request(grafana + '/api/datasources/uid/victorialogs/health', auth=auth))
        assert health['status'] == 'OK', health
        evidence['checks']['datasource_health'] = True
        record = {'timestamp': datetime.now(timezone.utc).isoformat(), 'level': 'info',
                  'service': 'submission-service', 'environment': 'local', 'version': 'fixture',
                  'event': 'submission.verdict.persisted', 'message': 'Synthetic fixture verdict',
                  'correlation_id': correlation, 'submission_id': 1,
                  'attempt_id': '22345678-1234-4234-8234-123456789abc'}
        with (work / 'logs' / 'fixture.log').open('a') as stream:
            stream.write(json.dumps(record) + '\n')
        query = {'from': 'now-15m', 'to': 'now', 'queries': [{'refId': 'A',
                 'datasource': {'type': LOCK['plugin']['id'], 'uid': 'victorialogs'},
                 'expr': 'correlation_id:"' + correlation + '"', 'queryType': 'instant',
                 'maxLines': 20, 'intervalMs': 1000, 'maxDataPoints': 100}]}
        def query_correlated_log():
            value = json.loads(request(grafana + '/api/ds/query', query, auth))
            frames = value.get('results', {}).get('A', {}).get('frames', [])
            for frame in frames:
                fields = [field['name'] for field in frame['schema']['fields']]
                if 'Line' not in fields or 'labels' not in fields:
                    continue
                columns = frame['data']['values']
                lines = columns[fields.index('Line')]
                labels = columns[fields.index('labels')]
                streams = columns[fields.index('streams')]
                for index, line in enumerate(lines):
                    row = labels[index]
                    if row.get('correlation_id') != correlation:
                        continue
                    assert line == record['message'], line
                    for key in ['event', 'correlation_id', 'submission_id', 'attempt_id']:
                        assert row[key] == str(record[key]), (key, row)
                    assert streams[index] == {'environment': 'local', 'service': 'submission-service'}
                    assert row['_stream'] == '{environment="local",service="submission-service"}', row['_stream']
                    return value
            return None

        result = wait_for(query_correlated_log, 'correlated log through Grafana plugin')
        (output / 'query-result.json').write_text(json.dumps(result, indent=2) + '\n')
        evidence['checks']['alloy_victorialogs_grafana_query'] = True
        evidence['checks']['actual_log_row_message_and_diagnostic_fields'] = True
        evidence['checks']['normalized_bounded_stream_fields'] = True
        try:
            request(grafana + '/api/ds/query', query)
            raise AssertionError('Anonymous datasource query unexpectedly succeeded')
        except HTTPError as error:
            assert error.code == 401
        evidence['checks']['anonymous_query_denied'] = True
        if browser_module:
            subprocess.run(['node', str(ROOT / 'explore-fixture.mjs'), browser_module, grafana,
                            str(output / 'explore.png')],
                           env={**os.environ, 'M014_FIXTURE_PASSWORD': password,
                                'M014_FIXTURE_CORRELATION': correlation}, check=True)
            evidence['checks']['authenticated_browser_explore'] = True
        evidence['resource_samples'] = []
        for _ in range(2):
            time.sleep(30)
            sample = command('docker', 'stats', '--no-stream', '--format', '{{json .}}', *containers)
            evidence['resource_samples'].append({'utc': datetime.now(timezone.utc).isoformat(),
                                                 'stats': [json.loads(line) for line in sample.splitlines()]})
        metrics = request(prom + '/metrics')
        evidence['prometheus_storage_metrics'] = [line for line in metrics.splitlines()
            if not line.startswith('#') and line.startswith(('prometheus_tsdb_head_series ', 'prometheus_tsdb_wal_', 'prometheus_tsdb_compactions_total '))]
        evidence['container_stats'] = [json.loads(line) for line in command('docker', 'stats', '--no-stream',
                                         '--format', '{{json .}}', *containers).splitlines()]
        command('docker', 'run', '--rm', '--network=none', '--user=0',
                '-v', str(work) + ':/fixture', '--entrypoint=/bin/sh',
                LOCK['components']['grafana_base']['image'], '-c', 'chmod -R a+rwX /fixture')
        evidence['storage_bytes'] = {name: int(command('du', '-sb', str(work / name)).split()[0])
                                     for name in ['alloy', 'victorialogs', 'prometheus', 'grafana']}
        evidence['container_state'] = {}
        for container in containers:
            value = json.loads(command('docker', 'inspect', container))[0]
            evidence['container_state'][container.removeprefix(prefix + '-')] = {
                'running': value['State']['Running'], 'oom_killed': value['State']['OOMKilled'],
                'restart_count': value['RestartCount'], 'memory_limit_bytes': value['HostConfig']['Memory'],
                'nano_cpus': value['HostConfig']['NanoCpus']}
        evidence['finished_utc'] = datetime.now(timezone.utc).isoformat()
        (output / 'evidence.json').write_text(json.dumps(evidence, indent=2) + '\n')
        print(json.dumps({'checks': evidence['checks'], 'evidence': str(output / 'evidence.json')}))
    finally:
        for container in containers:
            logs = subprocess.run(['docker', 'logs', container], capture_output=True, text=True)
            (output / (container.removeprefix(prefix + '-') + '.log')).write_text(logs.stdout + logs.stderr)
            subprocess.run(['docker', 'rm', '-f', container], capture_output=True)
        if network_created:
            subprocess.run(['docker', 'network', 'rm', prefix], capture_output=True)
        if image:
            subprocess.run(['docker', 'image', 'rm', image], capture_output=True)
        subprocess.run(['docker', 'run', '--rm', '--network=none', '--user=0',
                        '-v', str(work) + ':/fixture', '--entrypoint=/bin/sh',
                        LOCK['components']['grafana_base']['image'], '-c', 'chmod -R a+rwX /fixture'],
                       capture_output=True)
        shutil.rmtree(work)


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--plugin-archive', type=Path, required=True)
    parser.add_argument('--browser-module', help='Absolute path to installed playwright index.mjs')
    args = parser.parse_args()
    run(args.output, args.plugin_archive, args.browser_module)
