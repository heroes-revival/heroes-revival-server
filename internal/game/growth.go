package game

import (
	"errors"
	"fmt"
	"math"

	"revival/internal/masters"
	"revival/internal/save"
	"revival/internal/wire"
)

// Card growth: feeding cards to a card (fusion), evolving it into another
// card, and raising its level limit (limit break). The game previews the
// results and the Bits cost; the server applies the same rules.

func init() {
	Register(Call{Script: "cardAPI", Action: "union", APIID: 14, Handler: fuseCards, ChangesSave: true})
	Register(Call{Script: "cardAPI", Action: "evolution_union", APIID: 15, Handler: evolveCard, ChangesSave: true})
	Register(Call{Script: "cardAPI", Action: "exceed_limit_union", APIID: 17, Handler: limitBreak, ChangesSave: true})
	Register(Call{Script: "cardAPI", Action: "exceed_limit_union_preview", APIID: 18, Handler: limitBreakPreview})
}

// Costs in Bits.
const (
	fusionCostPerLevel    = 100 // times the receiver's level, per material
	evolutionCostPerLevel = 200 // times the sum of the base's and materials' levels
	limitBreakLevels      = 5   // levels added to the limit by one limit break
	maxLimitBreaks        = 4
)

func cardIndex(a *save.Account, id int64) int {
	for i, c := range a.Cards {
		if c.ID == id {
			return i
		}
	}
	return -1
}

// levelLimit is a card's current limit. Old saves may hold 0 for the
// tutorial cards; the table limit applies then.
func levelLimit(ctx *Ctx, c save.Card) int64 {
	if c.LevelLimit <= 0 {
		return ctx.Growth.LevelLimit(c.CardID)
	}
	return c.LevelLimit
}

// spendable says whether a card may be used up: not in a team, not locked.
func spendable(a *save.Account, c save.Card) bool {
	return !c.InAnyTeam() && !c.Locked && !a.InTraining(c.ID)
}

// removeCards drops the given card ids.
func removeCards(a *save.Account, ids map[int64]bool) {
	kept := a.Cards[:0]
	for _, c := range a.Cards {
		if !ids[c.ID] {
			kept = append(kept, c)
		}
	}
	a.Cards = kept
}

// fuseCards feeds 1 to 5 cards to another one. Answer (no status): the
// grown card, great_success_flg 0 (never a great success here), Bits and
// all cards. tutorial_fusion_info step 2 marks the fusion lesson done.
func fuseCards(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	if ctx.Growth == nil {
		return wire.Response{}, errors.New("card growth needs the game files")
	}
	a := ctx.Account
	baseID, ok := req.Int("base_user_card_id")
	list, ok2 := req.Params["sacrifice_cards"].([]any)
	if !ok || !ok2 || len(list) == 0 || len(list) > 5 {
		return wire.Response{}, errors.New("union needs base_user_card_id and 1 to 5 sacrifice_cards")
	}
	bi := cardIndex(a, baseID)
	if bi < 0 {
		return wire.Response{}, fmt.Errorf("card %d is not owned", baseID)
	}
	used := map[int64]bool{}
	var mats []masters.FusionMaterial
	for _, r := range list {
		m, ok := r.(map[string]any)
		id, ok2 := number(m, "user_card_id")
		if !ok || !ok2 || used[id] || id == baseID {
			return wire.Response{}, errors.New("sacrifice_cards has a bad, repeated or self entry")
		}
		c, found := findCard(a, id)
		if !found || !spendable(a, c) {
			return wire.Response{}, fmt.Errorf("card %d is not owned, or is in a team, training or locked", id)
		}
		used[id] = true
		mats = append(mats, masters.FusionMaterial{CardID: c.CardID, Level: c.Level})
	}
	base := a.Cards[bi]
	if a.InTraining(base.ID) {
		return wire.Response{}, errors.New("the card is in training")
	}
	limit := levelLimit(ctx, base)
	if base.Level >= limit {
		return wire.Response{}, errors.New("the card is at its level limit")
	}
	cost := fusionCostPerLevel * base.Level * int64(len(mats))
	if a.Bits < cost {
		return wire.Response{}, errors.New("not enough Bits")
	}
	gain, err := ctx.Growth.FusionExp(base.CardID, mats)
	if err != nil {
		return wire.Response{}, err
	}
	exp := min(math.MaxInt32, base.Exp+gain)
	level := max(base.Level, ctx.Growth.LevelForExp(exp, limit))
	add, err := ctx.Growth.StatGain(base.CardID, base.Level, level)
	if err != nil {
		return wire.Response{}, err
	}
	base.Exp, base.Level, base.LevelLimit = exp, level, limit
	base.HP, base.Attack, base.Speed, base.Defense, base.Support =
		base.HP+add[0], base.Attack+add[1], base.Speed+add[2], base.Defense+add[3], base.Support+add[4]
	a.Cards[bi] = base
	removeCards(a, used)
	a.Bits -= cost
	return wire.Response{NoCode: true, Result: map[string]any{
		"base_card": cardJSON(base), "great_success_flg": 0, "gold": a.Bits, "cards": cardsJSON(a),
		"tutorial_fusion_info": map[string]any{"step": 2, "bits": 0},
	}}, nil
}

