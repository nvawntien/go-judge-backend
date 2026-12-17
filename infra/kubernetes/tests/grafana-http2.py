#!/usr/bin/env python3
"""Real Chromium/Traefik regression for cold HTTP/2 asset bursts.

Arguments: Playwright module, Chromium executable. The disposable TLS fixture
uses its own self-signed certificate; no staging credentials or cloud calls.
"""
import json
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import socket
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import uuid

IMAGE = 'rancher/mirrored-library-traefik@sha256:10cc4f33663c9d71049b71775d0b2ac67c18f7ade489ce9d826acc292d7eb82a'
active = peak = 0
lock = threading.Lock()


class Backend(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        global active, peak
        with lock:
            active += 1
            peak = max(peak, active)
        try:
            if self.path.startswith('/asset/'):
                time.sleep(.5)
            body = b'asset' if self.path.startswith('/asset/') else b'<!doctype html><title>Asset burst</title>'
            self.send_response(200)
            self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            self.wfile.write(body)
        finally:
            with lock:
                active -= 1


backend = ThreadingHTTPServer(('127.0.0.1', 0), Backend)
threading.Thread(target=backend.serve_forever, daemon=True).start()
name = 'astra-grafana-h2-' + uuid.uuid4().hex[:10]
try:
    with tempfile.TemporaryDirectory(prefix='grafana-h2-') as temp:
        path = Path(temp)
        path.chmod(0o755)
        subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
                        '-subj', '/CN=localhost', '-addext', 'subjectAltName=DNS:localhost',
                        '-keyout', str(path / 'key.pem'), '-out', str(path / 'cert.pem')],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        (path / 'key.pem').chmod(0o644)  # Synthetic fixture key in a disposable directory.
        config = {'tls': {'certificates': [{'certFile': '/config/cert.pem', 'keyFile': '/config/key.pem'}]},
                  'http': {'routers': {'grafana': {'rule': 'Host(`localhost`)', 'service': 'grafana',
                                                  'tls': {}, 'middlewares': ['limit']}},
                           'middlewares': {'limit': {'inFlightReq': {'amount': 8}}},
                           'services': {'grafana': {'loadBalancer': {'servers': [
                               {'url': 'http://127.0.0.1:' + str(backend.server_port)}]}}}}}
        (path / 'dynamic.yaml').write_text(json.dumps(config))
        (path / 'browser.mjs').write_text('''
import assert from 'node:assert/strict';
const {chromium} = await import(process.argv[2]);
const browser = await chromium.launch({headless:true, executablePath:process.argv[3]});
try {
  const context = await browser.newContext({ignoreHTTPSErrors:true});
  const page = await context.newPage(), protocols = new Set();
  const cdp = await context.newCDPSession(page); await cdp.send('Network.enable');
  cdp.on('Network.responseReceived', e => protocols.add(e.response.protocol));
  await page.goto(process.argv[4]);
  const statuses = await page.evaluate(() => Promise.all(Array.from({length:40}, (_, i) =>
    fetch('/asset/'+i).then(r=>r.status))));
  console.log(JSON.stringify({mode:process.argv[5],statuses,protocols:[...protocols]}));
  assert.ok(protocols.has('h2'), 'Actual default Chromium HTTP/2 required');
  if (process.argv[5] === 'bounded') assert.ok(statuses.every(s=>s===200), JSON.stringify(statuses));
  else assert.ok(statuses.includes(429), 'Reproduce the unbounded HTTP/2 burst failure');
  console.log(JSON.stringify({mode:process.argv[5],protocol:'h2',ok:statuses.filter(s=>s===200).length,
                             rejected:statuses.filter(s=>s===429).length}));
} finally {await browser.close();}
''')
        for bounded in (False, True):
            with socket.socket() as sock:
                sock.bind(('127.0.0.1', 0))
                port = sock.getsockname()[1]
            args = ['docker', 'run', '-d', '--name', name, '--network', 'host', '--user', '65532',
                    '--read-only', '-v', str(path) + ':/config:ro', IMAGE,
                    '--entrypoints.websecure.address=127.0.0.1:' + str(port),
                    '--providers.file.filename=/config/dynamic.yaml', '--log.level=ERROR']
            if bounded:
                args.append('--entryPoints.websecure.http2.maxConcurrentStreams=8')
            subprocess.run(args, check=True, stdout=subprocess.DEVNULL)
            try:
                deadline = time.monotonic() + 10
                while True:
                    assert time.monotonic() < deadline, 'Traefik startup deadline'
                    try:
                        connection = http.client.HTTPSConnection('localhost', port, timeout=1,
                                                                 context=ssl._create_unverified_context())
                        try:
                            connection.request('GET', '/')
                            response = connection.getresponse()
                            response.read()
                            if response.status == 200:
                                break
                        finally:
                            connection.close()
                    except OSError:
                        assert time.monotonic() < deadline, 'Traefik startup deadline'
                        time.sleep(.1)
                subprocess.run(['node', str(path / 'browser.mjs'), *sys.argv[1:3],
                                'https://localhost:' + str(port), 'bounded' if bounded else 'default'], check=True)
                assert peak <= 8, 'Existing upstream concurrency limit exceeded'
            finally:
                subprocess.run(['docker', 'rm', '-f', name], check=True, stdout=subprocess.DEVNULL)
        print('PASS: default-browser HTTP/2 burst reproduced; native stream cap queues all40 assets; upstream stays <=8')
finally:
    subprocess.run(['docker', 'rm', '-f', name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    backend.shutdown()
    backend.server_close()
