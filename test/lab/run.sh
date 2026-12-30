cd "$(dirname "$0")/../.." && go build -ldflags "-X main.version=$(cat VERSION)" -o /tmp/uns . || exit 1
[ -f /tmp/uns.pid ] && kill $(cat /tmp/uns.pid) 2>/dev/null; sleep .4
[ "$1" = keep ] || rm -rf /tmp/uns-data
cd /tmp; WOLMUTI_API=http://127.0.0.1:8099 WOLMUTI_FILES=http://127.0.0.1:8099/scarica UNS_DATA_DIR=/tmp/uns-data nohup /tmp/uns -no-window -port 7788 > /tmp/uns.out 2>&1 & echo $! >/tmp/uns.pid; sleep 1
