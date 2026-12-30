package listen

import (
	"context"
	"encoding/binary"
	"net"
	"time"

	"golang.org/x/sys/unix"
)

func htons(v uint16) uint16 { return v<<8 | v>>8 }

// canCapture reports whether this process may read the network directly.
func canCapture() bool {
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return false
	}
	unix.Close(fd)
	return true
}

// capture passes every frame received on an interface to emit, and sends the
// frames that arrive on the channel.
func capture(ctx context.Context, ifi *net.Interface, emit func([]byte), send <-chan []byte) error {
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW|unix.SOCK_CLOEXEC, int(htons(unix.ETH_P_ALL)))
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err := unix.Bind(fd, &unix.SockaddrLinklayer{Protocol: htons(unix.ETH_P_ALL), Ifindex: ifi.Index}); err != nil {
		return err
	}
	unix.SetsockoptPacketMreq(fd, unix.SOL_PACKET, unix.PACKET_ADD_MEMBERSHIP, &unix.PacketMreq{Ifindex: int32(ifi.Index), Type: unix.PACKET_MR_PROMISC})
	unix.SetsockoptInt(fd, unix.SOL_PACKET, unix.PACKET_AUXDATA, 1)
	unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_RCVBUF, 4<<20)
	unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Usec: 200000})
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case b := <-send:
				unix.Write(fd, b)
			case <-done:
				return
			}
		}
	}()
	buf, oob := make([]byte, maxFrame), make([]byte, 256)
	for ctx.Err() == nil {
		n, on, _, from, err := unix.Recvmsg(fd, buf[4:], oob, 0)
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err == unix.ENETDOWN {
			time.Sleep(time.Second)
			continue
		}
		if err != nil {
			return err
		}
		if a, ok := from.(*unix.SockaddrLinklayer); ok && a.Pkttype == unix.PACKET_OUTGOING || n < 14 {
			continue
		}
		b := buf[4 : 4+n]
		if tag := vlanTag(oob[:on]); tag != nil { // the system removed it from the frame
			copy(buf, buf[4:16])
			copy(buf[12:16], tag)
			b = buf[:4+n]
		}
		emit(b)
	}
	return nil
}

func vlanTag(oob []byte) []byte {
	msgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return nil
	}
	for _, m := range msgs { // struct tpacket_auxdata
		if m.Header.Level == unix.SOL_PACKET && m.Header.Type == unix.PACKET_AUXDATA && len(m.Data) >= 20 &&
			binary.NativeEndian.Uint32(m.Data)&unix.TP_STATUS_VLAN_VALID != 0 {
			t := make([]byte, 4)
			binary.BigEndian.PutUint16(t, 0x8100)
			binary.BigEndian.PutUint16(t[2:], binary.NativeEndian.Uint16(m.Data[16:]))
			return t
		}
	}
	return nil
}
