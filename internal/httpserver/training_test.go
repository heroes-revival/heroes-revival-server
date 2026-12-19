package httpserver

import (
	"testing"
	"time"

	"revival/internal/config"
	"revival/internal/save"
)

func TestTraining(t *testing.T) {
	h := growthSetup(t)
	h.env.Config.Training = config.Training{Open: true, Slots: 3, UnlockLevel: 10, SecondsPerStep: 1, ExpPerStep: 2, MaxLevel: 40}
	train := func(params string) (int, map[string]any) {
		return h.call("trainingZoneAPI", "training_get", `{"apiID":83`+params+`}`)
	}
	slots := func(a, b, c int) string {
		return `,"training_slots":[{"id":1,"inventory_id":` + itoa(a) + `},{"id":2,"inventory_id":` + itoa(b) + `},{"id":3,"inventory_id":` + itoa(c) + `}]`
	}
	if code, _ := train(""); code == 200 {
		t.Fatal("the training zone opens at level 10")
	}
	h.update(func(a *save.Account) { a.Level = 10 })
	code, out := train("")
	r := result(t, out)
	if code != 200 || out["result_code"] != "S18001" || len(r["training_slots"].([]any)) != 3 || r["result"].(map[string]any)["training_slots"] == nil {
		t.Fatalf("open: %d %v", code, out)
	}
	if code, _ := train(slots(10001, -1, -1)); code == 200 {
		t.Fatal("a team card cannot train")
	}
	if code, out := train(slots(10004, -1, -1)); code != 200 {
		t.Fatalf("start: %v", out)
	}
	// Protected while training.
	if code, _ := h.call("cardAPI", "sell", `{"apiID":12,"sell_list":[{"user_card_id":10004}]}`); code == 200 {
		t.Fatal("a card in training cannot be sold")
	}
	if code, _ := h.call("cardAPI", "union", `{"apiID":14,"base_user_card_id":10001,"sacrifice_cards":[{"user_card_id":10004}]}`); code == 200 {
		t.Fatal("a card in training cannot be fed")
	}
	// Not enough time yet: no level.
	_, out = train(slots(10004, -1, -1) + `,"slot_levelup_id":1`)
	if r := result(t, out); r["slot_levelup_id"] != float64(-1) || h.card(10004).Level != 1 {
		t.Fatalf("early collect: %v", r["slot_levelup_id"])
	}
	need, _ := h.env.Growth.ExpForLevel(3)
	h.clock.T = h.clock.T.Add(time.Duration(need) * time.Second) // 2 exp a second: enough for two levels
	before := h.card(10004)
	_, out = train(slots(10004, -1, -1) + `,"slot_levelup_id":1`)
	after := h.card(10004)
	if r := result(t, out); r["slot_levelup_id"] != float64(1) || after.Level != 2 || after.HP <= before.HP {
		t.Fatalf("collect: %v level %d", r["slot_levelup_id"], after.Level)
	}
	// One level per collection; the clock starts over.
	if s := h.store.View().Training[0]; s.Since != h.clock.T.Unix() {
		t.Fatalf("slot restart: %v", s)
	}
	// Taken out after enough time: every level finished is kept.
	h.clock.T = h.clock.T.Add(time.Duration(need) * time.Second)
	if code, out := train(slots(-1, -1, -1)); code != 200 {
		t.Fatalf("take out: %v", out)
	}
	if c := h.card(10004); c.Level < 3 || h.store.View().InTraining(10004) {
		t.Fatalf("taken out: level %d", c.Level)
	}
	if code, _ := h.call("cardAPI", "sell", `{"apiID":12,"sell_list":[{"user_card_id":10004}]}`); code != 200 {
		t.Fatal("out of training the card can be sold again")
	}
}
