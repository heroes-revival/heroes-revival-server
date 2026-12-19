package masters

import (
	"strings"
	"testing"
)

func TestEvents(t *testing.T) {
	tables := InventedBattleTables()
	ev, err := LoadEvents(tables, []EventChoice{{Quest: 4, StageByStage: true}})
	if err != nil {
		t.Fatal(err)
	}
	won := map[int32]bool{}
	stage := func() int32 { return ev.Stages(func(a int32) bool { return won[a] })[4] }
	if s := stage(); s != 5 {
		t.Fatalf("fresh save starts stage %d, want 5", s)
	}
	if ev.Unlocked(6, func(a int32) bool { return won[a] }) {
		t.Fatal("stage 6 needs stage 5 won")
	}
	won[5] = true
	if s := stage(); s != 6 || !ev.Unlocked(6, func(a int32) bool { return won[a] }) {
		t.Fatalf("after stage 5: stage %d", s)
	}
	won[6] = true
	if s := stage(); s != 6 {
		t.Fatalf("all won: stage %d, want the last", s)
	}
	if e := ev.Edits(); len(e) != 1 || !e[0].NoGroups || len(e[0].Areas) != 2 || e[0].Type != 4 {
		t.Fatalf("edits: %+v", e)
	}

	ev, err = LoadEvents(tables, []EventChoice{{Quest: 4, DifficultyGroups: []int32{7}}})
	if err != nil || !ev.Has(5) || ev.Has(6) {
		t.Fatalf("group 7 only: %v", err)
	}

	for _, c := range []struct {
		choices []EventChoice
		want    string
	}{
		{[]EventChoice{{Quest: 99}}, "not in the game files"},
		{[]EventChoice{{Quest: 2}}, "not an event"},
		{[]EventChoice{{Quest: 4, Page: 20}}, "type 4 on page 0"},
		{[]EventChoice{{Quest: 4, DifficultyGroups: []int32{9}}}, "no difficulty group 9"},
		{[]EventChoice{{Quest: 4, DifficultyGroups: []int32{8}, StageByStage: true}}, "not shown"},
	} {
		if _, err := LoadEvents(tables, c.choices); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: got %v, want %q", c.choices, err, c.want)
		}
	}
}
