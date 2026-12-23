# Test network: bridge 10.77.0.1/24 with simulated devices in namespaces.
ip link add br77 type bridge; ip addr add 10.77.0.1/24 dev br77; ip link set br77 up
mk(){ n=$1; ipn=$2; mac=$3; ip netns add $n; ip link add v$n type veth peer name eth0 netns $n; ip link set v$n master br77 up; ip -n $n link set eth0 address $mac; ip -n $n addr add 10.77.0.$ipn/24 dev eth0; ip -n $n link set eth0 up; ip -n $n link set lo up; ip -n $n route add default via 10.77.0.1; }
mk nas 10 00:11:32:4a:7b:10
mk pc 20 b4:2e:99:12:34:20
mk prn 30 3c:2a:f4:55:66:30
mk cam 40 44:19:b6:77:88:40
mk phone 50 da:a1:19:01:02:50
mk pi 60 dc:a6:32:0a:0b:60
mk wall 70 74:ac:b9:0c:0d:70
mk ttl 80 00:50:56:0e:0f:80
# Devices on the same cable whose address belongs to another network.
far(){ mk $1 250 $3; ip -n $1 addr flush dev eth0; [ "$2" ] && ip -n $1 addr add $2/24 dev eth0; ip -n $1 route add default dev eth0 2>/dev/null; }
far tv 192.168.1.20 a4:cf:12:01:02:20
far quiet 192.168.88.1 48:8f:5a:01:02:88
far swi "" 00:1b:54:01:02:03
