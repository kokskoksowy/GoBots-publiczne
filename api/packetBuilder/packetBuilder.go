package packetbuilder

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	translator "GoBots/api/translator"
)

type compatibilityRule struct {
	Versions []int    `json:"versions"`
	Build    []string `json:"build"`
}

type compatibilityRegistry struct {
	states map[string]map[string]map[string][]compatibilityRule
}

func loadCompatibilityRegistry() compatibilityRegistry {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		return compatibilityRegistry{}
	}

	compatPath := filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "protocol", "compatibility.json"))
	raw, err := os.ReadFile(compatPath)
	if err != nil {
		return compatibilityRegistry{}
	}

	var parsed map[string]map[string]map[string][]compatibilityRule
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return compatibilityRegistry{}
	}

	return compatibilityRegistry{states: parsed}
}

func (r compatibilityRegistry) packetCompatibilityVersions(packetName, state, direction string, supportedVersions ...int) ([]int, bool) {
	if r.states == nil {
		return nil, false
	}

	stateMap, ok := r.states[state]
	if !ok {
		return nil, false
	}

	directionMap, ok := stateMap[direction]
	if !ok {
		return nil, false
	}

	rules, ok := directionMap[packetName]
	if !ok || len(rules) == 0 {
		return nil, false
	}

	merged := make([]int, 0)
	seen := make(map[int]struct{})

	for _, supportedVersion := range supportedVersions {
		for _, rule := range rules {
			if !containsVersion(rule.Versions, supportedVersion) {
				continue
			}

			for _, version := range rule.Versions {
				if _, exists := seen[version]; exists {
					continue
				}
				seen[version] = struct{}{}
				merged = append(merged, version)
			}
			break
		}
	}

	if len(merged) == 0 {
		return nil, false
	}

	return merged, true
}

func containsVersion(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func CheckPacketCompatibility(packetName, state, direction string, protocol int, supportedVersions ...int) ([]int, bool, bool) {
	versions, ok := compatibilityData.packetCompatibilityVersions(packetName, state, direction, supportedVersions...)
	if !ok {
		return nil, false, false
	}
	return versions, true, containsVersion(versions, protocol)
}

func FormatVersionRange(values []int) string {
	if len(values) == 0 {
		return "unknown"
	}
	lowest := values[0]
	highest := values[0]
	for _, value := range values[1:] {
		if value < lowest {
			lowest = value
		}
		if value > highest {
			highest = value
		}
	}
	if lowest == highest {
		return strconv.Itoa(lowest)
	}
	return fmt.Sprintf("%d-%d", highest, lowest)
}

var compatibilityData = loadCompatibilityRegistry()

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

func (b *Builder) Send(packetName string, SupportedProtocol int, supportedVersions ...int) {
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

	compatibilityVersions := append([]int{SupportedProtocol}, supportedVersions...)
	if versions, ok, compatible := CheckPacketCompatibility(packetName, state, "out", protocol, compatibilityVersions...); ok && !compatible {
		fmt.Printf("OUTGOING packet %s state %s nie jest kompatybilny z %d, wspiera tylko %s\n", packetName, state, protocol, FormatVersionRange(versions))
	}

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