// materialSlots reads the five sacrifice_cards slots of evolution and limit
// break (user_card_id1..5; 0 or -1 = empty).
func materialSlots(req *wire.Request) ([5]int64, bool) {
	var out [5]int64
	m, ok := req.Params["sacrifice_cards"].(map[string]any)
	if !ok || len(m) != 5 {
		return out, false
	}
	for i := range out {
		v, ok := number(m, fmt.Sprintf("user_card_id%d", i+1))
		if !ok || v < -1 {
			return out, false
		}
		out[i] = v
	}
	return out, true
}

// evolveCard turns a card at its level limit into the recipe's target: it
// keeps its id and starts again at level 1 with the target's numbers.
// Materials and the recipe's item are used up. Answer (no status): the new
// card, all cards, items, teams and Bits.
func evolveCard(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	if ctx.Growth == nil {
		return wire.Response{}, errors.New("card growth needs the game files")
	}
	a := ctx.Account
	if a.Battle != nil {
		return wire.Response{}, errors.New("cards cannot evolve during a battle")
	}
	baseID, ok1 := req.Int("base_user_card_id")
	recipeID, ok2 := req.Int("evolution_id")
	itemID, ok3 := req.Int("item_id")
	wantCount, ok4 := req.Int("item_count")
	slots, ok5 := materialSlots(req)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return wire.Response{}, errors.New("evolution_union is missing a field")
	}
	recipe, ok := ctx.Growth.Evolution(recipeID)
	if !ok {
		return wire.Response{}, fmt.Errorf("evolution %d does not exist", recipeID)
	}
	from, ok1 := ctx.Growth.Facts(int64(recipe.Base))
	to, ok2 := ctx.Growth.Facts(int64(recipe.Target))
	const noEvolveType = 8
	if !ok1 || !ok2 || from.Type == noEvolveType || to.Type == noEvolveType || to.LevelLimit <= 0 {
		return wire.Response{}, fmt.Errorf("evolution %d is not supported", recipeID)
	}
	for _, v := range to.Stats {
		if v <= 0 {
			return wire.Response{}, fmt.Errorf("evolution %d leads to a card without numbers", recipeID)
		}
	}
	if !hasDownload(ctx, fmt.Sprintf("card_%04d.png", to.Image)) {
		return wire.Response{}, fmt.Errorf("the game files have no picture for the evolved card %d", recipe.Target)
	}
	bi := cardIndex(a, baseID)
	if bi < 0 || a.Cards[bi].CardID != int64(recipe.Base) {
		return wire.Response{}, errors.New("the card does not match the recipe")
	}
	base := a.Cards[bi]
	limit := levelLimit(ctx, base)
	if !spendable(a, base) || base.ExceedPoint != 0 || base.Level < limit {
		return wire.Response{}, errors.New("the card must be at its level limit, outside teams, unlocked and without limit breaks")
	}
	used := map[int64]bool{}
	levels := base.Level
	for s, need := range recipe.Slots {
		id := slots[s]
		if !need.Used {
			if id > 0 {
				return wire.Response{}, fmt.Errorf("material slot %d is not used by this recipe", s+1)
			}
			continue
		}
		c, found := findCard(a, id)
		if id <= 0 || id == baseID || used[id] || !found || !spendable(a, c) {
			return wire.Response{}, fmt.Errorf("material slot %d is empty, repeated, not owned, in a team or locked", s+1)
		}
		f, known := ctx.Growth.Facts(c.CardID)
		if !known || c.Level < int64(need.MinLevel) ||
			(need.Species != 0 && f.Key != int64(need.Species)) ||
			(need.Species == 0 && f.Attribute != int64(need.Attribute)) {
			return wire.Response{}, fmt.Errorf("material slot %d does not fit the recipe", s+1)
		}
		used[id] = true
		levels += c.Level
	}
	if itemID != int64(recipe.Item) || wantCount != int64(recipe.ItemCount) {
		return wire.Response{}, errors.New("the item does not match the recipe")
	}
	if recipe.Item >= 0 && (recipe.ItemCount <= 0 || itemCount(a, int64(recipe.Item)) < int64(recipe.ItemCount)) {
		return wire.Response{}, errors.New("not enough of the recipe's item")
	}
	cost := evolutionCostPerLevel * levels
	if a.Bits < cost {
		return wire.Response{}, errors.New("not enough Bits")
	}
	base.CardID, base.Level, base.Exp, base.ExceedPoint, base.LevelLimit = int64(recipe.Target), 1, 0, 0, to.LevelLimit
	base.HP, base.Attack, base.Speed, base.Defense, base.Support = to.Stats[0], to.Stats[1], to.Stats[2], to.Stats[3], to.Stats[4]
	a.Cards[bi] = base
	removeCards(a, used)
	if recipe.Item >= 0 {
		for n := int32(0); n < recipe.ItemCount; n++ {
			takeItem(a, int64(recipe.Item))
		}
	}
	a.Bits -= cost
	return wire.Response{NoCode: true, Result: map[string]any{
		"evolution_card": cardJSON(base), "cards": cardsJSON(a), "item": itemsJSON(a),
		"decks": teamsJSON(a), "gold": a.Bits,
	}}, nil
}

