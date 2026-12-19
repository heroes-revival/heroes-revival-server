package game

import (
	"errors"
	"fmt"
	"strings"

	"revival/internal/save"
	"revival/internal/wire"
)

// Using items from the bag. What each item does follows its description in
// the game's item table.

func init() {
	// Using the same item twice sends the same params, so no receipts here.
	Register(Call{Script: "itemAPI", Action: "use", APIID: 36, Handler: useItem, ChangesSave: true, OwnRepeats: true})
}

// Items with an effect on the server.
const (
	itemSmallBattery = 1  // "Recovers 50% energy."
	itemBattery      = 2  // "Recovers energy completely."
	itemHardDrive    = 3  // "+5 slots"; up to maxBoxSlots
	itemCapsule      = 33 // continues a lost battle; the battle itself is the game's
)

// slotsPerHardDrive is what one hard drive adds (the game's item text).
const slotsPerHardDrive = 5

// maxBoxSlots is the most slots hard drives can reach (a setting).
func maxBoxSlots(ctx *Ctx) int64 {
	if ctx.Config == nil || ctx.Config.Economy.MaxBoxSlots <= 0 {
		return 1010
	}
	return int64(ctx.Config.Economy.MaxBoxSlots)
}

// useItem uses one item. Answer: "s80000" with energy, box size and the full
// item list (the game rebuilds its bag from it, so it must be complete).
func useItem(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	id, ok1 := req.Int("item_id")
	count, ok2 := req.Int("count")
	context, ok3 := req.String("context")
	if !ok1 || !ok2 || !ok3 || count != 1 {
		return wire.Response{}, errors.New("item use needs item_id, count 1 and context")
	}
	if itemCount(a, id) < 1 {
		return wire.Response{}, fmt.Errorf("no item %d to use", id)
	}
	switch id {
	case itemSmallBattery, itemBattery:
		if !strings.HasPrefix(context, "quest_id=") && context != "item_sell_menu" {
			return wire.Response{}, fmt.Errorf("battery used from an unexpected place: %q", context)
		}
		full := maxEnergy(ctx, a.Level)
		energy, _ := energyNow(ctx, a)
		if energy >= full {
			return wire.Response{}, errors.New("energy is already full")
		}
		if id == itemBattery {
			refillEnergy(a)
		} else {
			addEnergy(ctx, a, (full+1)/2)
		}
	case itemHardDrive:
		if boxSlots(ctx, a) >= maxBoxSlots(ctx) {
			return wire.Response{}, fmt.Errorf("the box already has the maximum of %d slots", maxBoxSlots(ctx))
		}
		a.Slots = min(maxBoxSlots(ctx), boxSlots(ctx, a)+slotsPerHardDrive)
		a.Missions.HardDrivesUsed++
	case itemCapsule:
		area, ok := req.Int("quest_area_id")
		if !ok || a.Battle == nil || a.Battle.Area != area || context != fmt.Sprintf("quest_area_id=%d", area) {
			return wire.Response{}, errors.New("a continue capsule works only in the battle in progress")
		}
	default:
		return wire.Response{}, fmt.Errorf("item %d cannot be used this way yet", id)
	}
	takeItem(a, id)
	energy, toFull := energyNow(ctx, a)
	return wire.Response{Code: "s80000", Result: map[string]any{
		"action_point": energy, "time_to_max_action_point": toFull,
		"max_digimon_count": boxSlots(ctx, a), "item": itemsJSON(a),
	}}, nil
}

// takeItem removes one item, dropping empty stacks.
func takeItem(a *save.Account, id int64) {
	for i := range a.Items {
		if a.Items[i].ID == id {
			a.Items[i].Count--
			if a.Items[i].Count <= 0 {
				a.Items = append(a.Items[:i], a.Items[i+1:]...)
			}
			return
		}
	}
}
