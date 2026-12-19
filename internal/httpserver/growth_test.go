package httpserver

import (
	"testing"

	"revival/internal/save"
)

// growthSetup: the tutorial team (10001-10003, cards 5/6/7 in team 0), the
// gift (10004, card 88) and some Bits.
func growthSetup(t *testing.T) *harness {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.call("gashaAPI", "buy", `{"apiID":25,"gasha_id":"4","count":1}`)
	h.update(func(a *save.Account) { a.Bits = 50000 })
	return h
}

func (h *harness) update(f func(a *save.Account)) {
	h.t.Helper()
	if err := h.store.Update(func(a *save.Account) error { f(a); return nil }); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) card(id int64) save.Card {
	for _, c := range h.store.View().Cards {
		if c.ID == id {
			return c
		}
	}
	h.t.Fatalf("card %d is gone", id)
	return save.Card{}
}

func TestFusion(t *testing.T) {
	h := growthSetup(t)
	fuse := func(base int, mats string) (int, map[string]any) {
		return h.call("cardAPI", "union", `{"apiID":14,"base_user_card_id":`+itoa(base)+`,"sacrifice_cards":[`+mats+`]}`)
	}
	if code, _ := fuse(10004, `{"user_card_id":10002}`); code == 200 {
		t.Fatal("a team card cannot be fed")
	}
	if code, _ := fuse(10001, `{"user_card_id":10001}`); code == 200 {
		t.Fatal("a card cannot be fed to itself")
	}
	// Card 88 (level 1, rarity 2, capacity 2, same attribute) into card 5:
	// (100*2 + 100*1) * (10 + 3) * 15 / 100 = 585 exp -> level 3, 100 Bits.
	code, out := fuse(10001, `{"user_card_id":10004}`)
	if code != 200 {
		t.Fatalf("fusion refused: %s", h.logs.String())
	}
	if _, has := out["result_code"]; has {
		t.Fatal("the fusion answer has no result_code")
	}
	r := result(t, out)
	if r["gold"] != float64(49900) || r["great_success_flg"] != float64(0) {
		t.Fatalf("fusion answer: %v", r)
	}
	c := h.card(10001)
	if c.Exp != 585 || c.Level != 3 || c.HP != 44 || c.Attack != 22 || c.LevelLimit != 10 {
		t.Fatalf("fused card: %+v", c)
	}
	if len(h.store.View().Cards) != 3 {
		t.Fatal("the material must be used up")
	}
}

func TestEvolution(t *testing.T) {
	h := growthSetup(t)
	h.update(func(a *save.Account) {
		a.AddCard(save.Card{CardID: 5, Level: 10, LevelLimit: 10, HP: 60}) // 10005, at its limit, no team
		a.AddCard(save.Card{CardID: 6, Level: 3, LevelLimit: 10})          // 10006, attribute 2
		a.AddItems(8, 2)
	})
	evolve := func(base, s1, s2 int, item, count int) (int, map[string]any) {
		return h.call("cardAPI", "evolution_union", `{"apiID":15,"base_user_card_id":`+itoa(base)+`,"evolution_id":1,"item_id":`+itoa(item)+
			`,"item_count":`+itoa(count)+`,"sacrifice_cards":{"user_card_id1":`+itoa(s1)+`,"user_card_id2":`+itoa(s2)+
			`,"user_card_id3":-1,"user_card_id4":-1,"user_card_id5":-1}}`)
	}
	if code, _ := evolve(10001, 10006, 10004, 8, 2); code == 200 {
		t.Fatal("a card below its limit (and in a team) cannot evolve")
	}
	if code, _ := evolve(10005, 10004, 10006, 8, 2); code == 200 {
		t.Fatal("materials in the wrong slots must be refused")
	}
	if code, _ := evolve(10005, 10006, 10004, 8, 1); code == 200 {
		t.Fatal("the item count must match the recipe")
	}
	code, out := evolve(10005, 10006, 10004, 8, 2)
	if code != 200 {
		t.Fatalf("evolution refused: %s", h.logs.String())
	}
	// Cost: 200 * (10 + 3 + 1) = 2800.
	if r := result(t, out); r["gold"] != float64(47200) || len(r["item"].([]any)) != 0 {
		t.Fatalf("evolution answer: %v", r)
	}
	c := h.card(10005)
	if c.CardID != 300 || c.Level != 1 || c.Exp != 0 || c.LevelLimit != 30 || c.HP != 80 {
		t.Fatalf("evolved card: %+v", c)
	}
	if len(h.store.View().Cards) != 4 {
		t.Fatal("both materials must be used up")
	}
}

func TestLimitBreak(t *testing.T) {
	h := growthSetup(t)
	h.update(func(a *save.Account) {
		a.Cards[3].Level, a.Cards[3].LevelLimit = 20, 20           // the gift card 88 at its limit
		a.AddCard(save.Card{CardID: 88, Level: 1, LevelLimit: 20}) // 10005
		a.AddCard(save.Card{CardID: 5, Level: 10, LevelLimit: 10}) // 10006
		a.AddCard(save.Card{CardID: 6, Level: 1, LevelLimit: 10})  // 10007
	})
	params := func(base, mat int) string {
		return `{"apiID":17,"base_user_card_id":` + itoa(base) + `,"item_id":-1,"item_count":0,"sacrifice_cards":{"user_card_id1":` +
			itoa(mat) + `,"user_card_id2":-1,"user_card_id3":-1,"user_card_id4":-1,"user_card_id5":-1}}`
	}
	if code, _ := h.call("cardAPI", "exceed_limit_union", params(10006, 10007)); code == 200 {
		t.Fatal("a limit break that needs a different card is not supported")
	}
	code, out := h.call("cardAPI", "exceed_limit_union_preview", params(10004, 10005))
	if code != 200 || len(h.store.View().Cards) != 7 {
		t.Fatalf("preview: %d %v", code, out)
	}
	code, out = h.call("cardAPI", "exceed_limit_union", params(10004, 10005))
	if code != 200 {
		t.Fatalf("limit break refused: %s", h.logs.String())
	}
	if r := result(t, out); r["gold"] != float64(40000) {
		t.Fatalf("limit break answer: %v", r)
	}
	c := h.card(10004)
	if c.ExceedPoint != 1 || c.LevelLimit != 25 || c.Level != 20 {
		t.Fatalf("card after limit break: %+v", c)
	}
	if code, _ := h.call("cardAPI", "exceed_limit_union", params(10004, 10001)); code == 200 {
		t.Fatal("a card below its new limit cannot break again")
	}
}
