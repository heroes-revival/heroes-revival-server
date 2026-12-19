package httpserver

import (
	"testing"
	"time"
)

func TestDailyIsland(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.Gifts = nil
	start := `{"apiID":39,"quest_id":3,"quest_area_id":4,"use_deck_no":0,"enemy":[502],"autobattle_used":0,"autobattle_available":0}`
	end := `{"apiID":40,"quest_id":3,"quest_area_id":4,"use_deck_no":0,"enemy":[502],"exp":20,"gold":7,"card":[],"autobattle_used":0,"autobattle_available":0}`
	win := func() {
		t.Helper()
		if code, out := h.call("questAPI", "quest_start", start); code != 200 {
			t.Fatalf("daily start: %d %v", code, out)
		}
		if code, out := h.call("questAPI", "quest_end", end); code != 200 {
			t.Fatalf("daily end: %d %v", code, out)
		}
	}
	// Open without clearing anything first; the reward comes once a week.
	win()
	if c := h.store.View().Coins; c != 10 {
		t.Fatalf("first daily win: %d coins", c)
	}
	win()
	if c := h.store.View().Coins; c != 10 {
		t.Fatalf("second win the same week paid again: %d coins", c)
	}
	h.clock.Advance(7 * 24 * time.Hour)
	win()
	if c := h.store.View().Coins; c != 20 {
		t.Fatalf("next week: %d coins", c)
	}
	// Every win pays its Bits, even with the same result as the last one;
	// a resent end of the same battle does not.
	if b := h.store.View().Bits; b != 21 {
		t.Fatalf("three wins of 7 Bits: %d", b)
	}
	h.call("questAPI", "quest_end", end)
	if b := h.store.View().Bits; b != 21 {
		t.Fatalf("a resent battle end paid again: %d", b)
	}
	// Closed in the settings: refused.
	h.env.Config.DailyIsland.Open = false
	if code, _ := h.call("questAPI", "quest_start", start); code == 200 {
		t.Fatal("a closed Daily island must refuse battles")
	}
}
