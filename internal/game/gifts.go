package game

import (
	"errors"
	"fmt"
	"slices"

	"revival/internal/config"
	"revival/internal/wire"
)

// The gift box: presents from the settings, shown on the home screen and
// taken with one call.

func init() {
	Register(Call{Script: "giftAPI", Action: "get_all", APIID: 5, Handler: takeGifts, ChangesSave: true})
}

// waitingGifts are the presents from the settings this save has not taken.
func waitingGifts(ctx *Ctx) []config.Gift {
	if ctx.Config == nil {
		return nil
	}
	var out []config.Gift
	for _, g := range ctx.Config.Gifts {
		if !slices.Contains(ctx.Account.GiftsTaken, int64(g.ID)) {
			out = append(out, g)
		}
	}
	return out
}

func giftJSON(g config.Gift) map[string]any {
	typ, obj, count := prizeJSON(config.Prize{What: g.What, Number: g.Number, Count: g.Count})
	return map[string]any{"id": g.ID, "category": 0, "type": typ, "object_id": obj,
		"count": count, "card_level": 0, "route": 0}
}

func giftsJSON(ctx *Ctx) []any {
	out := []any{}
	for _, g := range waitingGifts(ctx) {
		out = append(out, giftJSON(g))
	}
	return out
}

// takeGifts takes the presents in gift_box_ids. Answer: empty status with
// the presents taken, every card, the items and the balances.
func takeGifts(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	ids, ok := intList(req.Params["gift_box_ids"])
	if !ok || len(ids) == 0 {
		return wire.Response{}, errors.New("get_all needs gift_box_ids")
	}
	waiting := map[int64]config.Gift{}
	for _, g := range waitingGifts(ctx) {
		waiting[int64(g.ID)] = g
	}
	var cards int64
	seen := map[int64]bool{}
	dailyDay, dailyReward, dailyOK := dailyOffer(ctx)
	for _, id := range ids {
		g, ok := waiting[id]
		if seen[id] {
			return wire.Response{}, fmt.Errorf("gift %d is listed twice", id)
		}
		seen[id] = true
		if dailyOK && id == dailyGiftID(ctx, dailyDay) {
			if dailyReward.Type == 1 {
				cards += dailyReward.Count
			}
			continue
		}
		if !ok {
			return wire.Response{}, fmt.Errorf("gift %d is not in the box", id)
		}
		if g.What == "card" {
			cards += g.Count
		}
	}
	if int64(len(a.Cards))+cards > boxSlots(ctx, a) {
		return wire.Response{}, errors.New("the box is too full for these cards")
	}
	taken := []any{}
	for _, id := range ids {
		if gift, daily, err := takeDaily(ctx, id); daily {
			if err != nil {
				return wire.Response{}, fmt.Errorf("daily reward: %w", err)
			}
			taken = append(taken, gift)
			continue
		}
		g := waiting[id]
		if err := giveReward(ctx, a, config.GiftTypes[g.What], g.Number, g.Count); err != nil {
			return wire.Response{}, fmt.Errorf("gift %d: %w", id, err)
		}
		a.GiftsTaken = append(a.GiftsTaken, id)
		taken = append(taken, giftJSON(g))
	}
	energy, toFull := energyNow(ctx, a)
	return wire.Response{Code: "", Result: map[string]any{
		"gift_box_list": taken, "cards": cardsJSON(a), "item": itemsJSON(a),
		"coin": a.Coins, "gold": a.Bits, "friend_point": a.FriendPoints, "invite_count": 0,
		"max_digimon_count": boxSlots(ctx, a), "action_point": energy, "time_to_max_action_point": toFull,
	}}, nil
}
