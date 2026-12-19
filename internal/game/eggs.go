package game

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"

	"revival/internal/config"
	"revival/internal/masters"
	"revival/internal/wire"
)

// Eggs (the game calls them "gasha"): pay, hatch random cards.

func init() {
	Register(Call{Script: "gashaAPI", Action: "list", APIID: 24, Handler: eggList})
	Register(Call{Script: "gashaAPI", Action: "list_all_active_digimons", APIID: 27, Handler: eggContents})
}

// EggOffer is an egg from the settings with the cards it can hatch.
type EggOffer struct {
	config.Egg
	Pool []masters.PoolCard
}

// BuildEggs prepares the eggs from the settings. hasArt says whether the
// game files have a card picture.
func BuildEggs(eggs []config.Egg, g *masters.Growth, hasArt func(image int64) bool) ([]EggOffer, error) {
	var out []EggOffer
	for _, e := range eggs {
		pool, err := g.EggPool(e.StarChances(), e.Cards, hasArt)
		if err != nil {
			return nil, fmt.Errorf("egg %d (%s): %w", e.ID, e.Name, err)
		}
		out = append(out, EggOffer{Egg: e, Pool: pool})
	}
	return out, nil
}

// eggDates is when eggs are shown. The game counts seconds in 32 bits, so
// the end must stay before 2038 or the list reloads forever.
var eggDates = [2]string{"1970-01-01 00:00:00", "2037-12-31 00:00:00"}

// eggList lists the eggs. The game asks twice: current eggs, then coming
// ones (future 1), which are always none.
func eggList(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	info := []any{}
	if future, _ := req.Int("future"); future == 0 {
		for i, e := range ctx.Eggs {
			var p [3]config.EggPack
			copy(p[:], e.Packs)
			charge, object := 0, int64(0)
			switch {
			case e.PayWith == "coin":
				charge = 1
			case e.PayItem() > 0:
				charge, object = 2, e.PayItem() // any other value means "pay with this item"
			}
			info = append(info, map[string]any{
				"category_id": i + 1, "gasha_category_type": 0, "category_name": e.Name, "caption": e.Caption,
				"image_id": e.Picture, "image_count": 0, "image_size": 0, "url": "",
				"total_box_card_count": 0, "user_box_drew_count": 0, "priority_set": []any{},
				"gasha": []any{map[string]any{
					"gasha_id": e.ID, "gasha_name": e.Name, "caption": e.Caption, "charge_flg": charge, "object_id": object,
					"object_count_primary": p[0].Price, "object_count_secondary": p[1].Price, "object_count_tertiary": p[2].Price,
					"get_card_count_primary": p[0].Cards, "get_card_count_secondary": p[1].Cards, "get_card_count_tertiary": p[2].Cards,
					"bonus_primary": p[0].Bonus, "bonus": p[1].Bonus, "bonus_tertiary": p[2].Bonus,
					"display_start_date": eggDates[0], "display_end_date": eggDates[1],
				}},
			})
		}
	}
	return wire.Response{Code: "", Result: map[string]any{"gasha_info": info}}, nil
}

// eggContents is the egg information screen: which cards each egg holds.
// The game shows cards with a weight above 0 and sorts them itself.
func eggContents(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	info := []any{}
	for _, e := range ctx.Eggs {
		list := []any{}
		for _, c := range e.Pool {
			list = append(list, map[string]any{"card_id": c.CardID, "weight": max(1, int64(math.Round(c.Chance*1000)))})
		}
		info = append(info, map[string]any{"gasha_id": e.ID, "digimon_list": list})
	}
	return wire.Response{Code: "S50000", Result: map[string]any{"gasha_info": info}}, nil
}

// hatch picks one card by chance.
func hatch(pool []masters.PoolCard) int64 {
	total := 0.0
	for _, c := range pool {
		total += c.Chance
	}
	r := rand.Float64() * total
	for _, c := range pool {
		if r < c.Chance {
			return c.CardID
		}
		r -= c.Chance
	}
	return pool[len(pool)-1].CardID
}

// buyEgg buys a pack of an egg: offer_id picks the pack (0 to 2), multiple
// is 1 when the pack has more than one card. Answer: "s50000" with the new
// cards, all cards, the item list and the coin and friend point balances.
func buyEgg(ctx *Ctx, req *wire.Request, id string) (wire.Response, error) {
	a := ctx.Account
	var egg *EggOffer
	for i := range ctx.Eggs {
		if strconv.Itoa(ctx.Eggs[i].ID) == id {
			egg = &ctx.Eggs[i]
		}
	}
	if egg == nil {
		return wire.Response{}, fmt.Errorf("egg %q is not on sale", id)
	}
	if free, _ := req.Int("free"); free != 0 {
		return wire.Response{}, errors.New("free eggs are not offered")
	}
	offer, ok := req.Int("offer_id")
	if !ok || offer < 0 || int(offer) >= len(egg.Packs) {
		return wire.Response{}, errors.New("that pack is not offered")
	}
	pack := egg.Packs[offer]
	n := int64(pack.Cards + pack.Bonus)
	want := int64(0)
	if n > 1 {
		want = 1
	}
	if multiple, _ := req.Int("multiple"); multiple != want {
		return wire.Response{}, errors.New("multiple does not match the pack size")
	}
	price := int64(pack.Price)
	balance := map[string]*int64{"coin": &a.Coins, "friend_points": &a.FriendPoints}[egg.PayWith]
	if item := egg.PayItem(); item > 0 {
		if itemCount(a, item) < price {
			return wire.Response{}, errors.New("not enough tickets")
		}
	} else if *balance < price {
		return wire.Response{}, errors.New("not enough to pay for the egg")
	}
	if int64(len(a.Cards))+n > boxSlots(ctx, a) {
		return wire.Response{}, errors.New("the box is too full for this pack")
	}
	newCards := []any{}
	for i := int64(0); i < n; i++ {
		c, err := newCard(ctx, a, hatch(egg.Pool))
		if err != nil {
			return wire.Response{}, err
		}
		newCards = append(newCards, cardJSON(c))
	}
	if item := egg.PayItem(); item > 0 {
		for i := int64(0); i < price; i++ {
			takeItem(a, item)
		}
	} else {
		*balance -= price
	}
	if egg.PayWith == "coin" && price > 0 {
		a.Missions.PremiumEggCards += n
	}
	return wire.Response{Code: "s50000", Result: map[string]any{
		"new_cards": newCards, "cards": cardsJSON(a), "user_item": itemsJSON(a),
		"get_medal": []any{}, "gasha_extra_reward": []any{},
		"coin": a.Coins, "gasha_point": a.FriendPoints, "is_100gasha": 0,
	}}, nil
}
