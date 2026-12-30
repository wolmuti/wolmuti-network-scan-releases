"""Simulated devices for the lab. usage: services.py ROLE"""
import socket,threading,sys,http.server,ssl,struct,time,os
r=sys.argv[1]
try:icon=open(f'{os.path.dirname(os.path.abspath(__file__))}/icons/{r}.png','rb').read()
except OSError:icon=b''
def web(port,title,server,tls=False):
    class H(http.server.BaseHTTPRequestHandler):
        server_version=server;sys_version=''
        def do_GET(s):
            if s.path in('/favicon.ico','/img/logo.png') and icon:
                s.send_response(200);s.end_headers();s.wfile.write(icon);return
            link='<link rel="icon" href="/img/logo.png">' if r=='cam' else ''
            b=(f'<html><head><title>{title}</title>{link}</head><body>{title}</body></html>').encode()
            s.send_response(200);s.send_header('Content-Length',str(len(b)));s.end_headers();s.wfile.write(b)
        def log_message(*a):pass
    h=http.server.ThreadingHTTPServer(('',port),H)
    if tls:
        c=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER);c.load_cert_chain('/tmp/lab.crt','/tmp/lab.key');h.socket=c.wrap_socket(h.socket,server_side=True)
    threading.Thread(target=h.serve_forever,daemon=True).start()
def tcp(port,banner=b''):
    s=socket.socket();s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1);s.bind(('',port));s.listen(50)
    def run():
        while 1:
            c,_=s.accept()
            try:c.sendall(banner)
            except OSError:pass
            c.close()
    threading.Thread(target=run,daemon=True).start()
def name(n):return b''.join(bytes([len(p)])+p.encode() for p in n.split('.'))+b'\0'
def mdns(host,ip,svcs,model=''):
    s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1);s.bind(('',5353))
    s.setsockopt(socket.IPPROTO_IP,socket.IP_ADD_MEMBERSHIP,socket.inet_aton('224.0.0.251')+socket.inet_aton(ip))
    def rr(n,t,d):return name(n)+struct.pack('>HHIH',t,1,120,len(d))+d
    def run():
        while 1:
            q,a=s.recvfrom(4096);low=q.lower()
            for sv in svcs:
                if name(sv+'.local')[:-1].lower() in low or b'in-addr' in low and name('.'.join(ip.split('.')[::-1]))[:-1] in q:
                    inst=f'{host}.{sv}.local'
                    if b'in-addr' in low: an=[rr('.'.join(ip.split('.')[::-1])+'.in-addr.arpa',12,name(host+'.local'))];ad=[]
                    else: an=[rr(sv+'.local',12,name(inst))];ad=[rr(inst,33,struct.pack('>HHH',0,0,80)+name(host+'.local')),rr(host+'.local',1,socket.inet_aton(ip))]+([rr(inst,16,bytes([len(model)+3])+b'ty='+model.encode())] if model else [])
                    s.sendto(q[:2]+struct.pack('>HHHHH',0x8400,0,len(an),0,len(ad))+b''.join(an+ad),a);break
    threading.Thread(target=run,daemon=True).start()
def nbns(n,g,mac):
    s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);s.bind(('',137))
    def run():
        while 1:
            q,a=s.recvfrom(1024)
            e=[(n,0,0x0400),(g,0,0x8400),(n,0x20,0x0400)]
            d=bytes([len(e)])+b''.join(x.ljust(15).encode()+bytes([sf])+struct.pack('>H',f) for x,sf,f in e)+bytes.fromhex(mac.replace(':',''))+b'\0'*40
            s.sendto(q[:2]+b'\x84\0\0\0\0\1\0\0\0\0'+q[12:46]+struct.pack('>HHIH',0x21,1,0,len(d))+d,a)
    threading.Thread(target=run,daemon=True).start()
def ssdp(ip,fn,mf,md):
    class H(http.server.BaseHTTPRequestHandler):
        def do_GET(s):
            if s.path=='/i.png':s.send_response(200);s.end_headers();s.wfile.write(icon);return
            b=f'<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device><friendlyName>{fn}</friendlyName><manufacturer>{mf}</manufacturer><modelName>{md}</modelName><iconList><icon><url>/i.png</url></icon></iconList></device></root>'.encode()
            s.send_response(200);s.send_header('Content-Length',str(len(b)));s.end_headers();s.wfile.write(b)
        def log_message(*a):pass
    h=http.server.ThreadingHTTPServer(('',49152),H);threading.Thread(target=h.serve_forever,daemon=True).start()
    s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM);s.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1);s.bind(('',1900))
    s.setsockopt(socket.IPPROTO_IP,socket.IP_ADD_MEMBERSHIP,socket.inet_aton('239.255.255.250')+socket.inet_aton(ip))
    def run():
        while 1:
            q,a=s.recvfrom(2048)
            if b'M-SEARCH' in q:s.sendto(f'HTTP/1.1 200 OK\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\nLOCATION: http://{ip}:49152/d.xml\r\nSERVER: Linux UPnP/1.0\r\n\r\n'.encode(),a)
    threading.Thread(target=run,daemon=True).start()
if r=='nas':
    web(80,'Synology DiskStation','nginx');web(5000,'DiskStation Manager','nginx');web(443,'DiskStation Manager','nginx',True);mdns('archivio','10.77.0.10',['_http._tcp','_smb._tcp','_afpovertcp._tcp'])
if r=='pc': nbns('UFFICIO-PC1','STUDIO','b4:2e:99:12:34:20');tcp(135);tcp(3389)
if r=='prn': web(80,'Brother HL-L2350DW series','debut/1.30');tcp(9100);tcp(515);mdns('stampante-sala','10.77.0.30',['_ipp._tcp','_printer._tcp','_pdl-datastream._tcp'],'Brother HL-L2350DW series')
if r=='cam': web(80,'IP Camera ingresso','App-webs/');tcp(554)
if r=='phone': tcp(62078);mdns('iPhone-di-Marta','10.77.0.50',['_companion-link._tcp'])
if r=='pi': web(8123,'Home Assistant','Python/3.12');tcp(1883);mdns('raspberrypi','10.77.0.60',['_workstation._tcp','_ssh._tcp'])
if r=='ttl': ssdp('10.77.0.80','TV Salone','LG Electronics','OLED55C3');web(8008,'','Chromecast')
print('up',r,flush=True)
while 1: time.sleep(3600)