func hasDownload(ctx *Ctx, name string) bool {
	for _, d := range ctx.Downloads {
		if d.Name == name {
			return true
		}
	}
	return false
}

// limitBreakCheck checks a limit break and returns the card as it would be.
func limitBreakCheck(ctx *Ctx, req *wire.Request) (save.Card, int64, error) {
	if ctx.Growth == nil {
		return save.Card{}, 0, errors.New("card growth needs the game files")
	}
	a := ctx.Account
	if a.Battle != nil {
		return save.Card{}, 0, errors.New("no limit break during a battle")
	}
	baseID, ok1 := req.Int("base_user_card_id")
	itemID, ok2 := req.Int("item_id")
	count, ok3 := req.Int("item_count")
	slots, ok4 := materialSlots(req)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return save.Card{}, 0, errors.New("exceed_limit_union is missing a field")
	}
	// Without a recipe item the game sends item_id -1 and item_count 0.
	if itemID != -1 || (count != -1 && count != 0) {
		return save.Card{}, 0, errors.New("limit breaks with items are not supported")
	}
	for _, v := range slots[1:] {
		if v > 0 {
			return save.Card{}, 0, errors.New("a limit break takes exactly one material, in the first slot")
		}
	}
	bi := cardIndex(a, baseID)
	if bi < 0 {
		return save.Card{}, 0, fmt.Errorf("card %d is not owned", baseID)
	}
	base := a.Cards[bi]
	facts, known := ctx.Growth.Facts(base.CardID)
	limit := levelLimit(ctx, base)
	if !known || base.ExceedPoint < 0 || base.ExceedPoint >= maxLimitBreaks || base.ExceedPoint > facts.ExceedPoints || base.Level != limit {
		return save.Card{}, 0, errors.New("the card must be at its level limit with limit breaks left")
	}
	if !ctx.Growth.SimpleLimitBreak(base.CardID, base.ExceedPoint) {
		return save.Card{}, 0, errors.New("this limit break needs more than one identical card, which is not supported yet")
	}
	mat, found := findCard(a, slots[0])
	if slots[0] <= 0 || slots[0] == baseID || !found || mat.CardID != base.CardID || !spendable(a, mat) || base.InAnyTeam() || a.InTraining(base.ID) {
		return save.Card{}, 0, errors.New("the material must be an identical card; neither may be in a team, and the material must be unlocked")
	}
	if a.Bits < limitBreakBits(ctx) {
		return save.Card{}, 0, errors.New("not enough Bits")
	}
	base.ExceedPoint++
	base.LevelLimit = limit + limitBreakLevels
	return base, mat.ID, nil
}

// limitBreakBits is the cost of one limit break (a setting; the original
// cost is not known).
func limitBreakBits(ctx *Ctx) int64 {
	if ctx.Config == nil {
		return 10000
	}
	return int64(ctx.Config.Economy.LimitBreakBits)
}

// limitBreakPreview shows the card after a limit break, changing nothing.
func limitBreakPreview(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	card, _, err := limitBreakCheck(ctx, req)
	if err != nil {
		return wire.Response{}, err
	}
	return wire.Response{NoCode: true, Result: map[string]any{"exceed_limit_card": cardJSON(card)}}, nil
}

// limitBreak uses one identical card to raise the level limit by 5. Level,
// experience and numbers stay. Answer (no status): the card, all cards,
// items and Bits.
func limitBreak(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	card, material, err := limitBreakCheck(ctx, req)
	if err != nil {
		return wire.Response{}, err
	}
	a := ctx.Account
	a.Cards[cardIndex(a, card.ID)] = card
	removeCards(a, map[int64]bool{material: true})
	a.Bits -= limitBreakBits(ctx)
	return wire.Response{NoCode: true, Result: map[string]any{
		"exceed_limit_card": cardJSON(card), "cards": cardsJSON(a), "item": itemsJSON(a), "gold": a.Bits,
	}}, nil
}
