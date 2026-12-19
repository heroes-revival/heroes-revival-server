package game

import (
	"time"

	"revival/internal/masters"
)

// The daily login calendar: one reward per day, offered on the home screen
// and taken like a present. Days missed are not made up; after day 30 the
// calendar starts again.

// dailyCalendarNumber is sent with the reward so the game draws the right calendar.
func dailyCalendarNumber(ctx *Ctx) int64 {
	if ctx.Config == nil {
		return 9
	}
	return ctx.Config.DailyLogin.Calendar
}

// today is the date in the settings' time zone.
func today(ctx *Ctx) time.Time {
	loc := time.Local
	if ctx.Config != nil && ctx.Config.Location != nil {
		loc = ctx.Config.Location
	}
	now := ctx.Clock.Now().In(loc)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
}

// dailyOffer is today's reward, if it was not taken yet.
func dailyOffer(ctx *Ctx) (day int64, reward masters.DailyReward, ok bool) {
	a := ctx.Account
	if len(ctx.Daily) != 30 {
		return 0, reward, false
	}
	if a.DailyFromDay != "" && today(ctx).Format("2006-01-02") < a.DailyFromDay {
		return 0, reward, false
	}
	day = max(1, a.DailyNext)
	return day, ctx.Daily[day-1], true
}

// dailyGiftID gives each calendar day of each round its own present number,
// above the numbers the settings may use.
func dailyGiftID(ctx *Ctx, day int64) int64 { return 2000000 + ctx.Account.DailyRounds*100 + day }

func dailyGiftJSON(ctx *Ctx, day int64, r masters.DailyReward) map[string]any {
	count, level := r.Count, 0
	if r.Type == 7 && ctx.Config != nil {
		count *= ctx.Config.DailyLogin.PremiumMultiplier
	}
	if r.Type == 1 {
		level = 1
	}
	return map[string]any{"id": dailyGiftID(ctx, day), "category": 0, "type": r.Type, "object_id": r.Object,
		"count": count, "card_level": level, "route": 10}
}

// dailyHome is the daily login part of the home screen: its status code and
// its result. With a reward waiting, "s70004" makes the game show the
// calendar; otherwise it only learns the last day taken.
func dailyHome(ctx *Ctx) (string, map[string]any) {
	info := map[string]any{"login_bonus_group_no": dailyCalendarNumber(ctx), "login_bonus_group_availability": 1}
	if day, r, ok := dailyOffer(ctx); ok {
		info["gift_box_list"] = []any{dailyGiftJSON(ctx, day, r)}
		info["login_bonus_flg"] = 1
		info["login_bonus"] = day
		return "s70004", info
	}
	last := max(1, ctx.Account.DailyNext) - 1
	if last == 0 && ctx.Account.DailyRounds > 0 {
		last = 30
	}
	info["gift_box_list"] = []any{}
	info["login_bonus_flg"] = 0
	info["login_bonus"] = last
	return "", info
}

// takeDaily gives today's reward if id names it. ok is false when it does not.
func takeDaily(ctx *Ctx, id int64) (map[string]any, bool, error) {
	day, r, offered := dailyOffer(ctx)
	if !offered || id != dailyGiftID(ctx, day) {
		return nil, false, nil
	}
	gift := dailyGiftJSON(ctx, day, r)
	if err := giveReward(ctx, ctx.Account, r.Type, r.Object, gift["count"].(int64)); err != nil {
		return nil, true, err
	}
	a := ctx.Account
	a.DailyNext = day + 1
	if a.DailyNext > 30 {
		a.DailyNext, a.DailyRounds = 1, a.DailyRounds+1
	}
	a.DailyFromDay = today(ctx).AddDate(0, 0, 1).Format("2006-01-02")
	return gift, true, nil
}
