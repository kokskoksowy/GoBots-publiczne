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

	packetID := translator.StringToProtocol(packetName, protocol, state, "out")
	if packetID < 0 {
		return
	}

	b.SendID(packetID)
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
