package functions

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
)

type chatComponent struct {
	Text      string          `json:"text"`
	Extra     []chatComponent `json:"extra"`
	With      []chatComponent `json:"with"`
	Translate string          `json:"translate"`
}

func DecodeJSONReason(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}

	var c chatComponent
	if err := json.Unmarshal([]byte(input), &c); err == nil {
		return collectChatText(c)
	}

	var arr []chatComponent
	if err := json.Unmarshal([]byte(input), &arr); err == nil {
		var b strings.Builder
		for _, el := range arr {
			b.WriteString(collectChatText(el))
		}
		return b.String()
	}

	var plain string
	if err := json.Unmarshal([]byte(input), &plain); err == nil {
		return plain
	}

	return input
}

func collectChatText(c chatComponent) string {
	var b strings.Builder
	if c.Text != "" {
		b.WriteString(c.Text)
	}
	if c.Translate != "" {
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		b.WriteString(c.Translate)
	}
	for _, w := range c.With {
		b.WriteString(collectChatText(w))
	}
	for _, e := range c.Extra {
		b.WriteString(collectChatText(e))
	}
	return b.String()
}

func DecodeDisconnectReason(input string) string {
	out := DecodeJSONReason(input)
	if out != input {
		return strings.TrimSpace(strings.ReplaceAll(out, "\r", ""))
	}

	idx := strings.Index(input, "data=")
	if idx == -1 {
		return input
	}

	hexData := strings.TrimSpace(input[idx+5:])
	data, err := hex.DecodeString(hexData)
	if err != nil {
		return input
	}

	nbtText, ok := decodeNBTText(data)
	if (!ok || strings.TrimSpace(nbtText) == "") && len(data) > 0 {
		nbtText, ok = decodeNBTAnonymousText(data)
	}
	if !ok || strings.TrimSpace(nbtText) == "" {
		return input
	}
	return strings.TrimSpace(strings.ReplaceAll(nbtText, "\r", ""))
}

func FormatDisconnectReason(input string) string {
	return DecodeDisconnectReason(input)
}

func FormatDisconnectReasonBytes(data []byte) string {
	if len(data) == 0 {
		return ""
	}

	if txt, ok := decodeNBTText(data); ok && strings.TrimSpace(txt) != "" {
		return strings.TrimSpace(strings.ReplaceAll(txt, "\r", ""))
	}

	if txt, ok := decodeNBTAnonymousText(data); ok && strings.TrimSpace(txt) != "" {
		return strings.TrimSpace(strings.ReplaceAll(txt, "\r", ""))
	}

	if s, ok := decodeVarIntStringPayload(data); ok {
		out := DecodeJSONReason(s)
		if out == s {
			return strings.TrimSpace(strings.ReplaceAll(s, "\r", ""))
		}
		return strings.TrimSpace(strings.ReplaceAll(out, "\r", ""))
	}

	return ""
}

func decodeNBTText(data []byte) (string, bool) {
	r := bytes.NewReader(data)
	tagType, err := r.ReadByte()
	if err != nil || tagType != 0x0A {
		return "", false
	}
	_, err = readNBTString(r) // root name
	if err != nil {
		return "", false
	}
	text, err := parseNBTCompoundForText(r)
	if err != nil {
		return "", false
	}
	return text, true
}

func decodeNBTAnonymousText(data []byte) (string, bool) {
	r := bytes.NewReader(data)
	tagType, err := r.ReadByte()
	if err != nil {
		return "", false
	}

	switch tagType {
	case 0x00:
		return "", true
	case 0x08:
		text, err := readNBTString(r)
		if err != nil {
			return "", false
		}
		return text, true
	case 0x09:
		text, err := parseNBTListForText(r)
		if err != nil {
			return "", false
		}
		return text, true
	case 0x0A:
		text, err := parseNBTCompoundForText(r)
		if err != nil {
			return "", false
		}
		return text, true
	default:
		// Fallback for payloads that start directly with named tags.
		r = bytes.NewReader(data)
		text, err := parseNBTNamedTagsForText(r)
		if err != nil {
			return "", false
		}
		return text, true
	}
}

func parseNBTNamedTagsForText(r *bytes.Reader) (string, error) {
	var b strings.Builder
	for {
		t, err := r.ReadByte()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if t == 0x00 {
			break
		}

		name, err := readNBTString(r)
		if err != nil {
			return "", err
		}

		switch t {
		case 0x08:
			val, err := readNBTString(r)
			if err != nil {
				return "", err
			}
			if name == "text" {
				b.WriteString(val)
			}
		case 0x09:
			txt, err := parseNBTListForText(r)
			if err != nil {
				return "", err
			}
			b.WriteString(txt)
		case 0x0A:
			txt, err := parseNBTCompoundForText(r)
			if err != nil {
				return "", err
			}
			b.WriteString(txt)
		default:
			if err := skipNBTValue(r, t); err != nil {
				return "", err
			}
		}
	}
	return b.String(), nil
}

func decodeVarIntStringPayload(data []byte) (string, bool) {
	length, n, ok := readVarIntBytes(data)
	if !ok || length < 0 {
		return "", false
	}
	if n+length != len(data) {
		return "", false
	}
	return string(data[n : n+length]), true
}

