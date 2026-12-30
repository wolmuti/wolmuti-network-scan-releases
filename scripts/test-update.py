#!/usr/bin/env python3
"""Presses the update button of an installed program, without a browser.

usage: test-update.py FOLDER NEW_VERSION PROGRAM [ARG...]
FOLDER holds the packages of the new version. A local server stands in for
wolmuti.com, so nothing leaves this computer. The program is the published
one: the signature of the packages is checked with the real public key.
"""
import http.cookiejar, http.server, json, os, sys, subprocess, threading, time, urllib.parse, urllib.request
folder, want, program = sys.argv[1], sys.argv[2], sys.argv[3:]

class Site(http.server.BaseHTTPRequestHandler):
    def reply(self, body=b'{"ok":true,"id":1}', code=200):
        self.send_response(code); self.send_header('Content-Length', str(len(body))); self.end_headers(); self.wfile.write(body)
    def do_GET(self):
        if self.path.startswith('/scarica/'):
            p = os.path.join(folder, os.path.basename(urllib.parse.unquote(self.path)))
            print('download', os.path.basename(p), flush=True)
            return self.reply(open(p, 'rb').read()) if os.path.isfile(p) else self.reply(b'{}', 404)
        self.reply(json.dumps({'versione': want, 'pagina': 'https://wolmuti.com/'}).encode())
    def do_POST(self): self.rfile.read(int(self.headers['Content-Length'])); self.reply()
    def do_DELETE(self): self.reply()
    def log_message(self, *a): pass

site = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Site)
threading.Thread(target=site.serve_forever, daemon=True).start()
base = f'http://127.0.0.1:{site.server_port}'
env = dict(os.environ, WOLMUTI_API=base, WOLMUTI_FILES=base + '/scarica')
data = {'win32': os.path.join(os.environ.get('APPDATA', ''), 'UniversalNetworkScan'),
        'darwin': os.path.expanduser('~/Library/Application Support/UniversalNetworkScan')}.get(sys.platform, os.path.join(os.environ.get('XDG_CONFIG_HOME') or os.path.expanduser('~/.config'), 'UniversalNetworkScan'))
near = os.path.join(os.path.dirname(os.path.abspath(program[-1] if os.path.isfile(program[-1]) else program[0])), 'dati-data')
if os.path.isdir(near): data = near
running = os.path.join(data, 'running')
if os.path.exists(running): os.remove(running)
if sys.platform == 'darwin': # what opens an app does not pass on the environment
    for k in ('WOLMUTI_API', 'WOLMUTI_FILES'): subprocess.run(['launchctl', 'setenv', k, env[k]], check=True)
subprocess.Popen(program, env=env)

def link():
    for _ in range(150):
        try:
            s = open(running).read()
            if s.startswith('http'): return s
        except OSError: pass
        time.sleep(.2)
    sys.exit(f'the program did not start ({running})')

http_ = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
def api(method, path, body=None):
    r = urllib.request.Request(root + path, method=method, data=None if body is None else json.dumps(body).encode(), headers={'Content-Type': 'application/json', 'X-UNS': '1'})
    b = http_.open(r, timeout=20).read()
    return json.loads(b) if b.strip() else None

url = link(); root = url.split('/?')[0]; http_.open(url, timeout=20).read()
info = api('GET', '/api/state')
old = info['version']; print('running', old)
api('POST', '/api/terms', {'accept': True, 'approve': True, 'daily': False})
api('POST', '/api/clients', {'name': 'Cliente di prova', 'sites': [{'name': 'Sede', 'networks': []}]})
print('found', api('GET', '/api/update'))
api('POST', '/api/update', {'version': want})
for _ in range(240):
    time.sleep(.5)
    try:
        s = open(running).read(); root = s.split('/?')[0]; http_.open(s, timeout=3).read()
        state = api('GET', '/api/state')
        if state['version'] == want: break
    except (OSError, ValueError): pass
else: sys.exit('not updated')
clients = json.dumps(state['clients'])
if 'Cliente di prova' not in clients: sys.exit('data lost: ' + clients)
print('updated', old, '->', want, 'data kept')
try: api('POST', '/api/quit', {})
except OSError: pass # without a screen it has already ended
time.sleep(3)
