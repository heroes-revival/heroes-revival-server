package game

import (
	"errors"
	"fmt"

	"revival/internal/save"
	"revival/internal/wire"
)

// The training zone: cards left in a slot gain experience over time.

func init() {
	// The same slots and collection can be sent again later and mean a new
	// collection, so each call is new (a resent one carries the same tsec).
	Register(Call{Script: "trainingZoneAPI", Action: "training_get", APIID: 83, Handler: training, ChangesSave: true, NewEachTime: true})
}

// trainingOpen says whether the player has the training zone.
func trainingOpen(ctx *Ctx, a *save.Account) bool {
	return ctx.Config != nil && ctx.Config.Training.Open && a.Level >= ctx.Config.Training.UnlockLevel
}

func trainingSlots(ctx *Ctx, a *save.Account) []save.TrainingSlot {
	n := ctx.Config.Training.Slots
	for len(a.Training) < n {
		a.Training = append(a.Training, save.TrainingSlot{})
	}
	return a.Training[:n]
}

// trainingJSON is the slots as login and training answers show them.
func trainingJSON(ctx *Ctx, a *save.Account) []any {
	out := []any{}
	slots := make([]save.TrainingSlot, ctx.Config.Training.Slots)
	copy(slots, a.Training)
	for i, s := range slots {
		id := s.Card
		if id == 0 {
			id = -1
		}
		out = append(out, map[string]any{"id": i + 1, "inventory_id": id, "date": s.Since,
			"cost": 0, "cost_free_tickets": 0, "min_lvl": 1, "speed": 1})
	}
	return out
}

// trainingCap is the level training stops at for a card.
func trainingCap(ctx *Ctx, c save.Card) int64 {
	return min(ctx.Config.Training.MaxLevel, levelLimit(ctx, c))
}

// trainable says why a card cannot start training, if it cannot.
func trainable(ctx *Ctx, a *save.Account, id int64) error {
	c, found := findCard(a, id)
	if !found {
		return fmt.Errorf("card %d is not owned", id)
	}
	if c.InAnyTeam() {
		return fmt.Errorf("card %d is in a team", id)
	}
	// Only creatures train: material cards have other growth types.
	if f, ok := ctx.Growth.Facts(c.CardID); !ok || f.Type < 0 || f.Type > 3 {
		return fmt.Errorf("card %d cannot train", id)
	}
	if c.Level >= trainingCap(ctx, c) {
		return fmt.Errorf("card %d is already at its training level limit", id)
	}
	return nil
}

// trainLevels raises the card in a slot by the levels its time paid for
// (at most one when single), keeping no leftover experience. It says
// whether the card grew.
func trainLevels(ctx *Ctx, a *save.Account, slot save.TrainingSlot, single bool) (bool, error) {
	i := cardIndex(a, slot.Card)
	if i < 0 {
		return false, fmt.Errorf("card %d in training is not owned", slot.Card)
	}
	t := ctx.Config.Training
	budget := (ctx.Clock.Now().Unix() - slot.Since) / t.SecondsPerStep * t.ExpPerStep
	c := a.Cards[i]
	grew := false
	for c.Level < trainingCap(ctx, c) {
		next, ok := ctx.Growth.ExpForLevel(c.Level + 1)
		if !ok {
			return false, fmt.Errorf("no experience number for level %d", c.Level+1)
		}
		need := max(0, next-c.Exp)
		if budget < need {
			break
		}
		add, err := ctx.Growth.StatGain(c.CardID, c.Level, c.Level+1)
		if err != nil {
			return false, err
		}
		budget -= need
		c.Exp, c.Level = max(c.Exp, next), c.Level+1
		c.HP, c.Attack, c.Speed, c.Defense, c.Support =
			c.HP+add[0], c.Attack+add[1], c.Speed+add[2], c.Defense+add[3], c.Support+add[4]
		grew = true
		if single {
			break
		}
	}
	a.Cards[i] = c
	return grew, nil
}

// training opens the training zone (no params), changes the cards in the
// slots (training_slots lists every slot), or collects one level from a
// slot (slot_levelup_id, with the slots unchanged). Answer "S18001": the
// slots, slot_levelup_id (the slot that gave a level, else -1) and the
// whole account in result.result.
func training(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if ctx.Growth == nil || !trainingOpen(ctx, a) {
		return wire.Response{}, errors.New("the training zone is not open for this player")
	}
	slots := trainingSlots(ctx, a)
	collected := int64(-1)
	if rows, sent := req.Params["training_slots"]; sent {
		list, ok := rows.([]any)
		if !ok || len(list) != len(slots) {
			return wire.Response{}, fmt.Errorf("training_slots must list all %d slots", len(slots))
		}
		want := make([]int64, len(slots))
		seen := map[int64]bool{}
		filled := map[int]bool{}
		for _, r := range list {
			m, ok := r.(map[string]any)
			id, ok1 := number(m, "id")
			card, ok2 := number(m, "inventory_id")
			if !ok || !ok1 || !ok2 || len(m) != 2 || id < 1 || id > int64(len(slots)) || filled[int(id)] || card == 0 || card < -1 {
				return wire.Response{}, errors.New("training_slots has a bad or repeated entry")
			}
			filled[int(id)] = true
			if card == -1 {
				card = 0
			} else if seen[card] {
				return wire.Response{}, fmt.Errorf("card %d is in two slots", card)
			}
			seen[card] = true
			want[id-1] = card
		}
		collect, asked := req.Int("slot_levelup_id")
		if asked && collect != -1 {
			// Collect: the slots stay as they are.
			if collect < 1 || collect > int64(len(slots)) {
				return wire.Response{}, fmt.Errorf("slot %d does not exist", collect)
			}
			for i := range slots {
				if want[i] != slots[i].Card {
					return wire.Response{}, errors.New("a collection cannot also change the slots")
				}
			}
			s := &slots[collect-1]
			if s.Card != 0 {
				grew, err := trainLevels(ctx, a, *s, true)
				if err != nil {
					return wire.Response{}, err
				}
				if grew {
					s.Since = ctx.Clock.Now().Unix()
					collected = collect
				}
			}
		} else {
			// Change: a card taken out keeps every level it finished.
			for i := range slots {
				if want[i] == slots[i].Card {
					continue
				}
				if slots[i].Card != 0 {
					if _, err := trainLevels(ctx, a, slots[i], false); err != nil {
						return wire.Response{}, err
					}
				}
				slots[i] = save.TrainingSlot{}
			}
			for i := range slots {
				if want[i] == 0 || want[i] == slots[i].Card {
					continue
				}
				if err := trainable(ctx, a, want[i]); err != nil {
					return wire.Response{}, err
				}
				slots[i] = save.TrainingSlot{Card: want[i], Since: ctx.Clock.Now().Unix()}
			}
		}
	}
	account, err := login(ctx, req)
	if err != nil {
		return wire.Response{}, err
	}
	return wire.Response{Code: "S18001", Result: map[string]any{
		"training_slots": trainingJSON(ctx, a), "slot_levelup_id": collected, "slot_unlocked_id": -1,
		"update_player_info": 1, "result": account.Result,
	}}, nil
}