func readVarIntBytes(data []byte) (value int, bytesRead int, ok bool) {
	var numRead int
	var result int
	for {
		if numRead >= len(data) || numRead > 4 {
			return 0, 0, false
		}
		read := data[numRead]
		part := int(read & 0x7F)
		result |= part << (7 * numRead)
		numRead++
		if (read & 0x80) == 0 {
			return result, numRead, true
		}
	}
}

func parseNBTCompoundForText(r *bytes.Reader) (string, error) {
	var b strings.Builder
	for {
		t, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if t == 0x00 { // TAG_End
			break
		}

		name, err := readNBTString(r)
		if err != nil {
			return "", err
		}

		switch t {
		case 0x08: // TAG_String
			val, err := readNBTString(r)
			if err != nil {
				return "", err
			}
			if name == "text" {
				b.WriteString(val)
			}
		case 0x0A: // TAG_Compound
			nested, err := parseNBTCompoundForText(r)
			if err != nil {
				return "", err
			}
			b.WriteString(nested)
		case 0x09: // TAG_List
			listText, err := parseNBTListForText(r)
			if err != nil {
				return "", err
			}
			b.WriteString(listText)
		default:
			if err := skipNBTValue(r, t); err != nil {
				return "", err
			}
		}
	}
	return b.String(), nil
}

func parseNBTListForText(r *bytes.Reader) (string, error) {
	elemType, err := r.ReadByte()
	if err != nil {
		return "", err
	}
	var length int32
	if err := binary.Read(r, binary.BigEndian, &length); err != nil {
		return "", err
	}
	var b strings.Builder
	for i := int32(0); i < length; i++ {
		if elemType == 0x0A {
			txt, err := parseNBTCompoundForText(r)
			if err != nil {
				return "", err
			}
			b.WriteString(txt)
			continue
		}
		if elemType == 0x08 {
			txt, err := readNBTString(r)
			if err != nil {
				return "", err
			}
			b.WriteString(txt)
			continue
		}
		if err := skipNBTValue(r, elemType); err != nil {
			return "", err
		}
	}
	return b.String(), nil
}

func readNBTString(r io.Reader) (string, error) {
	var n uint16
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return "", err
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

func skipNBTValue(r *bytes.Reader, t byte) error {
	switch t {
	case 0x01:
		_, err := r.Seek(1, io.SeekCurrent)
		return err
	case 0x02:
		_, err := r.Seek(2, io.SeekCurrent)
		return err
	case 0x03, 0x05:
		_, err := r.Seek(4, io.SeekCurrent)
		return err
	case 0x04, 0x06:
		_, err := r.Seek(8, io.SeekCurrent)
		return err
	case 0x07:
		var n int32
		if err := binary.Read(r, binary.BigEndian, &n); err != nil {
			return err
		}
		_, err := r.Seek(int64(n), io.SeekCurrent)
		return err
	case 0x08:
		_, err := readNBTString(r)
		return err
	case 0x09:
		_, err := parseNBTListForText(r)
		return err
	case 0x0A:
		_, err := parseNBTCompoundForText(r)
		return err
	case 0x0B:
		var n int32
		if err := binary.Read(r, binary.BigEndian, &n); err != nil {
			return err
		}
		_, err := r.Seek(int64(n)*4, io.SeekCurrent)
		return err
	case 0x0C:
		var n int32
		if err := binary.Read(r, binary.BigEndian, &n); err != nil {
			return err
		}
		_, err := r.Seek(int64(n)*8, io.SeekCurrent)
		return err
	}
	return nil
}

func ExtractShowDialogButtons(data []byte) []string {
	var out []string
	// Regular NBT root: TAG_Compound + root name + compound payload.
	{
		r := bytes.NewReader(data)
		tagType, err := r.ReadByte()
		if err == nil && tagType == 0x0A {
			if _, err := readNBTString(r); err == nil {
				collectNBTStrings(r, &out)
			}
		}
	}
	if len(out) > 0 {
		return uniqueNonEmpty(out)
	}

	// anonymousNbt payload: stream of named tags directly (no root name).
	{
		r := bytes.NewReader(data)
		collectNBTStrings(r, &out)
	}
	return uniqueNonEmpty(out)
}

func collectNBTStrings(r *bytes.Reader, out *[]string) {
	for {
		t, err := r.ReadByte()
		if err != nil || t == 0x00 {
			return
		}
		name, err := readNBTString(r)
		if err != nil {
			return
		}
		switch t {
		case 0x08:
			v, err := readNBTString(r)
			if err != nil {
				return
			}
			n := strings.ToLower(name)
			if n == "text" || n == "translate" || strings.Contains(n, "button") || strings.Contains(n, "label") || n == "title" {
				*out = append(*out, strings.TrimSpace(v))
			}
		case 0x0A:
			n := strings.ToLower(name)
			if n == "yes" || n == "no" {
				*out = append(*out, n)
			}
			collectNBTStrings(r, out)
		case 0x09:
			elemType, err := r.ReadByte()
			if err != nil {
				return
			}
			var length int32
			if err := binary.Read(r, binary.BigEndian, &length); err != nil {
				return
			}
			for i := int32(0); i < length; i++ {
				if elemType == 0x0A {
					collectNBTStrings(r, out)
				} else if err := skipNBTValue(r, elemType); err != nil {
					return
				}
			}
		default:
			if err := skipNBTValue(r, t); err != nil {
				return
			}
		}
	}
}

func uniqueNonEmpty(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
