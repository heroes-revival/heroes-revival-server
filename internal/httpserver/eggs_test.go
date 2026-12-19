package httpserver

import (
	"testing"

	"revival/internal/save"
)

func TestEggs(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	_, out := h.call("gashaAPI", "list", `{"apiID":24,"future":0}`)
	info := result(t, out)["gasha_info"].([]any)
	if len(info) != 2 {
		t.Fatalf("egg list: %v", info)
	}
	egg := info[1].(map[string]any)["gasha"].([]any)[0].(map[string]any)
	if egg["charge_flg"] != float64(2) || egg["object_id"] != float64(28) {
		t.Fatalf("a ticket egg names its item: %v", egg)
	}
	if _, out := h.call("gashaAPI", "list", `{"apiID":24,"future":1}`); len(result(t, out)["gasha_info"].([]any)) != 0 {
		t.Fatal("coming eggs are always none")
	}
	_, out = h.call("gashaAPI", "list_all_active_digimons", `{"apiID":27}`)
	if out["result_code"] != "S50000" {
		t.Fatalf("egg contents: %v", out)
	}

	buy := func(egg, offer, multiple string) (int, map[string]any) {
		return h.call("gashaAPI", "buy", `{"apiID":25,"gasha_id":"`+egg+`","multiple":`+multiple+`,"offer_id":`+offer+`,"free":0}`)
	}
	if code, _ := buy("6", "0", "0"); code == 200 {
		t.Fatal("an egg without coins must be refused")
	}
	h.update(func(a *save.Account) { a.Coins = 2000 })
	if code, _ := buy("6", "1", "0"); code == 200 {
		t.Fatal("multiple must match a pack of several cards")
	}
	// The same pack twice in a row: two purchases.
	for i, coins := range []float64{1700, 1400} {
		code, out := buy("6", "0", "0")
		r := result(t, out)
		if code != 200 || out["result_code"] != "s50000" || r["coin"] != coins || len(r["new_cards"].([]any)) != 1 {
			t.Fatalf("purchase %d: %d %v", i+1, code, out)
		}
	}
	h.update(func(a *save.Account) { a.Coins = 1500 })
	code, out := buy("6", "1", "1")
	if r := result(t, out); code != 200 || len(r["new_cards"].([]any)) != 6 || r["coin"] != float64(0) {
		t.Fatalf("pack of 5+1: %d %v", code, out)
	}
	h.give(save.Item{ID: 28, Count: 1})
	code, out = buy("16", "0", "0")
	r := result(t, out)
	if code != 200 || r["new_cards"].([]any)[0].(map[string]any)["card_id"] != float64(88) || len(r["user_item"].([]any)) != 0 {
		t.Fatalf("ticket egg: %d %v", code, out)
	}
	h.update(func(a *save.Account) { a.Slots = int64(len(a.Cards)) })
	h.give(save.Item{ID: 28, Count: 1})
	if code, _ := buy("16", "0", "0"); code == 200 {
		t.Fatal("a full box must refuse eggs")
	}
}
