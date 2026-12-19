package game

import (
	"errors"
	"time"

	"revival/internal/save"
)

// Energy (the game's "action points") pays for battles and comes back one
// point at a time.

// energyInterval is how many seconds one energy point takes to come back
// (a setting). It is never 0: the game divides by it and freezes at the
// first tutorial message.
func energyInterval(ctx *Ctx) int64 {
	if ctx.Config == nil || ctx.Config.Economy.EnergySecondsPerPoint <= 0 {
		return 180
	}
	return int64(ctx.Config.Economy.EnergySecondsPerPoint)
}

// boxSlots is how many cards the player can keep: what hard drives made
// it, or the starting number from the settings.
func boxSlots(ctx *Ctx, a *save.Account) int64 {
	if a.Slots > 0 {
		return a.Slots
	}
	if ctx.Config == nil || ctx.Config.Economy.StartingBoxSlots <= 0 {
		return 50
	}
	return int64(ctx.Config.Economy.StartingBoxSlots)
}

// defaultMaxEnergy is used when the game files are missing.
const defaultMaxEnergy = 15

func maxEnergy(ctx *Ctx, level int64) int64 {
	if ctx.Battles != nil {
		if p, ok := ctx.Battles.Params(level); ok && p.MaxEnergy > 0 {
			return p.MaxEnergy
		}
	}
	return defaultMaxEnergy
}

// energyNow returns the current energy and the seconds until it is full.
func energyNow(ctx *Ctx, a *save.Account) (energy, secondsToFull int64) {
	full := maxEnergy(ctx, a.Level)
	left := a.EnergyFullAt.Sub(ctx.Clock.Now())
	if left <= 0 {
		return full, 0
	}
	secondsToFull = int64((left + time.Second - 1) / time.Second)
	interval := energyInterval(ctx)
	missing := (secondsToFull + interval - 1) / interval
	if missing > full {
		missing = full
	}
	return full - missing, secondsToFull
}

var errNoEnergy = errors.New("not enough energy")

// spendEnergy takes energy for a battle.
func spendEnergy(ctx *Ctx, a *save.Account, cost int64) error {
	if energy, _ := energyNow(ctx, a); cost > energy {
		return errNoEnergy
	}
	now := ctx.Clock.Now()
	from := a.EnergyFullAt
	if from.Before(now) {
		from = now
	}
	a.EnergyFullAt = from.Add(time.Duration(cost*energyInterval(ctx)) * time.Second).UTC()
	return nil
}

// refillEnergy fills energy up, as on a level up.
func refillEnergy(a *save.Account) { a.EnergyFullAt = time.Time{} }

// addEnergy gives back some energy points, never above the maximum.
func addEnergy(ctx *Ctx, a *save.Account, points int64) {
	now := ctx.Clock.Now()
	if !a.EnergyFullAt.After(now) {
		return
	}
	a.EnergyFullAt = a.EnergyFullAt.Add(-time.Duration(points*energyInterval(ctx)) * time.Second)
	if !a.EnergyFullAt.After(now) {
		a.EnergyFullAt = time.Time{}
	}
}
