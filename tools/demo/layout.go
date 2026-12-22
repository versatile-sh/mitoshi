package main

import (
	"bytes"
	"encoding/json"
)

func rowsJSON(body []byte) ([]byte, error) {
	var b bytes.Buffer
	if err := layoutJSON(&b, bytes.TrimSpace(body), 0); err != nil {
		return nil, err
	}
	b.WriteByte('\n')
	return b.Bytes(), nil
}

func layoutJSON(b *bytes.Buffer, body []byte, depth int) error {
	kind := byte(0)
	if len(body) > 0 {
		kind = body[0]
	}
	object := kind == '{' && depth == 0
	if !object && (kind != '[' || depth > 1) {
		return json.Compact(b, body)
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	if _, err := dec.Token(); err != nil {
		return err
	}
	b.WriteByte(kind)
	n := 0
	for ; dec.More(); n++ {
		if n > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n" + "  "[:depth+1])
		if object {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			name, err := json.Marshal(key)
			if err != nil {
				return err
			}
			b.Write(name)
			b.WriteString(": ")
		}
		var item json.RawMessage
		if err := dec.Decode(&item); err != nil {
			return err
		}
		if err := layoutJSON(b, item, depth+1); err != nil {
			return err
		}
	}
	if n > 0 {
		b.WriteString("\n" + "  "[:depth])
	}
	b.WriteByte(map[byte]byte{'{': '}', '[': ']'}[kind])
	return nil
}
