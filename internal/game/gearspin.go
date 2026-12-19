package game

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"revival/internal/config"
	"revival/internal/save"
	"revival/internal/wire"
)

// The prize wheel on the home screen: one free spin every few hours and,
// while waiting, paid spins whose price rises each time.

func init() {
	// The handler recognizes a resent spin from its number (no receipt).
	Register(Call{Script: "spinningWheelSpinAPI", Action: "spin", APIID: 90, Handler: gearSpin, ChangesSave: true, OwnRepeats: true})
}

// Spin numbers start here, so they never look like other ids.
const spinIDBase = 29000000

func spinWait(ctx *Ctx) time.Duration {
	return time.Duration(ctx.Config.GearSpin.FreeEveryHour) * time.Hour
}

// freeSpinAt is when the next free spin comes, and how many paid spins
// were made since the last free one. Without any spin it is now.
func freeSpinAt(ctx *Ctx, a *save.Account) (time.Time, int64) {
	var paid int64
	for i := len(a.GearSpins) - 1; i >= 0; i-- {
		if a.GearSpins[i].Paid == 0 {
			return a.GearSpins[i].At.Add(spinWait(ctx)), paid
		}
		paid++
	}
	return ctx.Clock.Now(), 0
}

// spinCost is what a spin costs now: nothing when the free spin is there.
func spinCost(ctx *Ctx, a *save.Account) int64 {
	g := ctx.Config.GearSpin
	at, paid := freeSpinAt(ctx, a)
	if !ctx.Clock.Now().Before(at) {
		return 0
	}
	if g.PaidFirstBits == 0 {
		return -1 // no paid spins: wait for the free one
	}
	return g.PaidFirstBits + g.PaidStepBits*paid
}

// wheelJSON is the wheel as the home screen and a spin answer show it.
func wheelJSON(ctx *Ctx, a *save.Account) map[string]any {
	now := ctx.Clock.Now()
	at, _ := freeSpinAt(ctx, a)
	cost := max(0, spinCost(ctx, a))
	prizes := []any{}
	for i, p := range ctx.Config.GearSpin.Prizes {
		typ, obj, count := prizeJSON(p.Prize)
		prizes = append(prizes, map[string]any{"id": i + 1, "oid": obj, "type": typ, "count": count})
	}
	end := at
	if now.After(end) {
		end = now
	}
	return map[string]any{"spinId": spinIDBase + len(a.GearSpins), "requireFB": 0,
		"cost":              map[string]any{"id": -1, "oid": 3, "type": 3, "count": cost},
		"freeSpinTimeStamp": ServerTime(at), "endTimeStamp": ServerTime(end.Add(spinWait(ctx))),
		"prizes": prizes}
}

// wheelOpen says whether the home screen shows the wheel.
func wheelOpen(ctx *Ctx) bool { return ctx.Config != nil && ctx.Config.GearSpin.Open }

// prizeFits says whether a prize can be given now.
func prizeFits(ctx *Ctx, a *save.Account, p config.Prize) bool {
	switch {
	case p.What == "card":
		return int64(len(a.Cards))+p.Count <= boxSlots(ctx, a)
	case p.What == "item" && p.Number == itemHardDrive:
		return boxSlots(ctx, a)+(itemCount(a, itemHardDrive)+p.Count)*slotsPerHardDrive <= maxBoxSlots(ctx)
	}
	return true
}

func spinAnswer(ctx *Ctx, req *wire.Request, prize int64) (wire.Response, error) {
	account, err := login(ctx, req)
	if err != nil {
		return wire.Response{}, err
	}
	wheel := wheelJSON(ctx, ctx.Account)
	wheel["reward"] = map[string]any{"id": prize}
	return wire.Response{Code: "S20000", Result: map[string]any{"result": account.Result, "wheel_spin": wheel}}, nil
}

// gearSpin spins the wheel. "spin" is the number the home screen offered;
// an earlier number is a resent spin and gets its prize again.
// Answers: "S20000" with the account and the prize; "E90006" when the spin
// cannot be paid (or is not free yet without paid spins); "E60001" when
// the prize does not fit (box full), with nothing paid.
func gearSpin(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	if !wheelOpen(ctx) {
		return wire.Response{}, errors.New("the prize wheel is closed in the settings")
	}
	a := ctx.Account
	spin, ok := req.Int("spin")
	n := spin - spinIDBase
	if !ok || n < 0 || n > int64(len(a.GearSpins)) {
		return wire.Response{}, fmt.Errorf("spin %d was not offered", spin)
	}
	if n < int64(len(a.GearSpins)) {
		return spinAnswer(ctx, req, a.GearSpins[n].Prize)
	}
	cost := spinCost(ctx, a)
	if cost < 0 || cost > a.Bits {
		return wire.Response{Code: "E90006", Result: map[string]any{}}, nil
	}
	prizes := ctx.Config.GearSpin.Prizes
	var total int64
	for _, p := range prizes {
		total += p.Weight
	}
	pick, slot := rand.Int64N(total), 0
	for ; pick >= prizes[slot].Weight; slot++ {
		pick -= prizes[slot].Weight
	}
	p := prizes[slot].Prize
	if !prizeFits(ctx, a, p) {
		return wire.Response{Code: "E60001", Result: map[string]any{}}, nil
	}
	a.Bits -= cost
	typ, _, count := prizeJSON(p)
	if err := giveReward(ctx, a, typ, p.Number, count); err != nil {
		return wire.Response{}, fmt.Errorf("prize wheel: %w", err)
	}
	a.GearSpins = append(a.GearSpins, save.GearSpin{At: ctx.Clock.Now().UTC(), Prize: int64(slot + 1), Paid: cost})
	return spinAnswer(ctx, req, int64(slot+1))
}
