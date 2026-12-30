import socket,threading,os
def sess(c):
    c.sendall(bytes([255,253,24,255,253,31,255,251,1,255,251,3])+b'Router di prova\r\nlogin: ')
    buf=b'';log=open('/tmp/telnet.log','ab')
    while 1:
        d=c.recv(500)
        if not d:break
        log.write(repr(d).encode()+b'\n');log.flush()
        if bytes([255,251,24]) in d:c.sendall(bytes([255,250,24,1,255,240]))
        if d[0]!=255:
            c.sendall(d.replace(b'\r\0',b'\r\nricevuto\r\n> '))
s=socket.socket();s.setsockopt(1,2,1);s.bind(('',23));s.listen()
while 1:threading.Thread(target=sess,args=(s.accept()[0],),daemon=True).start()
