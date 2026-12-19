package httpserver

import (
	"testing"

	"revival/internal/config"
)

func TestGiftBox(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.Gifts = []config.Gift{
		{ID: 1, What: "coin", Count: 1000},
		{ID: 2, What: "item", Number: 2, Count: 3},
		{ID: 3, What: "card", Number: 88, Count: 1},
	}
	_, out := h.call("commonHomeAPI", "common_home", `{"apiID":88}`)
	box := result(t, out)["gift_box_list"].(map[string]any)["gift_box_list"].([]any)
	if len(box) != 3 || box[0].(map[string]any)["type"] != float64(7) {
		t.Fatalf("gift box: %v", box)
	}
	if code, _ := h.call("giftAPI", "get_all", `{"apiID":5,"gift_box_ids":[9]}`); code == 200 {
		t.Fatal("a gift that is not in the box must be refused")
	}
	if code, _ := h.call("giftAPI", "get_all", `{"apiID":5,"gift_box_ids":[1,1]}`); code == 200 {
		t.Fatal("a gift listed twice must be refused")
	}
	code, out := h.call("giftAPI", "get_all", `{"apiID":5,"gift_box_ids":[1,2,3]}`)
	r := result(t, out)
	if code != 200 || r["coin"] != float64(1000) || len(r["item"].([]any)) != 1 || len(r["cards"].([]any)) != 4 {
		t.Fatalf("taking gifts: %d %v", code, out)
	}
	_, out = h.call("commonHomeAPI", "common_home", `{"apiID":88}`)
	if _, has := result(t, out)["gift_box_list"]; has {
		t.Fatal("taken gifts must leave the box")
	}
	// A new present in the settings reaches the same save.
	h.env.Config.Gifts = append(h.env.Config.Gifts, config.Gift{ID: 4, What: "bits", Count: 500})
	if code, out := h.call("giftAPI", "get_all", `{"apiID":5,"gift_box_ids":[4]}`); code != 200 || result(t, out)["gold"] != float64(500) {
		t.Fatalf("new present: %d %v", code, out)
	}
}
