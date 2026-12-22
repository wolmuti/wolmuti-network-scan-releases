openssl req -x509 -newkey rsa:2048 -nodes -keyout /tmp/lab.key -out /tmp/lab.crt -days 20 -subj /CN=archivio.local -addext subjectAltName=IP:10.77.0.10 2>/dev/null
for r in nas pc prn cam phone pi ttl; do ip netns exec $r nohup python3 -I /tmp/services.py $r >/tmp/lab-$r.log 2>&1 & echo $! >>/tmp/lab.pids; done
ip netns exec wall iptables -A INPUT -j DROP 2>/dev/null || ip netns exec wall sysctl -qw net.ipv4.icmp_echo_ignore_all=1
ip netns exec pc sysctl -qw net.ipv4.ip_default_ttl=128
