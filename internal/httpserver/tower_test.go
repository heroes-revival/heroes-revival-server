package httpserver

import (
	"testing"

	"revival/internal/config"
	"revival/internal/save"
)

func TestTower(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.Tower = config.Tower{Open: true, Name: "Tower", Caption: "Tower", MinimumLevel: 2, Tiers: 2,
		StatStepPercent: 20, PrizeBits: 3000, PrizeCoins: 50, Enemies: []int64{88}}
	call := func(script, params string) (int, map[string]any) { return h.call(script, script, params) }
	start := func(battle int) (int, map[string]any) {
		return call("towerBattleStartAPI", `{"apiID":91,"quest_id":21001,"tier":`+itoa(1+battle/4)+`,"battle":`+itoa(battle)+`,"use_deck_no":0}`)
	}
	win := func(battle int, enemy, bosses string, exp int, b2 string) (int, map[string]any) {
		return call("towerBattleContinueAPI", `{"apiID":92,"quest_id":21001,"tier":`+itoa(1+battle/4)+`,"battle":`+itoa(battle)+
			`,"use_deck_no":0,"exp":`+itoa(exp)+`,"gold":10,"fight_turns":5,"enemy":`+enemy+`,"bosses":`+bosses+`,"b2":`+b2+`}`)
	}
	_, out := call("towerBattleShowAPI", `{"apiID":93}`)
	if r := result(t, out); r["last_tier"] != float64(0) || r["last_battle"] != float64(-1) {
		t.Fatalf("locked menu: %v", r)
	}
	if code, _ := start(0); code == 200 {
		t.Fatal("the tower is locked below the minimum level")
	}
	h.env.Config.Tower.MinimumLevel = 1
	h.update(func(a *save.Account) { a.Bits = 0; a.Coins = 0 })
	if code, _ := start(1); code == 200 {
		t.Fatal("battle 1 is not reached yet")
	}
	code, out := start(0)
	if code != 200 {
		t.Fatalf("start refused: %s", h.logs.String())
	}
	if r := result(t, out); code != 200 || len(r["round_enemies"].([]any)) != 3 || len(r["decks"].([]any)) == 0 {
		t.Fatalf("start: %d %v", code, out)
	}
	if code, _ := win(0, "[2,2]", "[2]", 51, "10"); code == 200 {
		t.Fatal("battle 0 gives at most 50 experience")
	}
	if code, _ := win(0, "[2]", "[2]", 10, "10"); code == 200 {
		t.Fatal("the enemies must match the battle")
	}
	code, out = win(0, "[2,2]", "[2]", 40, "10")
	r := result(t, out)
	if code != 200 || len(r["tier_gift"].([]any)) != 2 || r["max_battle"] != float64(1) || len(r["round_enemies"].([]any)) != 4 {
		t.Fatalf("win 0: %d %v", code, out)
	}
	if a := h.store.View(); a.Bits != 3010 || a.Coins != 50 {
		t.Fatalf("prize: bits %d coins %d", a.Bits, a.Coins)
	}
	// Resent after a crash with a new b2: not paid twice.
	if code, _ := win(0, "[2,2]", "[2]", 40, "99"); code != 200 || h.store.View().Bits != 3010 {
		t.Fatal("a resent win must not pay again")
	}
	win(1, "[2,2,2]", "[2]", 10, "1")
	win(2, "[2,2,2,2]", "[2]", 10, "1")
	_, out = win(3, "[2,2,2,2,2]", "[2]", 10, "1")
	r = result(t, out)
	next := r["round_enemies"].([]any)
	if len(next) != 3 || next[0].([]any)[0] != float64(102) || r["max_tier"] != float64(2) {
		t.Fatalf("tier 1 done: %v", r)
	}
	_, out = call("towerBattleShowAPI", `{"apiID":93}`)
	if r := result(t, out); r["last_tier"] != float64(2) || r["last_battle"] != float64(4) {
		t.Fatalf("menu after tier 1: %v", r)
	}
	// Continue into tier 2 and finish it: the last tier closes the tower.
	win(4, "[102,102]", "[102]", 10, "1")
	win(5, "[102,102,102]", "[102]", 10, "1")
	win(6, "[102,102,102,102]", "[102]", 10, "1")
	_, out = win(7, "[102,102,102,102,102]", "[102]", 10, "1")
	if r := result(t, out); len(r["round_enemies"].([]any)) != 0 || h.store.View().Tower.Battle != nil || h.store.View().Tower.ClearedTier != 2 {
		t.Fatalf("last tier: %v", r)
	}
	if a := h.store.View(); a.Coins != 100 {
		t.Fatalf("tier 2 prize: coins %d", a.Coins)
	}
	// Leaving after the end (nothing open) changes nothing.
	if code, _ := call("towerBattleLoseAPI", `{"apiID":94,"give_up_context":"opt_give_up_continue"}`); code != 200 {
		t.Fatal("leaving after the last tier must work")
	}
}
