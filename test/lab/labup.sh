openssl req -x509 -newkey rsa:2048 -nodes -keyout /tmp/lab.key -out /tmp/lab.crt -days 20 -subj /CN=archivio.local -addext subjectAltName=IP:10.77.0.10 2>/dev/null
for r in tv swi; do ip netns exec $r nohup python3 -I "$(dirname "$0")/foreign.py" $r >/tmp/lab-$r.log 2>&1 & echo $! >>/tmp/lab.pids; done
for r in nas pc prn cam phone pi ttl; do ip netns exec $r nohup python3 -I "$(dirname "$0")/services.py" $r >/tmp/lab-$r.log 2>&1 & echo $! >>/tmp/lab.pids; done
ip netns exec wall iptables -A INPUT -j DROP 2>/dev/null || ip netns exec wall sysctl -qw net.ipv4.icmp_echo_ignore_all=1
ip netns exec pc sysctl -qw net.ipv4.ip_default_ttl=128
D=$(cd "$(dirname "$0")"; pwd); mkdir -p /run/sshd /tmp/smb; chmod 777 /tmp/smb
bg(){ setsid nohup "$@" >/dev/null 2>&1 & echo $! >>/tmp/lab.pids; }
bg ip netns exec nas unshare -u sh -c 'hostname archivio; exec /usr/sbin/sshd -D -f /tmp/lab-ssh/conf'
bg ip netns exec pi unshare -u sh -c 'hostname raspberrypi; exec /usr/sbin/sshd -D -f /tmp/lab-ssh/conf'
ip netns exec nas smbd -D -s "$D/smb.conf"
bg ip netns exec nas snmpd -f -C -c "$D/snmpd.conf" udp:161
bg ip netns exec cam python3 -I "$D/telnetd.py"
Xvfb :90 -screen 0 1024x700x24 >/dev/null 2>&1 & echo $! >>/tmp/lab.pids; sleep 1
DISPLAY=:90 bg xclock -geometry 200x200+60+60; DISPLAY=:90 bg xterm -geometry 60x14+300+120
printf 'vncpass\nvncpass\n\n' | vncpasswd /tmp/lab-vncpass >/dev/null 2>&1
bg ip netns exec pc x0vncserver -display :90 -rfbport 5900 -localhost no -PasswordFile /tmp/lab-vncpass -AlwaysShared
