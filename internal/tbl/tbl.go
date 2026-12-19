// Package tbl reads and writes the game's binary tables (.tbl files).
//
// A table is a 32-byte header followed by records that all have the same
// size. Numbers are 32-bit little-endian. Text fields have a fixed size and
// end with a zero byte. See docs/data-formats.md.
package tbl

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// Magic is the first number of every table.
const Magic = 0x31071220

const headerSize = 32

// Table is a decoded .tbl file.
type Table struct {
	Header [headerSize]byte
	Stride int      // size of one record in bytes
	Rows   [][]byte // each row is exactly Stride bytes
}

// Read decodes a table. The record size is worked out from the file size.
func Read(data []byte) (*Table, error) {
	if len(data) < headerSize || binary.LittleEndian.Uint32(data) != Magic {
		return nil, errors.New("not a game table")
	}
	count := int(binary.LittleEndian.Uint32(data[8:]))
	body := len(data) - headerSize
	t := &Table{}
	copy(t.Header[:], data)
	if count == 0 {
		if body != 0 {
			return nil, errors.New("empty table with leftover bytes")
		}
		return t, nil
	}
	if body%count != 0 {
		return nil, fmt.Errorf("table size %d does not divide into %d records", body, count)
	}
	t.Stride = body / count
	for i := 0; i < count; i++ {
		start := headerSize + i*t.Stride
		t.Rows = append(t.Rows, append([]byte(nil), data[start:start+t.Stride]...))
	}
	return t, nil
}

// Bytes encodes the table, updating the record count in the header.
func (t *Table) Bytes() []byte {
	var b bytes.Buffer
	header := t.Header
	binary.LittleEndian.PutUint32(header[8:], uint32(len(t.Rows)))
	b.Write(header[:])
	for _, r := range t.Rows {
		b.Write(r)
	}
	return b.Bytes()
}

// Int reads a 32-bit signed number at offset.
func Int(row []byte, offset int) int32 { return int32(binary.LittleEndian.Uint32(row[offset:])) }

// SetInt writes a 32-bit signed number at offset.
func SetInt(row []byte, offset int, v int32) { binary.LittleEndian.PutUint32(row[offset:], uint32(v)) }

// Text reads a zero-ended text field of the given size.
func Text(row []byte, offset, size int) string {
	field := row[offset : offset+size]
	if i := bytes.IndexByte(field, 0); i >= 0 {
		field = field[:i]
	}
	return string(field)
}

// SetText writes a text field, filling the rest with zero bytes. The text
// must leave room for the ending zero byte.
func SetText(row []byte, offset, size int, s string) error {
	if len(s) >= size {
		return fmt.Errorf("text %q does not fit in %d bytes", s, size)
	}
	field := row[offset : offset+size]
	for i := range field {
		field[i] = 0
	}
	copy(field, s)
	return nil
}
