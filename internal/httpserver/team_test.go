package httpserver

import (
	"testing"
)

func TestStarterCardsGetTheirLevelLimit(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	for _, c := range h.store.View().Cards {
		if c.CardID == 5 && c.LevelLimit != 10 {
			t.Fatalf("card 5 should take the table's level limit 10, got %d", c.LevelLimit)
		}
	}
}

func TestTeamEditAndSell(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)                // cards 10001-10003 in team 0
	h.call("gashaAPI", "buy", `{"apiID":25,"gasha_id":"4","count":1}`) // card 10004 (88), no team
	edit := func(decks string, choices string) (int, map[string]any) {
		return h.call("cardAPI", "deck_edit", `{"apiID":11,"decks":`+decks+`,`+choices+`}`)
	}
	zero := `"use_deck_no":0,"pvp_use_deck_no":0,"pvp_def_use_deck_no":0`
	for _, bad := range []string{
		`[[{"user_card_id":10001,"deck_status":1}],[]]`,                                           // not all open teams
		`[[{"user_card_id":9,"deck_status":1}],[],[]]`,                                            // not owned
		`[[{"user_card_id":10001,"deck_status":2},{"user_card_id":10002,"deck_status":1}],[],[]]`, // out of order
		`[[{"user_card_id":10001,"deck_status":1},{"user_card_id":10001,"deck_status":2}],[],[]]`, // repeated card
		`[[{"user_card_id":10001,"deck_status":6}],[],[]]`,                                        // place 6
	} {
		if code, _ := edit(bad, zero); code == 200 {
			t.Fatalf("deck_edit accepted %s", bad)
		}
	}
	if code, _ := edit(`[[],[],[]]`, `"use_deck_no":3,"pvp_use_deck_no":0,"pvp_def_use_deck_no":0`); code == 200 {
		t.Fatal("choosing a closed team must be refused")
	}
	// Team 0: card 4 leads, card 2 in place 3 (place 2 left empty). Team 1 shares card 2.
	code, out := edit(`[[{"user_card_id":10004,"deck_status":1},{"user_card_id":10002,"deck_status":3}],[{"user_card_id":10002,"deck_status":1}],[]]`,
		`"use_deck_no":1,"pvp_use_deck_no":0,"pvp_def_use_deck_no":1`)
	if code != 200 {
		t.Fatalf("deck_edit refused: %s", h.logs.String())
	}
	if r := result(t, out); out["result_code"] != "s10000" || r["use_deck_no"] != float64(1) {
		t.Fatalf("deck_edit: %d %v", code, out)
	}
	a := h.store.View()
	if a.QuestTeam != 1 || a.PvPDefenseTeam != 1 {
		t.Fatalf("choices not kept: %+v", a)
	}
	_, out = h.call("homeAPI", "login", `{"apiID":0}`)
	if r := result(t, out); r["use_deck_no"] != float64(1) || len(r["decks"].([]any)) != 2 {
		t.Fatalf("login after deck_edit: %v", r["decks"])
	}

	sell := func(ids string) (int, map[string]any) {
		return h.call("cardAPI", "sell", `{"apiID":12,"sell_list":[`+ids+`]}`)
	}
	if code, _ := sell(`{"user_card_id":10002}`); code == 200 {
		t.Fatal("a card in a team must not be sold")
	}
	if code, _ := sell(`{"user_card_id":10001},{"user_card_id":10001}`); code == 200 {
		t.Fatal("a repeated card must be refused")
	}
	code, out = sell(`{"user_card_id":10001}`) // card 5 at level 1, price 8
	if r := result(t, out); code != 200 || r["gold"] != float64(8) || len(r["cards"].([]any)) != 3 {
		t.Fatalf("sell: %d %v", code, out)
	}
	// The same call again is a resend: same answer, nothing paid twice.
	if _, out := sell(`{"user_card_id":10001}`); result(t, out)["gold"] != float64(8) || h.store.View().Bits != 8 {
		t.Fatalf("a resent sale must not pay twice: %v", out)
	}
}
