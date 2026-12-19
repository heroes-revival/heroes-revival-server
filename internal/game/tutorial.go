package game

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"revival/internal/save"
	"revival/internal/wire"
)

// The first calls of a new game: picking a name and moving through the
// tutorial. They are small, which makes them a good model for new handlers.

func init() {
	Register(Call{Script: "registAPI", Action: "regist_name", APIID: 33, Handler: registName, ChangesSave: true})
	Register(Call{Script: "registAPI", Action: "tutorial_step", APIID: 35, Handler: tutorialStep, ChangesSave: true})
	Register(Call{Script: "registAPI", Action: "tutorial_complete", APIID: 34, Handler: tutorialComplete, ChangesSave: true})
	Register(Call{Script: "gashaAPI", Action: "buy", APIID: 25, Handler: gashaBuy, ChangesSave: true, NewEachTime: true})
	Register(Call{Script: "pingAPI", Action: "ping", APIID: -1, Handler: ping})
}

// MaxNameLength is the longest name accepted, in characters.
const MaxNameLength = 12

// registName stores the name the player typed. Answer: "s110000", no fields.
func registName(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	name, ok := req.String("name")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return wire.Response{}, errors.New("regist_name without a name")
	}
	if utf8.RuneCountInString(name) > MaxNameLength {
		name = string([]rune(name)[:MaxNameLength])
	}
	ctx.Account.Name = name
	return wire.Response{Code: "s110000"}, nil
}

// tutorialStep records how far the tutorial went. The game accepts an empty
// status here. Steps only move forward: an older step never undoes progress.
func tutorialStep(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	step, ok := req.Int("tutorial_step")
	if !ok || step < 0 {
		return wire.Response{}, errors.New("tutorial_step without a valid step")
	}
	if step > ctx.Account.TutorialStep {
		ctx.Account.TutorialStep = step
	}
	return wire.Response{Code: ""}, nil
}

// ping is the game's keep-alive. It needs no answer fields.
func ping(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	return wire.Response{Code: ""}, nil
}

// tutorialComplete arrives after the guided battle with the first team the
// game built: five cards, each with its place in the team. They become the
// player's first owned cards. Answer: an empty status.
func tutorialComplete(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if len(a.Cards) > 0 {
		return wire.Response{Code: ""}, nil // the first team was already given
	}
	list, ok := req.Params["decks"].([]any)
	if !ok || len(list) == 0 || len(list) > 5 {
		return wire.Response{}, errors.New("tutorial_complete without a team of 1 to 5 cards")
	}
	var cards []save.Card
	used := map[int64]bool{}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return wire.Response{}, errors.New("tutorial_complete: a team entry is not an object")
		}
		id, ok1 := number(m, "card_id")
		place, ok2 := number(m, "deck_status")
		if !ok1 || !ok2 || id <= 0 || place < 1 || place > 5 || used[place] {
			return wire.Response{}, fmt.Errorf("tutorial_complete: bad card entry %v", m)
		}
		used[place] = true
		c := save.Card{CardID: id, Level: 1}
		if st, known := ctx.Cards[id]; known {
			// The game sends level_limit 0 for these cards; the card table
			// has the real numbers (a 0 limit keeps the card from leveling).
			c.HP, c.Attack, c.Speed, c.Defense, c.Support, c.LevelLimit = st.HP, st.Attack, st.Speed, st.Defense, st.Support, st.LevelLimit
		} else {
			for key, field := range map[string]*int64{"hp": &c.HP, "attack": &c.Attack, "speed": &c.Speed,
				"defense": &c.Defense, "support": &c.Support, "level_limit": &c.LevelLimit} {
				if v, ok := number(m, key); ok && v >= 0 {
					*field = v
				}
			}
		}
		c.Teams[0] = place
		cards = append(cards, c)
	}
	for _, c := range cards {
		a.AddCard(c)
	}
	return wire.Response{Code: ""}, nil
}

// The tutorial ends with a free egg. "4" is the egg the game asks for at that
// point; the card inside is the one this project chose for it.
const (
	tutorialGasha    = "4"
	tutorialGiftCard = 88
)

// gashaBuy opens an egg. Only the tutorial's free egg exists so far; the shop
// arrives with the economy.
func gashaBuy(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	id, _ := req.String("gasha_id")
	if id != tutorialGasha {
		return buyEgg(ctx, req, id)
	}
	var gift save.Card
	if a.GiftTaken {
		// Asked again (as after a crash): the same answer, no second gift.
		found := false
		for _, c := range a.Cards {
			if c.CardID == tutorialGiftCard && !found {
				gift, found = c, true
			}
		}
		if !found {
			return wire.Response{}, errors.New("the tutorial egg was already opened")
		}
	} else {
		stats, ok := ctx.Cards[tutorialGiftCard]
		if !ok {
			return wire.Response{}, errors.New("the gift card is missing from the game files")
		}
		gift = a.AddCard(save.Card{CardID: tutorialGiftCard, Level: 1, HP: stats.HP, Attack: stats.Attack,
			Speed: stats.Speed, Defense: stats.Defense, Support: stats.Support, LevelLimit: stats.LevelLimit})
		a.GiftTaken = true
	}
	return wire.Response{Code: "s50000", Result: map[string]any{
		"new_cards":          []any{cardJSON(gift)},
		"cards":              cardsJSON(a),
		"user_item":          []any{},
		"get_medal":          []any{},
		"gasha_extra_reward": []any{},
		"coin":               a.Coins,
		"gasha_point":        0,
		"is_100gasha":        0,
	}}, nil
}
