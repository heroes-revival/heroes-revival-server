package httpserver

import (
	"testing"

	"revival/internal/save"
)

const startArea2 = `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"autobattle_used":0,"autobattle_available":0}`

func (h *harness) give(items ...save.Item) {
	h.t.Helper()
	if err := h.store.Update(func(a *save.Account) error {
		for _, it := range items {
			a.AddItems(it.ID, it.Count)
		}
		return nil
	}); err != nil {
		h.t.Fatal(err)
	}
}

func TestGiveUp(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	if code, _ := h.call("questAPI", "give_up", `{"apiID":44,"quest_id":2,"quest_area_id":2,"continue_count":0,"enemy":[501],"card":[],"give_up_context":"opt_give_up"}`); code == 200 {
		t.Fatal("give_up without a battle must be refused")
	}
	h.call("questAPI", "quest_start", startArea2)
	for _, bad := range []string{
		`{"apiID":44,"quest_id":2,"quest_area_id":2,"continue_count":0,"enemy":[502],"card":[],"give_up_context":"opt_give_up"}`,
		`{"apiID":44,"quest_id":2,"quest_area_id":2,"continue_count":0,"enemy":[503],"card":[88],"give_up_context":"opt_give_up"}`,
		`{"apiID":44,"quest_id":2,"quest_area_id":2,"continue_count":0,"enemy":[501],"card":[],"give_up_context":"bored"}`,
	} {
		if code, _ := h.call("questAPI", "give_up", bad); code == 200 {
			t.Fatalf("give_up accepted: %s", bad)
		}
	}
	code, out := h.call("questAPI", "give_up", `{"apiID":44,"quest_id":2,"quest_area_id":2,"continue_count":0,"enemy":[501,503],"card":[88],"give_up_context":"game_over_popup","missions_progress":{"restore_hp":3}}`)
	r := result(t, out)
	if code != 200 || out["result_code"] != "s90006" || r["gold"] != float64(0) || r["action_point"] != float64(11) || r["item_count"] != float64(0) {
		t.Fatalf("give_up: %d %v", code, out)
	}
	if h.store.View().Battle != nil {
		t.Fatal("give_up must close the battle")
	}
	if code, _ := h.call("questAPI", "quest_end", `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"exp":60,"gold":1,"card":[],"autobattle_used":0,"autobattle_available":0}`); code == 200 {
		t.Fatal("a battle that was given up cannot be won afterwards")
	}
	// Quitting before any enemy appeared sends no enemy list.
	h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[502,503],"autobattle_used":0,"autobattle_available":0}`)
	if code, _ := h.call("questAPI", "give_up", `{"apiID":44,"quest_id":2,"quest_area_id":2,"continue_count":0,"enemy":null,"card":[],"give_up_context":"opt_give_up"}`); code != 200 {
		t.Fatal("an early quit must be accepted")
	}
}

func TestQuestEndUnlocksTrainingButtons(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.call("questAPI", "quest_start", startArea2)
	_, out := h.call("questAPI", "quest_end", `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"exp":60,"gold":1,"card":[],"check_tutorial_fusion_step":0,"autobattle_used":0,"autobattle_available":0}`)
	info, _ := result(t, out)["tutorial_fusion_info"].(map[string]any)
	if info["step"] != float64(2) {
		t.Fatalf("tutorial_fusion_info: %v", out)
	}
}

func TestUsingItems(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	use := func(params string) (int, map[string]any) { return h.call("itemAPI", "use", params) }
	if code, _ := use(`{"apiID":36,"item_id":2,"count":1,"context":"quest_id=2"}`); code == 200 {
		t.Fatal("using an item the player does not have must be refused")
	}
	h.give(save.Item{ID: 1, Count: 1}, save.Item{ID: 2, Count: 1}, save.Item{ID: 3, Count: 1}, save.Item{ID: 33, Count: 2})
	if code, _ := use(`{"apiID":36,"item_id":2,"count":1,"context":"quest_id=2"}`); code == 200 {
		t.Fatal("a battery at full energy must be refused")
	}

	// Three battles: 15 - 12 = 3 energy left.
	for _, e := range []string{"[501,503]", "[502,503]", "[501,502,503]"} {
		h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":`+e+`,"autobattle_used":0,"autobattle_available":0}`)
	}
	code, out := use(`{"apiID":36,"item_id":1,"count":1,"context":"quest_id=2"}`)
	if r := result(t, out); code != 200 || out["result_code"] != "s80000" || r["action_point"] != float64(11) {
		t.Fatalf("small battery (+8 of 15): %d %v", code, out)
	}
	code, out = use(`{"apiID":36,"item_id":2,"count":1,"context":"item_sell_menu"}`)
	if r := result(t, out); code != 200 || r["action_point"] != float64(15) || r["time_to_max_action_point"] != float64(0) {
		t.Fatalf("battery: %d %v", code, out)
	}
	code, out = use(`{"apiID":36,"item_id":3,"count":1,"context":"impulse_set_hdd"}`)
	if r := result(t, out); code != 200 || r["max_digimon_count"] != float64(55) {
		t.Fatalf("hard drive: %d %v", code, out)
	}
	if code, _ := use(`{"apiID":36,"item_id":33,"count":1,"context":"quest_area_id=3","quest_area_id":3}`); code == 200 {
		t.Fatal("a capsule outside the battle in progress must be refused")
	}
	code, out = use(`{"apiID":36,"item_id":33,"count":1,"context":"quest_area_id=2","quest_area_id":2}`)
	items := result(t, out)["item"].([]any)
	if code != 200 || len(items) != 1 || items[0].(map[string]any)["count"] != float64(1) {
		t.Fatalf("capsule: %d %v", code, out)
	}
	// The give up answer carries the capsule stock.
	_, out = h.call("questAPI", "give_up", `{"apiID":44,"quest_id":2,"quest_area_id":2,"continue_count":1,"enemy":[501],"card":[],"give_up_context":"game_over_popup"}`)
	if result(t, out)["item_count"] != float64(1) {
		t.Fatalf("give_up item_count: %v", out)
	}
}

