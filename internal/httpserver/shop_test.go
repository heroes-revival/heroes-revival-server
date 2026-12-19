package httpserver

import (
	"maps"
	"strconv"
	"testing"

	"revival/internal/masters"
	"revival/internal/save"
)

func TestShopBuild(t *testing.T) {
	tables := masters.InventedShopTables()
	maps.Copy(tables, masters.InventedGrowthTables())
	if _, _, err := masters.BuildShop(tables, []masters.ShopSpec{{ID: 5, Price: -1}}); err == nil {
		t.Fatal("a new product needs an item, a count and a price")
	}
	if _, _, err := masters.BuildShop(tables, []masters.ShopSpec{{ID: 99, Price: -1}}); err == nil {
		t.Fatal("a pack of the table needs its contents in the settings")
	}
	shop, skipped, err := masters.BuildShop(tables, []masters.ShopSpec{{ID: 1, Price: 40, Name: "Cheap"},
		{ID: 500, Price: 10, Contents: []masters.Content{{Type: 1, Object: 777, Count: 1}}}})
	if err != nil || len(shop) != 1 || shop[0].Price != 40 || shop[0].Name != "Cheap" || shop[0].ItemID != 2 ||
		len(skipped) != 1 || skipped[0] != 500 {
		t.Fatalf("settings override the table and products with missing cards are left out: %v %v %v", shop, skipped, err)
	}
}

func TestShopPack(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	_, out := h.call("shopAPI", "list", `{"apiID":28}`)
	list := result(t, out)["shop_product"].([]any)
	pack := list[3].(map[string]any)
	if pack["item_id"] != float64(-1) || len(pack["shop_multi_product_item"].([]any)) != 2 || pack["price"] != float64(500) {
		t.Fatalf("pack in the list: %v", pack)
	}
	if code, _ := h.call("shopAPI", "buy", `{"apiID":29,"shop_product_id":99,"context":"shop_menu","free_tickets":0}`); code == 200 {
		t.Fatal("a pack is bought with multi_buy")
	}
	h.update(func(a *save.Account) { a.Coins = 600 })
	before := len(h.store.View().Cards)
	code, out := h.call("shopAPI", "multi_buy", `{"apiID":30,"shop_product_id":99,"free_tickets":0}`)
	r := result(t, out)
	if code != 200 || out["result_code"] != "s120000" || r["coin"] != float64(100) || len(r["buy_cards"].([]any)) != 1 ||
		len(r["buy_item"].([]any)) != 1 || len(h.store.View().Cards) != before+1 {
		t.Fatalf("multi_buy: %d %v", code, out)
	}
	if code, _ := h.call("shopAPI", "multi_buy", `{"apiID":30,"shop_product_id":1,"free_tickets":0}`); code == 200 {
		t.Fatal("a single item is bought with buy")
	}
}

func TestShop(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	_, out := h.call("shopAPI", "list", `{"apiID":28}`)
	if list := result(t, out)["shop_product"].([]any); len(list) != 4 || list[0].(map[string]any)["price"] != float64(75) {
		t.Fatalf("shop list: %v", out)
	}
	buy := func(product int, from string) (int, map[string]any) {
		return h.call("shopAPI", "buy", `{"apiID":29,"shop_product_id":`+itoa(product)+`,"context":"`+from+`","free_tickets":0}`)
	}
	if code, _ := buy(1, "shop_menu"); code == 200 {
		t.Fatal("buying without coins must be refused")
	}
	if err := h.store.Update(func(a *save.Account) error { a.Coins = 400; return nil }); err != nil {
		t.Fatal(err)
	}
	code, out := buy(7, "shop_menu")
	if r := result(t, out); code != 200 || out["result_code"] != "s120000" || r["coin"] != float64(300) || r["count"] != float64(10) {
		t.Fatalf("buy capacitors: %d %v", code, out)
	}
	if code, _ := buy(7, "not_enough_menu"); code == 200 {
		t.Fatal("capacitors outside the shop screen must be refused")
	}
	if code, _ := buy(123, "game_over_menu"); code == 200 {
		t.Fatal("a continue capsule after losing needs a battle in progress")
	}
	if code, _ := buy(1, "upgrade_menu"); code == 200 {
		t.Fatal("the box page sells only hard drives")
	}
	if code, _ := buy(5, "shop_menu"); code == 200 {
		t.Fatal("a product not on sale must be refused")
	}
	h.call("questAPI", "quest_start", startArea2)
	code, out = buy(123, "game_over_menu")
	if r := result(t, out); code != 200 || r["coin"] != float64(210) || r["count"] != float64(1) {
		t.Fatalf("buy capsule: %d %v", code, out)
	}
	code, out = h.call("homeAPI", "show_coins", `{"apiID":65}`)
	if r := result(t, out); code != 200 || out["result_code"] != "S70001" || r["coin"] != float64(210) || r["shop_product"] == nil {
		t.Fatalf("show_coins: %d %v", code, out)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
