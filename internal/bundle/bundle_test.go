package bundle

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"revival/internal/datafile"
	"revival/internal/tbl"
	"revival/internal/testutil"
)

// questTable makes an invented quest.tbl: one story quest (page 1) and one event (page 0).
func questTable() []byte {
	const stride = 0x45C
	b := make([]byte, 32+2*stride)
	binary.LittleEndian.PutUint32(b, tbl.Magic)
	binary.LittleEndian.PutUint32(b[8:], 2)
	for i, page := range []int32{1, 0} {
		row := b[32+i*stride:]
		binary.LittleEndian.PutUint32(row, uint32(i+1))
		binary.LittleEndian.PutUint32(row[questPage:], uint32(page))
		copy(row[questStart:], "2014-06-01 00:00:00")
		copy(row[questEnd:], "2014-07-01 00:00:00")
	}
	return b
}

func unpack(t *testing.T, b *Bundle) Tables {
	t.Helper()
	plain, err := datafile.Decode(b.Data, FileName)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(plain[3:]), int64(len(plain)-3))
	if err != nil {
		t.Fatal(err)
	}
	out := Tables{}
	for _, f := range z.File {
		rc, _ := f.Open()
		var buf bytes.Buffer
		buf.ReadFrom(rc)
		rc.Close()
		out[f.Name] = buf.Bytes()
	}
	return out
}

func TestStoryQuestsOpenEventsUntouched(t *testing.T) {
	b, err := Build(Tables{"quest.tbl": questTable(), "item.tbl": []byte("x")}, Rules)
	if err != nil {
		t.Fatal(err)
	}
	got := unpack(t, b)
	tab, _ := tbl.Read(got["quest.tbl"])
	story, event := tab.Rows[0], tab.Rows[1]
	if tbl.Text(story, questStart, 24) != PermanentStart || tbl.Text(story, questEnd, 24) != PermanentEnd {
		t.Fatal("story quest window not opened")
	}
	if tbl.Text(event, questEnd, 24) != "2014-07-01 00:00:00" {
		t.Fatal("event quest was changed")
	}
	if string(got["item.tbl"]) != "x" {
		t.Fatal("other tables were changed")
	}
}

func TestSameInputSameBundle(t *testing.T) {
	a, _ := Build(Tables{"quest.tbl": questTable(), "b.tbl": []byte("1")}, Rules)
	b, _ := Build(Tables{"b.tbl": []byte("1"), "quest.tbl": questTable()}, Rules)
	if a.MD5 != b.MD5 {
		t.Fatal("the bundle depends on more than its content")
	}
}

func TestBaseIsNotModified(t *testing.T) {
	base := Tables{"quest.tbl": questTable()}
	before := append([]byte(nil), base["quest.tbl"]...)
	if _, err := Build(base, Rules); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, base["quest.tbl"]) {
		t.Fatal("Build changed the caller's tables")
	}
}

func TestLoadTablesReadsABuiltBundle(t *testing.T) {
	b, _ := Build(Tables{"quest.tbl": questTable()}, nil)
	path := filepath.Join(testutil.TempDir(t), FileName)
	_ = os.WriteFile(path, b.Data, 0o644)
	got, err := LoadTables(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got["quest.tbl"], questTable()) {
		t.Fatal("tables differ after a round trip")
	}
}

func TestMissingQuestTableIsExplained(t *testing.T) {
	if _, err := Build(Tables{}, Rules); err == nil {
		t.Fatal("expected an error")
	}
}
