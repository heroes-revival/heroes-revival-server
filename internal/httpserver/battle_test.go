package httpserver

import (
	"testing"
	"time"
)

// The made-up world is described in masters.InventedBattleTables.

func result(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	r, ok := out["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in %v", out)
	}
	return r
}

func TestBattleLoop(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)

	code, out := h.call("friendAPI", "search2", `{"apiID":46,"current_team":0,"exclude":[]}`)
	users, _ := result(t, out)["user"].([]any)
	if code != 200 || len(users) != 3 {
		t.Fatalf("helper search: %d %v", code, out)
	}
	if leader := users[0].(map[string]any)["leader_card"].(map[string]any); leader["card_id"] != float64(88) || leader["level"] != float64(20) {
		t.Fatalf("the companion comes first, at its highest level: %v", leader)
	}

	if code, _ := h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":3,"use_deck_no":0,"enemy":[501],"autobattle_used":0,"autobattle_available":0}`); code == 200 {
		t.Fatal("area 3 opens only after area 2")
	}
	if code, _ := h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[503],"autobattle_used":0,"autobattle_available":0}`); code == 200 {
		t.Fatal("a lineup the area cannot produce must be refused")
	}
	start := `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"autobattle_used":0,"autobattle_available":0}`
	code, out = h.call("questAPI", "quest_start", start)
	r := result(t, out)
	if code != 200 || out["result_code"] != "s90001" || r["action_point"] != float64(11) || r["time_to_max_action_point"] != float64(4*180) {
		t.Fatalf("quest_start: %d %v", code, out)
	}
	if decks := r["decks"].([]any); len(decks) != 3 || decks[0].(map[string]any)["deck_status"] != float64(1) {
		t.Fatalf("quest_start team: %v", r["decks"])
	}
	// The game may send the same start again: no second charge.
	_, out = h.call("questAPI", "quest_start", start)
	if result(t, out)["action_point"] != float64(11) {
		t.Fatalf("a resent start was charged twice: %v", out)
	}

	if code, _ := h.call("questAPI", "quest_end", `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"exp":60,"gold":36,"card":[],"autobattle_used":0,"autobattle_available":0}`); code == 200 {
		t.Fatal("more Bits than the enemies give must be refused")
	}
	end := `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"exp":60,"gold":35,"card":[88],"item":[{"item_id":8,"count":1}],"autobattle_used":0,"autobattle_available":0,"b2":31.5}`
	code, out = h.call("questAPI", "quest_end", end)
	r = result(t, out)
	if code != 200 || out["result_code"] != "s90002" || r["exp"] != float64(60) || r["level"] != float64(1) || r["gold"] != float64(35) || r["friend_point"] != float64(50) {
		t.Fatalf("quest_end: %d %v", code, out)
	}
	if cards := r["cards"].([]any); len(cards) != 1 || cards[0].(map[string]any)["card_id"] != float64(88) {
		t.Fatalf("dropped cards: %v", r["cards"])
	}
	if q := r["quest"].([]any); len(q) != 1 || q[0].(map[string]any)["quest_area_id"] != float64(2) || q[0].(map[string]any)["step"] != float64(2) {
		t.Fatalf("cleared areas: %v", r["quest"])
	}
	if items := r["item"].([]any); len(items) != 1 {
		t.Fatalf("the first clear item shows at the next login, not on the results screen: %v", items)
	}
	if code, _ := h.call("questAPI", "quest_end", `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"exp":60,"gold":1,"card":[],"autobattle_used":0,"autobattle_available":0}`); code == 200 {
		t.Fatal("a second end for one battle must be refused")
	}

	_, out = h.call("homeAPI", "login", `{"apiID":0}`)
	r = result(t, out)
	if r["coin"] != float64(20) || len(r["item"].([]any)) != 2 || len(r["quest"].([]any)) != 1 || len(r["cards"].([]any)) != 4 {
		t.Fatalf("login after the first clear: %v", r)
	}

	// Ten minutes later two points have come back; a second win levels up and refills.
	h.clock.T = h.clock.T.Add(6 * time.Minute)
	_, out = h.call("homeAPI", "login", `{"apiID":0}`)
	if got := result(t, out)["action_point"]; got != float64(13) {
		t.Fatalf("energy after 6 minutes: %v", got)
	}
	h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[502,503],"autobattle_used":0,"autobattle_available":0}`)
	code, out = h.call("questAPI", "quest_end", `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[502,503],"exp":70,"gold":0,"card":[],"autobattle_used":0,"autobattle_available":0,"b2":12.25}`)
	r = result(t, out)
	if code != 200 || r["level"] != float64(2) || r["exp"] != float64(130) || r["action_point"] != float64(16) || r["time_to_max_action_point"] != float64(0) {
		t.Fatalf("level up: %d %v", code, out)
	}
	// After a crash the game resends the same end with a new b2: same answer, not paid twice.
	bits := h.store.View().Bits
	code, out = h.call("questAPI", "quest_end", `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[502,503],"exp":70,"gold":0,"card":[],"autobattle_used":0,"autobattle_available":0,"b2":31.5}`)
	if code != 200 || result(t, out)["exp"] != float64(130) || h.store.View().Exp != 130 || h.store.View().Bits != bits {
		t.Fatalf("resent end with a new b2: %d %v", code, out)
	}
	if code, _ := h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":3,"use_deck_no":0,"enemy":[501],"autobattle_used":0,"autobattle_available":0}`); code != 200 {
		t.Fatal("area 3 opens after area 2")
	}
}

func TestBattleNeedsEnergy(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	start := func(enemy string) int {
		code, _ := h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":`+enemy+`,"autobattle_used":0,"autobattle_available":0}`)
		return code
	}
	// 15 energy, 4 per battle: three different starts work, the fourth does not.
	for i, e := range []string{"[501,503]", "[502,503]", "[501,502,503]"} {
		if start(e) != 200 {
			t.Fatalf("start %d refused", i+1)
		}
	}
	if start("[502,501,503]") == 200 {
		t.Fatal("a battle without enough energy must be refused")
	}
	if code, _ := h.call("questAPI", "quest_start", `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":3,"enemy":[501,503],"autobattle_used":0,"autobattle_available":0}`); code == 200 {
		t.Fatal("an empty team cannot start a battle")
	}
}
