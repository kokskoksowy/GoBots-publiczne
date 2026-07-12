package packetread

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
)

func ReadPacket(reader *bufio.Reader, compressionThreshold int) (int, []byte, error) {
	length, err := ReadVarInt(reader)
	if err != nil {
		return 0, nil, err
	}

	packetData := make([]byte, length)
	if _, err := io.ReadFull(reader, packetData); err != nil {
		return 0, nil, err
	}

	if compressionThreshold >= 0 {
		packetData, err = decodeCompressedPacket(packetData)
		if err != nil {
			return 0, nil, err
		}
	}

	packetReader := bufio.NewReader(bytesReader(packetData))
	packetID, err := ReadVarInt(packetReader)
	if err != nil {
		return 0, nil, err
	}

	rest, err := io.ReadAll(packetReader)
	if err != nil {
		return 0, nil, err
	}

	return packetID, rest, nil
}

func decodeCompressedPacket(frame []byte) ([]byte, error) {
	frameReader := bufio.NewReader(bytesReader(frame))
	dataLength, err := ReadVarInt(frameReader)
	if err != nil {
		return nil, err
	}

	rest, err := io.ReadAll(frameReader)
	if err != nil {
		return nil, err
	}

	if dataLength == 0 {
		return rest, nil
	}

	zr, err := zlib.NewReader(bytes.NewReader(rest))
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	uncompressed, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}

	if len(uncompressed) != dataLength {
		return nil, fmt.Errorf("invalid uncompressed length: got %d want %d", len(uncompressed), dataLength)
	}

	return uncompressed, nil
}

func ReadVarInt(r io.ByteReader) (int, error) {
	var numRead int
	var result int

	for {
		if numRead > 5 {
			return 0, fmt.Errorf("varint too big")
		}

		read, err := r.ReadByte()
		if err != nil {
			return 0, err
		}

		value := int(read & 0x7F)
		result |= value << (7 * numRead)

		numRead++
		if (read & 0x80) == 0 {
			break
		}
	}

	return result, nil
}

func ReadUUID(r io.Reader) ([16]byte, error) {
	var out [16]byte
	_, err := io.ReadFull(r, out[:])
	return out, err
}

func ReadString(r io.Reader) (string, error) {
	br, ok := r.(io.ByteReader)
	if !ok {
		return "", fmt.Errorf("reader does not implement io.ByteReader")
	}

	length, err := ReadVarInt(br)
	if err != nil {
		return "", err
	}
	if length < 0 {
		return "", fmt.Errorf("invalid string length: %d", length)
	}

	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}

	return string(buf), nil
}

func ReadLong(r io.Reader) (int64, error) {
	var value int64
	err := binary.Read(r, binary.BigEndian, &value)
	return value, err
}

func ReadInt(r io.Reader) (int32, error) {
	var value int32
	err := binary.Read(r, binary.BigEndian, &value)
	return value, err
}

func ReadShort(r io.Reader) (int16, error) {
	var value int16
	err := binary.Read(r, binary.BigEndian, &value)
	return value, err
}

func ReadFloat(r io.Reader) (float32, error) {
	var value float32
	err := binary.Read(r, binary.BigEndian, &value)
	return value, err
}

func ReadDouble(r io.Reader) (float64, error) {
	var value float64
	err := binary.Read(r, binary.BigEndian, &value)
	return value, err
}

func ReadByte(r io.Reader) (byte, error) {
	var b [1]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return b[0], nil
}

func ReadBool(r io.Reader) (bool, error) {
	var b [1]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return false, err
	}
	return b[0] != 0, nil
}

type byteSliceReader struct {
	data []byte
	pos  int
}

func bytesReader(data []byte) *byteSliceReader {
	return &byteSliceReader{data: data}
}

func (r *byteSliceReader) ReadByte() (byte, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}

	b := r.data[r.pos]
	r.pos++
	return b, nil
}

func (r *byteSliceReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}

	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
