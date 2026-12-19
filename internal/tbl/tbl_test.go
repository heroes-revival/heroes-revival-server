package tbl

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// invented builds a table of n records of the given size.
func invented(n, stride int) []byte {
	b := make([]byte, headerSize+n*stride)
	binary.LittleEndian.PutUint32(b, Magic)
	binary.LittleEndian.PutUint32(b[4:], 67)
	binary.LittleEndian.PutUint32(b[8:], uint32(n))
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint32(b[headerSize+i*stride:], uint32(100+i))
	}
	return b
}

func TestReadWriteKeepsTheBytes(t *testing.T) {
	in := invented(3, 40)
	tab, err := Read(in)
	if err != nil {
		t.Fatal(err)
	}
	if tab.Stride != 40 || len(tab.Rows) != 3 || Int(tab.Rows[2], 0) != 102 {
		t.Fatalf("misread: stride %d rows %d", tab.Stride, len(tab.Rows))
	}
	if !bytes.Equal(tab.Bytes(), in) {
		t.Fatal("writing back changed the table")
	}
}

func TestEditingFields(t *testing.T) {
	tab, _ := Read(invented(1, 64))
	row := tab.Rows[0]
	if err := SetText(row, 8, 24, "2037-12-31 00:00:00"); err != nil {
		t.Fatal(err)
	}
	SetInt(row, 4, -1)
	if Text(row, 8, 24) != "2037-12-31 00:00:00" || Int(row, 4) != -1 {
		t.Fatal("field edits not read back")
	}
	if SetText(row, 8, 4, "toolong") == nil {
		t.Fatal("a text that does not fit was accepted")
	}
	tab.Rows = append(tab.Rows, append([]byte(nil), row...))
	again, _ := Read(tab.Bytes())
	if len(again.Rows) != 2 {
		t.Fatal("record count not updated")
	}
}

func TestRejectsOtherFiles(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("PK\x03\x04 not a table at all, just text...."), invented(3, 40)[:51]} {
		if _, err := Read(b); err == nil {
			t.Errorf("accepted %q", b)
		}
	}
}
