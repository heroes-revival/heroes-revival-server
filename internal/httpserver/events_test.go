package httpserver

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"revival/internal/bundle"
	"revival/internal/masters"
	"revival/internal/save"
	"revival/internal/tbl"
)

// bundleMD5 is the data bundle the game is offered now.
func (h *harness) bundleMD5() string {
	h.t.Helper()
	_, out := h.call("commonAPI", "get_image_list", `{"apiID":50}`)
	files := result(h.t, out)["file_list"].([]any)
	return files[0].(map[string]any)["md5"].(string)
}

func TestEvents(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.Gifts = nil
	tables := masters.InventedBattleTables()
	ev, err := masters.LoadEvents(tables, []masters.EventChoice{{Quest: 4, StageByStage: true}})
	if err != nil {
		t.Fatal(err)
	}
	maker, err := bundle.NewMaker(bundle.Tables(tables), []bundle.Rule{bundle.EventsOpen(ev.Edits(), nil)})
	if err != nil {
		t.Fatal(err)
	}
	h.env.Events = ev
	h.env.BundleFor = func(a *save.Account) (*bundle.Bundle, error) {
		stages := ev.Stages(func(area int32) bool { return a.HasCleared(int64(area)) })
		rule := bundle.EventStages(stages)
		return maker.For(fmt.Sprint(stages), &rule)
	}

	start := func(area int) string {
		return fmt.Sprintf(`{"apiID":39,"quest_id":4,"quest_area_id":%d,"use_deck_no":0,"enemy":[502],"autobattle_used":0,"autobattle_available":0}`, area)
	}
	end := func(area int) string {
		return fmt.Sprintf(`{"apiID":40,"quest_id":4,"quest_area_id":%d,"use_deck_no":0,"enemy":[502],"exp":20,"gold":7,"card":[],"autobattle_used":0,"autobattle_available":0}`, area)
	}
	first := h.bundleMD5()
	if code, _ := h.call("questAPI", "quest_start", start(6)); code == 200 {
		t.Fatal("stage 6 needs stage 5 won first")
	}
	if code, out := h.call("questAPI", "quest_start", start(5)); code != 200 {
		t.Fatalf("stage 5: %d %v", code, out)
	}
	if code, out := h.call("questAPI", "quest_end", end(5)); code != 200 {
		t.Fatalf("stage 5 end: %d %v", code, out)
	}
	if h.bundleMD5() == first {
		t.Fatal("after stage 5 the island should start stage 6 (a new bundle)")
	}
	h.call("questAPI", "quest_start", start(6))
	if code, out := h.call("questAPI", "quest_end", end(6)); code != 200 {
		t.Fatalf("stage 6 end: %d %v", code, out)
	}
	var n int64
	for _, it := range h.store.View().Items {
		if it.ID == 28 {
			n = it.Count
		}
	}
	if n != 1 {
		t.Fatalf("stage 6 first win gives item 28: %d", n)
	}
}

func TestEventDates(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	tables := masters.InventedBattleTables()
	// An undated anchor (quest 9, no battles) keeps the events page drawn.
	q, _ := tbl.Read(tables["quest.tbl"])
	anchor := slices.Clone(q.Rows[3])
	tbl.SetInt(anchor, 0, 9)
	q.Rows = append(q.Rows, anchor)
	tables["quest.tbl"] = q.Bytes()
	day := func(s string) time.Time { v, _ := time.Parse("2006-01-02 15:04", s); return v }
	ev, err := masters.LoadEvents(tables, []masters.EventChoice{{Quest: 9},
		{Quest: 4, StageByStage: true, From: day("2026-12-24 18:00"), Until: day("2026-12-26 00:00")}})
	if err != nil {
		t.Fatal(err)
	}
	maker, err := bundle.NewMaker(bundle.Tables(tables), []bundle.Rule{bundle.EventsOpen(ev.Edits(), nil)})
	if err != nil {
		t.Fatal(err)
	}
	h.env.Events = ev
	h.env.BundleFor = func(a *save.Account) (*bundle.Bundle, error) {
		dates := ev.Dates(h.clock.T)
		rule := bundle.Join(bundle.EventDates(dates))
		return maker.For(fmt.Sprint(dates), &rule)
	}
	start := `{"apiID":39,"quest_id":4,"quest_area_id":5,"use_deck_no":0,"enemy":[502],"autobattle_used":0,"autobattle_available":0}`
	if code, _ := h.call("questAPI", "quest_start", start); code == 200 {
		t.Fatal("17/12 is before the event opens")
	}
	if _, err := h.env.BundleFor(h.store.View()); err != nil {
		t.Fatal(err)
	}
	copied := bundle.Tables{"quest.tbl": slices.Clone(tables["quest.tbl"])}
	if err := bundle.EventDates(ev.Dates(h.clock.T)).Apply(copied); err != nil {
		t.Fatal(err)
	}
	if quests := string(copied["quest.tbl"]); !strings.Contains(quests, "2026-12-24 18:00:00") || !strings.Contains(quests, "2026-12-26 00:00:00") {
		t.Fatal("the downloaded quest table carries the event's dates")
	}
	h.clock.T = day("2026-12-25 10:00")
	if code, out := h.call("questAPI", "quest_start", start); code != 200 {
		t.Fatalf("open on 25/12: %d %v", code, out)
	}
}
