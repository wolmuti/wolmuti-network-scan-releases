"""Devices that share the cable but have an address of another class.

tv   answers mDNS queries like a smart TV with a fixed address
swi  has no address and sends LLDP, CDP, DHCP, MikroTik and Ubiquiti packets
"""
import socket, struct, sys, threading, time

MAC = bytes.fromhex('001b54010203')


def raw():
    s = socket.socket(socket.AF_PACKET, socket.SOCK_RAW)
    s.bind(('eth0', 0))
    return s


def tlv(t, v): return struct.pack('>H', t << 9 | len(v)) + v


def el(t, v, whole=True): return struct.pack('>HH', t, len(v) + (4 if whole else 0)) + v


def udp(src, mac, sport, dport, data):
    u = struct.pack('>HHHH', sport, dport, 8 + len(data), 0) + data
    h = struct.pack('>BBHHHBBH4s4s', 0x45, 0, 20 + len(u), 1, 0, 64, 17, 0, socket.inet_aton(src), b'\xff' * 4)
    c = sum(struct.unpack('>10H', h))
    c = (c & 0xffff) + (c >> 16)
    c = ~((c & 0xffff) + (c >> 16)) & 0xffff
    return b'\xff' * 6 + mac + b'\x08\x00' + h[:10] + struct.pack('>H', c) + h[12:] + u


def switch():
    s = raw()
    lldp = b'\x01\x80\xc2\x00\x00\x0e' + MAC + b'\x88\xcc' + tlv(1, b'\x04' + MAC) + tlv(2, b'\x05Gi1') + tlv(3, b'\0\x78') + \
        tlv(5, b'switch-magazzino') + tlv(6, b'Switch di prova 24 porte') + tlv(8, b'\x05\x01\xac\x14\x05\x02\x02\0\0\0\x01\0') + b'\0\0'
    body = b'\x02\xb4\0\0' + el(1, b'centralino') + el(2, struct.pack('>IBBBH4s', 1, 1, 1, 0xcc, 4, socket.inet_aton('10.99.0.7'))) + el(6, b'cisco WS-C2960')
    cdp = b'\x01\x00\x0c\xcc\xcc\xcc' + bytes.fromhex('001b54aabbcc') + struct.pack('>H', 8 + len(body)) + b'\xaa\xaa\x03\0\0\x0c\x20\0' + body
    pm = bytes.fromhex('b4fbe4000001')
    dhcp = struct.pack('>BBBBIHH', 1, 1, 6, 0, 7, 0, 0) + b'\0' * 16 + pm + b'\0' * 10 + b'\0' * 192 + bytes.fromhex('63825363') + \
        b'\x35\x01\x01' + b'\x0c\x0btablet-sala' + b'\x3c\x0fandroid-dhcp-14' + b'\xff'
    mk = bytes.fromhex('48a98a000009')
    mndp = b'\0\0\0\0' + el(1, mk, False) + el(5, b'router-cantiere', False) + el(12, b'RB750Gr3', False)
    um = bytes.fromhex('788a20000005')
    ip = socket.inet_aton('192.168.7.5')
    ubnt = b'\x01\0' + b''.join(struct.pack('>BH', t, len(v)) + v for t, v in [(2, um + ip), (0x0b, b'AP-ufficio'), (0x0c, b'U6-Lite')])
    ubnt = ubnt[:2] + struct.pack('>H', len(ubnt) - 2) + ubnt[2:]
    while True:
        for f in (lldp, cdp, udp('0.0.0.0', pm, 68, 67, dhcp), udp('172.16.9.1', mk, 5678, 5678, mndp), udp('192.168.7.5', um, 10001, 10001, ubnt)):
            s.send(f)
        time.sleep(3)


def name(n): return b''.join(bytes([len(p)]) + p.encode() for p in n.split('.')) + b'\0'


def tv():
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(('', 5353))
    s.setsockopt(socket.IPPROTO_IP, socket.IP_ADD_MEMBERSHIP, socket.inet_aton('224.0.0.251') + socket.inet_aton('192.168.1.20'))
    s.setsockopt(socket.IPPROTO_IP, socket.IP_MULTICAST_IF, socket.inet_aton('192.168.1.20'))
    inst = name('TV-salone._googlecast._tcp.local')
    a = struct.pack('>HHHHHH', 0, 0x8400, 0, 3, 0, 0)
    a += name('_googlecast._tcp.local') + struct.pack('>HHIH', 12, 1, 120, len(inst)) + inst
    srv = struct.pack('>HHH', 0, 0, 8009) + name('TV-salone.local')
    a += inst + struct.pack('>HHIH', 33, 1, 120, len(srv)) + srv
    a += name('TV-salone.local') + struct.pack('>HHIH4s', 1, 1, 120, 4, socket.inet_aton('192.168.1.20'))
    while True:
        q, src = s.recvfrom(9000)
        if q[2] & 0x80 == 0 and b'_googlecast' in q:
            s.sendto(a, ('224.0.0.251', 5353))


{'tv': tv, 'swi': switch}[sys.argv[1]]()
