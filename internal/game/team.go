package game

import (
	"errors"
	"fmt"
	"math"

	"revival/internal/save"
	"revival/internal/wire"
)

// Team editing and selling cards.

func init() {
	Register(Call{Script: "cardAPI", Action: "deck_edit", APIID: 11, Handler: teamEdit, ChangesSave: true})
	Register(Call{Script: "cardAPI", Action: "sell", APIID: 12, Handler: sellCards, ChangesSave: true})
}

// teamEdit replaces the teams. The game sends every open team as a list of
// {user_card_id, deck_status} (the place, 1 to 5; places may be skipped and
// a team may be empty) and the three team choices. A card may be in several
// teams. Answer: "s10000" echoing the teams and choices.
func teamEdit(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if a.Battle != nil {
		return wire.Response{}, errors.New("teams cannot change during a battle")
	}
	groups, ok := req.Params["decks"].([]any)
	if !ok || int64(len(groups)) != a.OpenTeams() {
		return wire.Response{}, fmt.Errorf("deck_edit must list exactly the %d open teams", a.OpenTeams())
	}
	choices := [3]int64{}
	for i, key := range []string{"use_deck_no", "pvp_use_deck_no", "pvp_def_use_deck_no"} {
		v, ok := req.Int(key)
		if !ok || v < 0 || v >= a.OpenTeams() {
			return wire.Response{}, fmt.Errorf("deck_edit %s is not an open team", key)
		}
		choices[i] = v
	}
	owned := map[int64]int{}
	for i, c := range a.Cards {
		owned[c.ID] = i
	}
	places := make([]map[int64]int64, len(groups)) // team -> card -> place
	for t, g := range groups {
		rows, ok := g.([]any)
		if !ok || len(rows) > 5 {
			return wire.Response{}, fmt.Errorf("team %d is not a list of up to 5 cards", t)
		}
		places[t] = map[int64]int64{}
		last := int64(0)
		for _, r := range rows {
			m, ok := r.(map[string]any)
			if !ok || len(m) != 2 {
				return wire.Response{}, fmt.Errorf("team %d has a bad entry", t)
			}
			id, ok1 := number(m, "user_card_id")
			place, ok2 := number(m, "deck_status")
			if _, mine := owned[id]; !ok1 || !ok2 || !mine {
				return wire.Response{}, fmt.Errorf("team %d has a card the player does not own", t)
			}
			if a.InTraining(id) {
				return wire.Response{}, fmt.Errorf("team %d has card %d, which is in training", t, id)
			}
			// Places come in order and never repeat; a card appears once.
			if place <= last || place > 5 || places[t][id] != 0 {
				return wire.Response{}, fmt.Errorf("team %d has repeated or unordered places", t)
			}
			last = place
			places[t][id] = place
		}
	}
	for i := range a.Cards {
		a.Cards[i].Teams = [5]int64{}
		for t := range places {
			a.Cards[i].Teams[t] = places[t][a.Cards[i].ID]
		}
	}
	a.QuestTeam, a.PvPTeam, a.PvPDefenseTeam = choices[0], choices[1], choices[2]
	result := teamChoices(a)
	result["decks"] = groups
	return wire.Response{Code: "s10000", Result: result}, nil
}

// sellCards sells cards for Bits: the card's table price times its level,
// the same number the game shows before selling. Cards in a team or locked
// cannot be sold. Answer: empty status with the new Bits and the cards left.
func sellCards(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	list, ok := req.Params["sell_list"].([]any)
	if !ok || len(list) == 0 {
		return wire.Response{}, errors.New("sell needs a sell_list")
	}
	sold := map[int64]bool{}
	var earned int64
	for _, r := range list {
		m, ok := r.(map[string]any)
		id, ok2 := number(m, "user_card_id")
		if !ok || !ok2 || sold[id] {
			return wire.Response{}, errors.New("sell_list has a bad or repeated entry")
		}
		c, found := findCard(a, id)
		if !found {
			return wire.Response{}, fmt.Errorf("card %d is not owned", id)
		}
		if c.InAnyTeam() || c.Locked || a.InTraining(id) {
			return wire.Response{}, fmt.Errorf("card %d is in a team, training or locked", id)
		}
		st, known := ctx.Cards[c.CardID]
		if !known {
			return wire.Response{}, fmt.Errorf("card %d is not in the game files", c.CardID)
		}
		earned += st.Price * c.Level
		sold[id] = true
	}
	if a.Bits+earned > math.MaxInt32 {
		return wire.Response{}, errors.New("selling would pass the Bits limit")
	}
	kept := a.Cards[:0]
	for _, c := range a.Cards {
		if !sold[c.ID] {
			kept = append(kept, c)
		}
	}
	a.Cards = kept
	a.Bits += earned
	return wire.Response{Code: "", Result: map[string]any{"gold": a.Bits, "cards": cardsJSON(a)}}, nil
}

func findCard(a *save.Account, id int64) (save.Card, bool) {
	for _, c := range a.Cards {
		if c.ID == id {
			return c, true
		}
	}
	return save.Card{}, false
}
