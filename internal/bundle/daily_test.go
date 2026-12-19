package bundle

import (
	"testing"

	"revival/internal/tbl"
)

func TestDailyIslandOpen(t *testing.T) {
	raw := questTable()
	tab, _ := tbl.Read(raw)
	// Row 2 (page 0) becomes a Daily quest with scene 9, which the app lacks.
	tbl.SetInt(tab.Rows[1], questType, QuestTypeDaily)
	tbl.SetInt(tab.Rows[1], questScene, 9)
	tables := Tables{"quest.tbl": tab.Bytes()}

	if err := DailyIslandOpen(map[int32]bool{10: true}).Apply(tables); err != nil {
		t.Fatal(err)
	}
	got, _ := tbl.Read(tables["quest.tbl"])
	daily := got.Rows[1]
	if tbl.Text(daily, questEnd, 24) != PermanentEnd || tbl.Int(daily, questScene) != 0 {
		t.Fatalf("daily quest: end %q scene %d", tbl.Text(daily, questEnd, 24), tbl.Int(daily, questScene))
	}
	if tbl.Text(got.Rows[0], questEnd, 24) != "2014-07-01 00:00:00" {
		t.Fatal("a story quest was changed by the daily rule")
	}

	// A scene the app has stays.
	tbl.SetInt(tab.Rows[1], questScene, 10)
	tables = Tables{"quest.tbl": tab.Bytes()}
	DailyIslandOpen(map[int32]bool{10: true}).Apply(tables)
	got, _ = tbl.Read(tables["quest.tbl"])
	if tbl.Int(got.Rows[1], questScene) != 10 {
		t.Fatal("a scene present in the app was removed")
	}
}
