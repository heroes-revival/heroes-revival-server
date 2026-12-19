package httpserver

import (
	"testing"
	"time"

	"revival/internal/config"
	"revival/internal/save"
)

func TestGearSpin(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.GearSpin = config.GearSpin{Open: true, FreeEveryHour: 6, PaidFirstBits: 1100, PaidStepBits: 1100,
		Prizes: []config.WheelPrize{{Prize: config.Prize{What: "coin", Count: 10}, Weight: 1}}}
	if err := h.store.Update(func(a *save.Account) error { a.Bits = 2500; a.Coins = 0; return nil }); err != nil {
		t.Fatal(err)
	}
	spin := func(n int) (int, map[string]any) {
		return h.call("spinningWheelSpinAPI", "spin", `{"apiID":90,"fb_logged":0,"spin":`+itoa(29000000+n)+`}`)
	}
	wheel := func() map[string]any {
		_, out := h.call("commonHomeAPI", "common_home", `{"apiID":88}`)
		return result(t, out)["wheel_spin"].(map[string]any)
	}
	if w := wheel(); w["spinId"] != float64(29000000) || w["cost"].(map[string]any)["count"] != float64(0) {
		t.Fatalf("first wheel: %v", w)
	}
	code, out := spin(0)
	r := result(t, out)
	if code != 200 || out["result_code"] != "S20000" || r["wheel_spin"].(map[string]any)["reward"].(map[string]any)["id"] != float64(1) || h.store.View().Coins != 10 {
		t.Fatalf("free spin: %d %v", code, out)
	}
	// Resent: the same prize, nothing new.
	if code, _ := spin(0); code != 200 || h.store.View().Coins != 10 || len(h.store.View().GearSpins) != 1 {
		t.Fatal("a resent spin must not pay again")
	}
	if code, _ := spin(5); code == 200 {
		t.Fatal("a spin never offered must be refused")
	}
	// Waiting: 1100, then 2200 Bits.
	if c := wheel()["cost"].(map[string]any)["count"]; c != float64(1100) {
		t.Fatalf("first paid price: %v", c)
	}
	spin(1)
	if a := h.store.View(); a.Bits != 1400 || a.Coins != 20 {
		t.Fatalf("paid spin: bits %d coins %d", a.Bits, a.Coins)
	}
	if _, out := spin(2); out["result_code"] != "E90006" || h.store.View().Bits != 1400 {
		t.Fatalf("2200 Bits with 1400 must be refused: %v", out)
	}
	// Six hours later the free spin is back and the price starts over.
	h.clock.T = h.clock.T.Add(6 * time.Hour)
	if c := wheel()["cost"].(map[string]any)["count"]; c != float64(0) {
		t.Fatalf("free again: %v", c)
	}
	spin(2)
	if c := wheel()["cost"].(map[string]any)["count"]; c != float64(1100) {
		t.Fatalf("price must start over: %v", c)
	}
}
