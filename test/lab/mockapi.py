import http.server,json,os,urllib.parse
FILES='/tmp/mock-files' # packages of the "new" version; /tmp/mock-update holds its number
class H(http.server.BaseHTTPRequestHandler):
    def r(s,c,v):
        b=json.dumps(v).encode();s.send_response(c);s.send_header('Content-Length',str(len(b)));s.end_headers();s.wfile.write(b)
    def log(s,b=''):open('/tmp/mockapi.log','a').write(f'{s.command} {s.path} {b}\n')
    def do_GET(s):
        s.log()
        if s.path.startswith('/scarica/'):
            p=os.path.join(FILES,os.path.basename(urllib.parse.unquote(s.path)))
            if not os.path.isfile(p):return s.r(404,{})
            s.send_response(200);s.send_header('Content-Length',str(os.path.getsize(p)));s.end_headers()
            with open(p,'rb') as f:
                while b:=f.read(1<<20):s.wfile.write(b)
            return
        s.r(200,{'versione':open('/tmp/mock-update').read().strip() or '0.1.0-beta.1','pagina':'https://wolmuti.com/x/'})
    def do_POST(s):s.log(s.rfile.read(int(s.headers['Content-Length'])).decode());s.r(200,{'ok':True,'id':1})
    def do_DELETE(s):s.log();s.r(200,{'ok':True})
    def log_message(*a):pass
http.server.ThreadingHTTPServer(('127.0.0.1',8099),H).serve_forever()
