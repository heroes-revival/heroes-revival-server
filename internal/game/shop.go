package game

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"revival/internal/config"
	"revival/internal/masters"
	"revival/internal/wire"
)

// The item shop. Prices are in the premium currency the game calls "coin".
// Real money purchases do not exist here; the currency comes from rewards.

func init() {
	Register(Call{Script: "shopAPI", Action: "list", APIID: 28, Handler: shopList})
	Register(Call{Script: "shopAPI", Action: "buy", APIID: 29, Handler: shopBuy, ChangesSave: true, NewEachTime: true})
	Register(Call{Script: "shopAPI", Action: "multi_buy", APIID: 30, Handler: shopBuyPack, ChangesSave: true, NewEachTime: true})
	Register(Call{Script: "homeAPI", Action: "show_coins", APIID: 65, Handler: showCoins})
}

// Where the game opens the shop from.
const (
	shopFromMenu      = "shop_menu"       // the shop screen
	shopFromNotEnough = "not_enough_menu" // "not enough energy" popup
	shopFromGameOver  = "game_over_menu"  // after losing: buy a continue
	shopFromUpgrade   = "upgrade_menu"    // the box page: buy and use a hard drive at once
)

// shopScreenOnly says whether an item is sold only on the shop screen:
// everything but batteries, hard drives and continue capsules (those the
// popups offer).
func shopScreenOnly(item int32) bool {
	return item != 1 && item != 2 && item != itemHardDrive && item != itemCapsule
}

// ShopSpecs turns the shop settings into what the shop builder reads.
func ShopSpecs(c *config.Config) []masters.ShopSpec {
	var out []masters.ShopSpec
	for _, p := range c.Shop.Products {
		s := masters.ShopSpec{ID: p.ID, Item: p.Item, Count: p.Count, Price: -1, Name: p.Name, Caption: p.Caption, Image: p.Image}
		if p.Price != nil {
			s.Price = *p.Price
		}
		for _, g := range p.Contents {
			typ := int32(2)
			if g.What == "card" {
				typ = 1
			}
			s.Contents = append(s.Contents, masters.Content{Type: typ, Object: int32(g.Number), Count: int32(g.Count)})
		}
		out = append(out, s)
	}
	return out
}

func productsJSON(shop []masters.Product) []any {
	out := []any{}
	for _, p := range shop {
		m := map[string]any{
			"id": p.ID, "name": p.Name, "caption": p.Caption, "image_id": p.Image,
			"item_id": p.ItemID, "quantity": p.Quantity, "price": p.Price, "impulse_buy": 0,
		}
		if len(p.Contents) > 0 {
			contents := []any{}
			for _, c := range p.Contents {
				contents = append(contents, map[string]any{"type": c.Type, "object_id": c.Object, "count": c.Count})
			}
			m["shop_multi_product_item"] = contents
		}
		out = append(out, m)
	}
	return out
}

func findProduct(ctx *Ctx, id int64) *masters.Product {
	for i := range ctx.Shop {
		if int64(ctx.Shop[i].ID) == id {
			return &ctx.Shop[i]
		}
	}
	return nil
}

// shopList answers with the products on sale.
func shopList(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	return wire.Response{Code: "", Result: map[string]any{"shop_product": productsJSON(ctx.Shop)}}, nil
}

// showCoins refreshes the balance: the whole login answer plus the products.
func showCoins(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	resp, err := login(ctx, req)
	if err != nil {
		return resp, err
	}
	resp.Code = "S70001"
	resp.Result.(map[string]any)["shop_product"] = productsJSON(ctx.Shop)
	return resp, nil
}

