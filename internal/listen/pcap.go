package listen

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"slices"
)

var errPcap = errors.New("unsupported capture format")

const maxFrame = 1 << 16

// readPcap calls emit for every Ethernet frame of a pcap or pcapng stream.
func readPcap(r io.Reader, emit func([]byte)) error {
	br := bufio.NewReaderSize(r, 1<<17)
	magic, err := br.Peek(4)
	if err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(magic) == 0x0a0d0d0a {
		return readPcapng(br, emit)
	}
	h := make([]byte, 24)
	if _, err := io.ReadFull(br, h); err != nil {
		return err
	}
	var o binary.ByteOrder = binary.LittleEndian
	switch o.Uint32(h) {
	case 0xa1b2c3d4, 0xa1b23c4d:
	case 0xd4c3b2a1, 0x4d3cb2a1:
		o = binary.BigEndian
	default:
		return errPcap
	}
	link := o.Uint32(h[20:]) & 0xffff
	for h = h[:16]; ; {
		if _, err := io.ReadFull(br, h); err != nil {
			return end(err)
		}
		n := o.Uint32(h[8:])
		if n > maxFrame*4 {
			return errPcap
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(br, b); err != nil {
			return end(err)
		}
		if b = toEthernet(uint16(link), b); b != nil {
			emit(b)
		}
	}
}

// toEthernet converts the data frames of a Wi-Fi capture. It returns nil for
// what is not a packet of the local network.
func toEthernet(link uint16, b []byte) []byte {
	switch link {
	case 1:
		return b
	case 105: // IEEE 802.11
		if len(b) < 24 || b[0]&0x0c != 0x08 || b[0]&0x40 != 0 {
			return nil
		}
		dst, src, n := b[4:10], b[10:16], 24
		switch b[1] & 3 { // to and from the access point
		case 1:
			dst = b[16:22]
		case 2:
			src = b[16:22]
		case 3:
			return nil
		}
		if b[0]&0x80 != 0 { // quality of service
			n += 2
			if b[1]&0x80 != 0 {
				n += 4
			}
		}
		if b[1]&0x40 != 0 { // header of the encryption, already removed
			n += 8
		}
		if len(b) < n+8 || string(b[n:n+3]) != "\xaa\xaa\x03" {
			return nil
		}
		return slices.Concat(dst, src, b[n+6:])
	}
	return nil
}

// end hides the cut at the end of a capture that was stopped.
func end(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return err
}

func readPcapng(r io.Reader, emit func([]byte)) error {
	var o binary.ByteOrder = binary.LittleEndian
	var links []uint16 // by interface
	h := make([]byte, 12)
	for {
		if _, err := io.ReadFull(r, h[:8]); err != nil {
			return end(err)
		}
		typ, skip := o.Uint32(h), 8
		if typ == 0x0a0d0d0a { // a section, which sets the byte order
			if _, err := io.ReadFull(r, h[8:]); err != nil {
				return end(err)
			}
			if o = binary.LittleEndian; o.Uint32(h[8:]) != 0x1a2b3c4d {
				o = binary.BigEndian
			}
			skip, links = 12, nil
		}
		n := int64(o.Uint32(h[4:]))
		if n < int64(skip)+4 || n > 16<<20 {
			return errPcap
		}
		b := make([]byte, n-int64(skip))
		if _, err := io.ReadFull(r, b); err != nil {
			return end(err)
		}
		b = b[:len(b)-4] // repeated length
		switch {
		case typ == 1 && len(b) >= 8:
			links = append(links, o.Uint16(b))
		case typ == 6 && len(b) >= 20:
			i, size := o.Uint32(b), int(o.Uint32(b[12:]))
			if int(i) < len(links) && size >= 0 && size <= len(b)-20 {
				if f := toEthernet(links[i], b[20:20+size]); f != nil {
					emit(f)
				}
			}
		}
	}
}
