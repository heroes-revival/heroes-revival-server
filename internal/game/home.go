package game

import "revival/internal/wire"

// The calls the game makes when it opens the world map.

func init() {
	Register(Call{Script: "commonHomeAPI", Action: "common_home", APIID: 88, Handler: commonHome})
}

// commonHome is the home screen summary. An empty friend list is enough to
// open the map; daily rewards, gifts and events arrive in later steps.
func commonHome(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	result := map[string]any{"friendpoints_list": []any{}}
	if gifts := giftsJSON(ctx); len(gifts) > 0 {
		result["gift_box_list"] = map[string]any{"gift_box_list": gifts, "invite_count": 0}
	}
	if wheelOpen(ctx) {
		result["wheel_spin"] = wheelJSON(ctx, ctx.Account)
	}
	if len(ctx.Daily) != 30 {
		return wire.Response{ObjectCode: true, Result: result}, nil
	}
	code, daily := dailyHome(ctx)
	result["daily_login"] = daily
	return wire.Response{ObjectCode: true, CodeFields: map[string]any{"daily_login": code}, Result: result}, nil
}