// shopBuy buys one product. Answer: "s120000" with the bought item's new
// stock, the balance, energy, box size and the full item list.
func shopBuy(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	id, ok1 := req.Int("shop_product_id")
	from, ok2 := req.String("context")
	if !ok1 || !ok2 {
		return wire.Response{}, errors.New("buy needs shop_product_id and context")
	}
	if tickets, _ := req.Int("free_tickets"); tickets != 0 || req.Params["free_tickets"] == true {
		return wire.Response{}, errors.New("buying with tickets is not supported")
	}
	p := findProduct(ctx, id)
	if p == nil || len(p.Contents) > 0 {
		return wire.Response{}, fmt.Errorf("product %d is not on sale as a single item", id)
	}
	switch from {
	case shopFromMenu, shopFromNotEnough:
	case shopFromGameOver:
		if p.ItemID != itemCapsule || a.Battle == nil {
			return wire.Response{}, errors.New("after losing, only a continue capsule for the battle in progress can be bought")
		}
	case shopFromUpgrade:
		if p.ItemID != itemHardDrive {
			return wire.Response{}, errors.New("the box page only sells hard drives")
		}
	default:
		return wire.Response{}, fmt.Errorf("unknown shop context %q", from)
	}
	if shopScreenOnly(p.ItemID) && from != shopFromMenu {
		return wire.Response{}, errors.New("this item is sold only on the shop screen")
	}
	if a.Coins < int64(p.Price) {
		return wire.Response{}, errors.New("not enough coins")
	}
	if from == shopFromUpgrade {
		// The box page buys and uses the hard drive in one step.
		if boxSlots(ctx, a) >= maxBoxSlots(ctx) {
			return wire.Response{}, fmt.Errorf("the box already has the maximum of %d slots", maxBoxSlots(ctx))
		}
		a.Slots = min(maxBoxSlots(ctx), boxSlots(ctx, a)+slotsPerHardDrive)
	} else {
		a.AddItems(int64(p.ItemID), int64(p.Quantity))
	}
	a.Coins -= int64(p.Price)
	energy, toFull := energyNow(ctx, a)
	return wire.Response{Code: "s120000", Result: map[string]any{
		"item_id": p.ItemID, "count": itemCount(a, int64(p.ItemID)), "coin": a.Coins,
		"action_point": energy, "time_to_max_action_point": toFull,
		"max_digimon_count": boxSlots(ctx, a), "max_teams_count": -1, "max_unlockable_teams": 5,
		"item": itemsJSON(a), "shop_product": productsJSON(ctx.Shop),
	}}, nil
}

// shopBuyPack buys a pack: its cards and items at once. Answer "s120000":
// the cards bought (buy_cards) and every card, the items bought (buy_item)
// and every item, the balance and the products.
func shopBuyPack(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	id, ok := req.Int("shop_product_id")
	if tickets, _ := req.Int("free_tickets"); !ok || tickets != 0 {
		return wire.Response{}, errors.New("multi_buy needs shop_product_id and no tickets")
	}
	p := findProduct(ctx, id)
	if p == nil || len(p.Contents) == 0 {
		return wire.Response{}, fmt.Errorf("pack %d is not on sale", id)
	}
	if a.Coins < int64(p.Price) {
		return wire.Response{}, errors.New("not enough coins")
	}
	cards := int64(0)
	for _, c := range p.Contents {
		if c.Type == 1 {
			cards += int64(c.Count)
		}
	}
	if cards > 0 && int64(len(a.Cards))+cards > boxSlots(ctx, a) {
		return wire.Response{}, errors.New("the box has no room for the pack's cards")
	}
	newCards, bought := []any{}, map[int64]int64{}
	for _, c := range p.Contents {
		if c.Type == 1 {
			for range c.Count {
				card, err := newCard(ctx, a, int64(c.Object))
				if err != nil {
					return wire.Response{}, err
				}
				newCards = append(newCards, cardJSON(card))
			}
		} else {
			a.AddItems(int64(c.Object), int64(c.Count))
			bought[int64(c.Object)] += int64(c.Count)
		}
	}
	a.Coins -= int64(p.Price)
	boughtItems := []any{}
	for _, item := range slices.Sorted(maps.Keys(bought)) {
		boughtItems = append(boughtItems, map[string]any{"item_id": item, "count": bought[item]})
	}
	return wire.Response{Code: "s120000", Result: map[string]any{
		"bucket": 0, "buy_cards": newCards, "cards": cardsJSON(a), "buy_item": boughtItems,
		"item": itemsJSON(a), "coin": a.Coins, "shop_product": productsJSON(ctx.Shop),
	}}, nil
}
