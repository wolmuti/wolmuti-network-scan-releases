import http.server,json
class H(http.server.BaseHTTPRequestHandler):
    def r(s,c,v):
        b=json.dumps(v).encode();s.send_response(c);s.send_header('Content-Length',str(len(b)));s.end_headers();s.wfile.write(b)
    def log(s,b=''):open('/tmp/mockapi.log','a').write(f'{s.command} {s.path} {b}\n')
    def do_GET(s):s.log();s.r(200,{'versione':'0.1.0-beta.2','pagina':'https://wolmuti.com/x/'} if open('/tmp/mock-update').read().strip()=='1' else {'versione':'0.1.0-beta.1'})
    def do_POST(s):s.log(s.rfile.read(int(s.headers['Content-Length'])).decode());s.r(200,{'ok':True,'id':1})
    def do_DELETE(s):s.log();s.r(200,{'ok':True})
    def log_message(*a):pass
http.server.ThreadingHTTPServer(('127.0.0.1',8099),H).serve_forever()
