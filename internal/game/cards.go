package game

import (
	"encoding/json"
	"sort"

	"revival/internal/save"
	"revival/internal/wire"
)

func init() {
	Register(Call{Script: "cardAPI", Action: "list", APIID: 16, Handler: cardList})
}

// cardList sends every owned card. The game rebuilds the teams from each
// card's places, so the separate team list stays empty. Answer: empty status.
func cardList(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	result := teamChoices(ctx.Account)
	result["cards"] = cardsJSON(ctx.Account)
	result["decks"] = []any{}
	return wire.Response{Code: "", Result: result}, nil
}

// teamChoices are the teams picked for quests and PvP.
func teamChoices(a *save.Account) map[string]any {
	return map[string]any{
		"use_deck_no":         a.QuestTeam,      // the team used in quests
		"pvp_use_deck_no":     a.PvPTeam,        // the team used to attack in PvP
		"pvp_def_use_deck_no": a.PvPDefenseTeam, // the team that defends in PvP
	}
}

// cardJSON is a card the way the game reads it.
func cardJSON(c save.Card) map[string]any {
	locked := 0
	if c.Locked {
		locked = 1
	}
	m := map[string]any{
		"card_id": c.CardID, "user_card_id": c.ID, "level": c.Level, "exp": c.Exp,
		"hp": c.HP, "attack": c.Attack, "speed": c.Speed, "defense": c.Defense, "support": c.Support,
		"price": c.Price, "level_limit": c.LevelLimit, "exceed_point": c.ExceedPoint, "locked": locked,
	}
	for i, place := range c.Teams {
		m["deck_status"+string(rune('0'+i))] = place
	}
	return m
}

func cardsJSON(a *save.Account) []any {
	out := make([]any, 0, len(a.Cards))
	for _, c := range a.Cards {
		out = append(out, cardJSON(c))
	}
	return out
}

// teamsJSON lists the teams in use, each as its cards in order. Every card
// also carries "deck_status", its place in that team.
func teamsJSON(a *save.Account) []any {
	var teams []any
	last := -1
	all := make([][]map[string]any, 5)
	for team := 0; team < 5; team++ {
		var members []save.Card
		for _, c := range a.Cards {
			if c.Teams[team] > 0 {
				members = append(members, c)
			}
		}
		sort.Slice(members, func(i, j int) bool { return members[i].Teams[team] < members[j].Teams[team] })
		for _, c := range members {
			m := cardJSON(c)
			m["deck_status"] = c.Teams[team]
			all[team] = append(all[team], m)
		}
		if len(members) > 0 {
			last = team
		}
	}
	for team := 0; team <= last; team++ {
		list := make([]any, 0, len(all[team]))
		for _, m := range all[team] {
			list = append(list, m)
		}
		teams = append(teams, list)
	}
	if teams == nil {
		return []any{}
	}
	return teams
}

// number reads a whole number from a decoded JSON object.
func number(m map[string]any, key string) (int64, bool) {
	n, ok := m[key].(json.Number)
	if !ok {
		return 0, false
	}
	v, err := n.Int64()
	return v, err == nil
}
