#!/usr/bin/env python3
"""Bounded regression of the rendered native route using the accepted Traefik image.

The local backend models authentication denial/acceptance; this is proxy regression,
not Grafana browser acceptance. No cloud or historical acceptance campaign runs.
"""
import concurrent.futures
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading
import time
import uuid
import yaml

IMAGE = 'rancher/mirrored-library-traefik@sha256:10cc4f33663c9d71049b71775d0b2ac67c18f7ade489ce9d826acc292d7eb82a'
docs = list(yaml.safe_load_all(Path(sys.argv[1]).read_text()))
route = next(d for d in docs if d['kind'] == 'IngressRoute' and d['metadata']['name'] == 'grafana-on-demand')
r = route['spec']['routes'][0]
assert route['spec']['tls'] == {'secretName': 'tester-tls'}
names = [m['name'] for m in r['middlewares']]
assert names == ['observability-operator-concurrency', 'observability-operator-buffer']
middleware = {n: next(d['spec'] for d in docs if d['kind'] == 'Middleware' and d['metadata']['name'] == n) for n in names}
assert middleware[names[0]] == {'inFlightReq': {'amount': 8}}
assert middleware[names[1]]['buffering'] == dict(maxRequestBodyBytes=1048576, memRequestBodyBytes=1048576, maxResponseBodyBytes=4194304, memResponseBodyBytes=4194304)
transport_name = r['services'][0]['serversTransport']
transport = next(d['spec'] for d in docs if d['kind'] == 'ServersTransport' and d['metadata']['name'] == transport_name)
assert transport == {'forwardingTimeouts': dict(dialTimeout='2s', responseHeaderTimeout='5s', idleConnTimeout='5s')}
assert r['services'][0]['name'] == 'grafana' and r['services'][0]['port'] == 3000
assert not any(x in json.dumps(route) for x in ('ipAllowList', 'clientAuth', 'operator-session'))
release = threading.Event()
condition = threading.Condition()
active = 0


class Backend(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        global active
        if self.headers.get('Cookie') != 'grafana_session=synthetic':
            self.send_response(401); self.end_headers(); return
        if self.path.endswith('/hold'):
            with condition:
                active += 1; condition.notify_all()
            release.wait(3)
        if self.path.endswith('/delay'):
            time.sleep(6)
        body = b'x' * (4194304 + 1) if self.path.endswith('/large') else b'authenticated'
        self.send_response(200); self.send_header('Content-Length', str(len(body))); self.end_headers()
        try:
            self.wfile.write(body)
        except (BrokenPipeError, ConnectionResetError):
            pass

    do_POST = do_GET


backend = ThreadingHTTPServer(('127.0.0.1', 0), Backend)
threading.Thread(target=backend.serve_forever, daemon=True).start()
with socket.socket() as s:
    s.bind(('127.0.0.1', 0)); port = s.getsockname()[1]
name = 'astra-grafana-route-' + uuid.uuid4().hex[:10]
try:
    with tempfile.TemporaryDirectory(prefix='grafana-route-') as temp:
        path = Path(temp); path.chmod(0o755)
        dynamic = {'http': {'routers': {'grafana': {'entryPoints': ['websecure'], 'rule': r['match'], 'middlewares': names, 'service': 'grafana'}},
                           'middlewares': middleware, 'serversTransports': {transport_name: transport},
                           'services': {'grafana': {'loadBalancer': {'servers': [{'url': 'http://127.0.0.1:' + str(backend.server_port)}], 'serversTransport': transport_name}}}}}
        config = path / 'dynamic.yaml'; config.write_text(yaml.safe_dump(dynamic)); config.chmod(0o644)
        subprocess.run(['docker', 'run', '-d', '--name', name, '--network', 'host', '--user', '65532', '--read-only', '-v', str(path) + ':/config:ro', IMAGE,
                        '--entrypoints.websecure.address=127.0.0.1:' + str(port), '--providers.file.filename=/config/dynamic.yaml', '--log.level=ERROR'], check=True, stdout=subprocess.DEVNULL)

        def request(url='/grafana/api/user', authenticated=True, method='GET', body=None, host='staging.astracode.app'):
            c = http.client.HTTPConnection('127.0.0.1', port, timeout=8)
            headers = {'Host': host}
            if authenticated: headers['Cookie'] = 'grafana_session=synthetic'
            try:
                c.request(method, url, body=body, headers=headers); response = c.getresponse(); response.read(); return response.status
            finally:
                c.close()

        deadline = time.monotonic() + 15
        while True:
            try:
                if request() == 200: break
            except OSError:
                pass
            assert time.monotonic() < deadline, 'Traefik route did not start'
            time.sleep(.1)
        assert request(authenticated=False) == 401
        assert request('/unrelated') == 404 and request(host='unrelated.invalid') == 404
        assert request('/grafana/api/live') == 404
        assert request('/grafana/metrics') == 404
        assert request(method='POST', body=b'x' * (1048576 + 1)) == 413
        assert request('/grafana/large') == 500
        with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
            held = [pool.submit(request, '/grafana/hold') for _ in range(8)]
            with condition:
                assert condition.wait_for(lambda: active == 8, timeout=2), 'eight actual upstream requests required'
            assert request('/grafana/ninth') == 429
            release.set()
            assert all(f.result() == 200 for f in held)
        started = time.monotonic()
        assert request('/grafana/delay') == 504
        assert 4.5 <= time.monotonic() - started < 7
        print('PASS: rendered bounds/transport, 401/authenticated routing, unrelated/live denial, 413 request limit, response bound, 8 concurrent/429 ninth, 5s upstream timeout')
finally:
    release.set()
    subprocess.run(['docker', 'rm', '-f', name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    backend.shutdown(); backend.server_close()