func TestAutoBattle(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	autoStart := `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"autobattle_used":1,"autobattle_available":1}`
	autoEnd := `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"exp":60,"gold":1,"card":[],"autobattle_used":1,"autobattle_available":1}`
	if code, _ := h.call("questAPI", "quest_start", autoStart); code == 200 {
		t.Fatal("auto battle before the first clear must be refused")
	}
	if code, _ := h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"autobattle_used":1,"autobattle_available":0}`); code == 200 {
		t.Fatal("auto battle used without being offered must be refused")
	}
	h.call("questAPI", "quest_start", startArea2)
	if code, _ := h.call("questAPI", "quest_end", autoEnd); code == 200 {
		t.Fatal("quest_end flags must match the start")
	}
	if code, _ := h.call("questAPI", "quest_end", `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"exp":60,"gold":1,"card":[],"autobattle_used":0,"autobattle_available":0}`); code != 200 {
		t.Fatal("first clear failed")
	}
	if code, _ := h.call("questAPI", "quest_start", autoStart); code != 200 {
		t.Fatal("auto battle in a cleared area must be accepted")
	}
	if code, out := h.call("questAPI", "quest_end", autoEnd); code != 200 {
		t.Fatalf("auto battle end: %v", out)
	}
}

func TestHardDriveLimit(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.give(save.Item{ID: 3, Count: 3})
	if err := h.store.Update(func(a *save.Account) error { a.Slots = 1007; return nil }); err != nil {
		t.Fatal(err)
	}
	use := `{"apiID":36,"item_id":3,"count":1,"context":"impulse_set_hdd"}`
	if code, out := h.call("itemAPI", "use", use); code != 200 || result(t, out)["max_digimon_count"] != float64(1010) {
		t.Fatalf("a hard drive stops at the default 1010: %d %v", code, out)
	}
	if code, _ := h.call("itemAPI", "use", use); code == 200 {
		t.Fatal("a hard drive at the limit must be refused")
	}
}
