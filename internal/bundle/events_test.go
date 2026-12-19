package bundle_test

import (
	"encoding/json"
	"testing"

	"revival/internal/bundle"
	"revival/internal/masters"
	"revival/internal/tbl"
)

func TestEventsOpen(t *testing.T) {
	tables := bundle.Tables(masters.InventedBattleTables())
	ev, err := masters.LoadEvents(tables, []masters.EventChoice{{Quest: 4, Page: 0, DifficultyGroups: []int32{8}}})
	if err != nil {
		// group 8 alone leaves stage 6 without stage 5: fine when not stage by stage
		t.Fatal(err)
	}
	if err := bundle.EventsOpen(ev.Edits(), nil).Apply(tables); err != nil {
		t.Fatal(err)
	}
	q, _ := tbl.Read(tables["quest.tbl"])
	for _, r := range q.Rows {
		if tbl.Int(r, 0) == 4 && tbl.Text(r, 0x444, 24) != bundle.PermanentEnd {
			t.Fatal("event not opened")
		}
	}
	a, _ := tbl.Read(tables["quest_area.tbl"])
	var ids []int32
	for _, r := range a.Rows {
		ids = append(ids, tbl.Int(r, 0))
	}
	if len(ids) != 5 || ids[4] != 6 {
		t.Fatalf("area 5 (group 7) should be removed, others kept: %v", ids)
	}
	if err := bundle.EventStages(map[int32]int32{4: 6}).Apply(tables); err != nil {
		t.Fatal(err)
	}
	q, _ = tbl.Read(tables["quest.tbl"])
	for _, r := range q.Rows {
		if tbl.Int(r, 0) == 4 && tbl.Int(r, 4) != 6 {
			t.Fatal("stage not set")
		}
	}
}

func TestAutoBattle(t *testing.T) {
	tables := bundle.Tables(masters.InventedBattleTables())
	battles, err := masters.LoadBattles(tables)
	if err != nil {
		t.Fatal(err)
	}
	story := battles.StoryQuests()
	if len(story) != 1 || story[0] != 2 {
		t.Fatalf("story quests after the tutorial: %v", story)
	}
	extras := bundle.QuestExtras{Fields: bundle.AutoBattle([]int32{4}),
		Quests: []bundle.Row{{{Key: "id", Value: int32(50)}, {Key: "type", Value: int32(20)}}},
		Areas:  []bundle.Row{{{Key: "id", Value: int32(60)}, {Key: "quest_id", Value: int32(50)}}}}
	if err := bundle.QuestsAsJSON(extras).Apply(tables); err != nil {
		t.Fatal(err)
	}
	if _, left := tables["quest.tbl"]; left {
		t.Fatal("quest.tbl must be replaced by quest.json")
	}
	var quests, areas struct{ Table []map[string]any }
	if err := json.Unmarshal(tables["quest.json"], &quests); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(tables["quest_area.json"], &areas); err != nil {
		t.Fatal(err)
	}
	auto := map[float64]bool{}
	for _, q := range quests.Table {
		auto[q["id"].(float64)] = q["autobattle_mode"] == float64(1)
	}
	if !auto[4] || auto[2] || len(quests.Table) != 5 || quests.Table[4]["type"] != float64(20) {
		t.Fatalf("quests: %v", quests.Table)
	}
	if last := areas.Table[len(areas.Table)-1]; last["id"] != float64(60) || areas.Table[0]["round"] == nil {
		t.Fatalf("areas: %v", areas.Table)
	}
	if err := bundle.QuestsAsJSON(bundle.QuestExtras{Quests: []bundle.Row{{{Key: "id", Value: int32(4)}}}}).Apply(bundle.Tables(masters.InventedBattleTables())); err == nil {
		t.Fatal("a new quest with an existing id must be refused")
	}
}
