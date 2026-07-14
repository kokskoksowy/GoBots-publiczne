package packetbuilder

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"

	translator "GoBots/api/translator"
)

type Builder struct {
	conn  net.Conn
	err   error
	buf   bytes.Buffer
	frame bytes.Buffer
}

type packetOutNotifier interface {
	PacketOut(protocol int, data []byte)
}

type compressionThresholdCarrier interface {
	GetCompressionThreshold() int
}

func Connection(conn net.Conn) *Builder {
	return &Builder{conn: conn}
}

func (b *Builder) WriteVarInt(value int) *Builder {
	if b.err != nil {
		return b
	}

	u := uint32(value)
	for {
		if (u & ^uint32(0x7F)) == 0 {
			b.err = b.buf.WriteByte(byte(u))
			return b
		}

		if err := b.buf.WriteByte(byte((u & 0x7F) | 0x80)); err != nil {
			b.err = err
			return b
		}

		u >>= 7
	}
}

func (b *Builder) WriteString(value string) *Builder {
	if b.err != nil {
		return b
	}

	if len(value) > 32767 {
		b.err = fmt.Errorf("string too long")
		return b
	}

	b.WriteVarInt(len(value))
	if b.err != nil {
		return b
	}

	_, b.err = b.buf.WriteString(value)
	return b
}

func (b *Builder) WriteUnsignedShort(value int) *Builder {
	if b.err != nil {
		return b
	}

	if value < 0 || value > 65535 {
		b.err = fmt.Errorf("unsigned short out of range: %d", value)
		return b
	}

	b.err = binary.Write(&b.buf, binary.BigEndian, uint16(value))
	return b
}

func (b *Builder) WriteLong(value int64) *Builder {
	if b.err != nil {
		return b
	}

	b.err = binary.Write(&b.buf, binary.BigEndian, value)
	return b
}

func (b *Builder) WriteInt(value int32) *Builder {
	if b.err != nil {
		return b
	}

	b.err = binary.Write(&b.buf, binary.BigEndian, value)
	return b
}

func (b *Builder) WriteShort(value int16) *Builder {
	if b.err != nil {
		return b
	}

	b.err = binary.Write(&b.buf, binary.BigEndian, value)
	return b
}

func (b *Builder) WriteDouble(value float64) *Builder {
	if b.err != nil {
		return b
	}

	b.err = binary.Write(&b.buf, binary.BigEndian, value)
	return b
}

func (b *Builder) WriteFloat(value float32) *Builder {
	if b.err != nil {
		return b
	}

	b.err = binary.Write(&b.buf, binary.BigEndian, value)
	return b
}

func (b *Builder) WriteUUID(value [16]byte) *Builder {
	if b.err != nil {
		return b
	}

	msb := binary.BigEndian.Uint64(value[0:8])
	lsb := binary.BigEndian.Uint64(value[8:16])

	b.err = binary.Write(&b.buf, binary.BigEndian, msb)
	if b.err != nil {
		return b
	}

	b.err = binary.Write(&b.buf, binary.BigEndian, lsb)
	return b
}

func (b *Builder) WriteUByte(value byte) *Builder {
	if b.err != nil {
		return b
	}
	b.err = b.buf.WriteByte(value)
	return b
}

func (b *Builder) WriteBool(value bool) *Builder {
	if value {
		return b.WriteUByte(0x01)
	}
	return b.WriteUByte(0x00)
}

func (b *Builder) WriteBytes(value []byte) *Builder {
	if b.err != nil {
		return b
	}

	_, b.err = b.buf.Write(value)
	return b
}

func (b *Builder) SendID(packetID int) {
	if b.err != nil {
		return
	}

	if notifier, ok := b.conn.(packetOutNotifier); ok {
		payload := append([]byte(nil), b.buf.Bytes()...)
		notifier.PacketOut(packetID, payload)
	}

	var id bytes.Buffer
	if err := writeVarIntTo(&id, packetID); err != nil {
		return
	}

	bodyLen := id.Len() + b.buf.Len()

	b.frame.Reset()
	if thresholdConn, ok := b.conn.(compressionThresholdCarrier); ok && thresholdConn.GetCompressionThreshold() >= 0 {
		// Compression enabled: frame = VarInt(packet_length) + VarInt(data_length) + packet_data.
		// For packets below threshold we send uncompressed data with data_length = 0.
		payloadLen := 1 + bodyLen // VarInt(0) is one byte.
		if err := writeVarIntTo(&b.frame, payloadLen); err != nil {
			return
		}
		if err := writeVarIntTo(&b.frame, 0); err != nil {
			return
		}
	} else {
		if err := writeVarIntTo(&b.frame, bodyLen); err != nil {
			return
		}
	}
	if _, err := io.Copy(&b.frame, &id); err != nil {
		return
	}
	if _, err := io.Copy(&b.frame, &b.buf); err != nil {
		return
	}

	if _, err := b.conn.Write(b.frame.Bytes()); err != nil {
		return
	}
}

func (b *Builder) Send(packetName string, SupportedProtocol int) {
	type protocolStateCarrier interface {
		GetProtocol() int
		GetState() string
	}

	conn, ok := b.conn.(protocolStateCarrier)
	if !ok {
		return
	}

	state := conn.GetState()
	protocol := conn.GetProtocol()

	// Check compatibility: find the compatibility group that corresponds to
	// the provided SupportedProtocol (visual tag). If the bot's actual
	// protocol is not in that group, warn the user.
	if entry, found := translator.FindCompatibilityEntry(packetName, SupportedProtocol, state, "out"); found {
		supported := false
		for _, v := range entry.Versions {
			if v == protocol {
				supported = true
				break
			}
		}
		if !supported {
			// Determine range for message
			minV, maxV := entry.Versions[0], entry.Versions[0]
			for _, v := range entry.Versions {
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
			}
			fmt.Printf("OUTGOING packet %s state %s nie jest kompatybilny z %d wspiera tylko %d - %d\n", packetName, state, protocol, minV, maxV)
		}
	}

	packetID := translator.StringToProtocol(packetName, protocol, state, "out")
	if packetID < 0 {
		return
	}

	b.SendID(packetID)
}

// SendWithCandidates chooses a visual supportedProtocol tag from candidates
// that is compatible with the connection's actual protocol when possible.
// If none of the candidates include the actual protocol, the first candidate
// is used as a fallback.
func (b *Builder) SendWithCandidates(packetName string, candidates []int) {
	type protocolStateCarrier interface {
		GetProtocol() int
		GetState() string
	}

	conn, ok := b.conn.(protocolStateCarrier)
	if !ok {
		return
	}

	actual := conn.GetProtocol()
	state := conn.GetState()

	chosen := -1
	// Prefer a candidate whose compatibility group contains the actual protocol
	for _, c := range candidates {
		if entry, found := translator.FindCompatibilityEntry(packetName, c, state, "out"); found {
			for _, v := range entry.Versions {
				if v == actual {
					chosen = c
					break
				}
			}
			if chosen != -1 {
				break
			}
		}
	}
	if chosen == -1 {
		if len(candidates) > 0 {
			chosen = candidates[0]
		} else {
			// no candidates provided, fallback to 0 which will not affect sending logic
			chosen = 0
		}
	}

	b.Send(packetName, chosen)
}

func writeVarIntTo(w io.ByteWriter, value int) error {
	u := uint32(value)
	for {
		if (u & ^uint32(0x7F)) == 0 {
			return w.WriteByte(byte(u))
		}

		if err := w.WriteByte(byte((u & 0x7F) | 0x80)); err != nil {
			return err
		}

		u >>= 7
	}
}
