package httpserver

import (
	"testing"
	"time"

	"revival/internal/masters"
	"revival/internal/save"
)

func TestDailyLogin(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.Gifts = nil
	var cal []masters.DailyReward
	for d := int64(1); d <= 30; d++ {
		cal = append(cal, masters.DailyReward{Day: d, Type: 7, Count: 10 * d}) // day d: 10*d premium
	}
	cal[1] = masters.DailyReward{Day: 2, Type: 2, Object: 2, Count: 1} // day 2: one battery
	h.env.Daily = cal

	home := func() (string, map[string]any) {
		_, out := h.call("commonHomeAPI", "common_home", `{"apiID":88}`)
		code := out["result_code"].(map[string]any)["daily_login"].(string)
		return code, result(t, out)["daily_login"].(map[string]any)
	}
	take := func(id float64) (int, map[string]any) {
		return h.call("giftAPI", "get_all", `{"apiID":5,"gift_box_ids":[`+itoa(int(id))+`]}`)
	}

	code, d := home()
	gift := d["gift_box_list"].([]any)[0].(map[string]any)
	if code != "s70004" || d["login_bonus"] != float64(1) || gift["count"] != float64(50) || gift["route"] != float64(10) {
		t.Fatalf("day 1 offer: %s %v", code, d)
	}
	if c, out := take(gift["id"].(float64)); c != 200 || result(t, out)["coin"] != float64(50) {
		t.Fatalf("day 1 take: %d %v", c, out)
	}
	if code, d = home(); code != "" || d["login_bonus"] != float64(1) || d["login_bonus_flg"] != float64(0) {
		t.Fatalf("after taking day 1: %s %v", code, d)
	}
	// Sent again, the same call is a resend: same answer, nothing paid twice.
	take(gift["id"].(float64))
	if a := h.store.View(); a.Coins != 50 {
		t.Fatalf("a daily reward was paid twice: %d", a.Coins)
	}
	// Asked together with another id it is a new call, and refused.
	if c, _ := h.call("giftAPI", "get_all", `{"apiID":5,"gift_box_ids":[1,`+itoa(int(gift["id"].(float64)))+`]}`); c == 200 {
		t.Fatal("a daily reward cannot be taken twice")
	}
	// Next day: day 2. Three days later: day 3 (missed days are not made up).
	h.clock.Advance(24 * time.Hour)
	_, d = home()
	gift = d["gift_box_list"].([]any)[0].(map[string]any)
	if d["login_bonus"] != float64(2) || gift["type"] != float64(2) {
		t.Fatalf("day 2 offer: %v", d)
	}
	take(gift["id"].(float64))
	h.clock.Advance(72 * time.Hour)
	if _, d = home(); d["login_bonus"] != float64(3) {
		t.Fatalf("after a gap: %v", d)
	}
	// After day 30 the calendar starts again, with new present numbers.
	h.update(func(a *save.Account) { a.DailyNext = 30 })
	_, d = home()
	gift = d["gift_box_list"].([]any)[0].(map[string]any)
	take(gift["id"].(float64))
	h.clock.Advance(24 * time.Hour)
	_, d = home()
	again := d["gift_box_list"].([]any)[0].(map[string]any)
	if d["login_bonus"] != float64(1) || again["id"] == gift["id"] {
		t.Fatalf("after day 30: %v", d)
	}
}
