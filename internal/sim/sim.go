// Package sim implements a single Modbus TCP request for a simulated battery monitor.
package sim

import (
	"encoding/binary"
	"io"
	"net"
	"time"
)

// Serve handles one request per connection. Closing l stops Serve.
func Serve(l net.Listener) error {
	start := time.Now()
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer c.Close()
			c.SetDeadline(time.Now().Add(2 * time.Second))
			var req [12]byte
			if _, err := io.ReadFull(c, req[:]); err != nil {
				return
			}
			be := binary.BigEndian
			if be.Uint16(req[2:]) != 0 || be.Uint16(req[4:]) != 6 || req[6] != 1 {
				return
			}
			reply := append([]byte{}, req[:7]...)
			switch {
			case req[7] != 3:
				reply = append(reply, req[7]|0x80, 1)
			case be.Uint16(req[8:]) != 0 || be.Uint16(req[10:]) != 2:
				reply = append(reply, 0x83, 2)
			default:
				sec := int(time.Since(start).Seconds())
				reply = append(reply, 3, 4)
				reply = be.AppendUint16(reply, uint16(12800-sec%100*8))
				reply = be.AppendUint16(reply, uint16(220+sec%40))
			}
			be.PutUint16(reply[4:], uint16(len(reply)-6))
			c.Write(reply)
		}()
	}
}
