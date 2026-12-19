package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"revival/internal/masters"
	"revival/internal/save"
	"revival/internal/wire"
)

// Battles on the map: starting a battle and ending it (the helpers are in
// friends.go).
//
// The game decides everything that happens inside a battle: which enemies
// appear, their ranks, what they drop. The server checks the reports against
// the game files and keeps the results.

func init() {
	Register(Call{Script: "questAPI", Action: "quest_start", APIID: 39, Handler: questStart, ChangesSave: true, OwnRepeats: true})
	Register(Call{Script: "questAPI", Action: "quest_end", APIID: 40, Handler: questEnd, ChangesSave: true, PerBattle: true})
	Register(Call{Script: "questAPI", Action: "give_up", APIID: 44, Handler: giveUp, ChangesSave: true, PerBattle: true})
}

// helperCardID is the companion's card id, never an id of an owned card.
const helperCardID = 900000001

// battleFriendPoints are the friend points a battle with a helper gives (a
// setting; the game shows the same number from its settings table, and
// twice as much when the helper is a friend).
func battleFriendPoints(ctx *Ctx, friend bool) int64 {
	n := int64(50)
	if ctx.Config != nil {
		n = int64(ctx.Config.Economy.FriendPointsPerBattle)
	}
	if friend {
		n *= 2
	}
	return n
}

// team returns the members of a team (0 to 4) in order.
func team(a *save.Account, n int64) []save.Card {
	if n < 0 || n > 4 {
		return nil
	}
	var members []save.Card
	for _, c := range a.Cards {
		if c.Teams[n] > 0 {
			members = append(members, c)
		}
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Teams[n] < members[j].Teams[n] })
	return members
}

func teamLeader(a *save.Account, n int64) (save.Card, bool) {
	members := team(a, n)
	if len(members) == 0 || members[0].Teams[n] != 1 {
		return save.Card{}, false
	}
	return members[0], true
}

// questStart opens a battle. The game sends the area, the team and the
// enemies it picked. Answer: "s90001" with the team and the helper's leader.
//
// The game may send the same start again after a lost connection; that is
// recognized from the open battle and costs no extra energy.
func questStart(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	if ctx.Battles == nil {
		return wire.Response{}, errors.New("battles need the game files")
	}
	a := ctx.Account
	quest, ok1 := req.Int("quest_id")
	area, ok2 := req.Int("quest_area_id")
	teamNo, ok3 := req.Int("use_deck_no")
	enemies, ok4 := intList(req.Params["enemy"])
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return wire.Response{}, errors.New("quest_start is missing quest_id, quest_area_id, use_deck_no or enemy")
	}
	if teamNo < 0 || teamNo >= a.OpenTeams() {
		return wire.Response{}, fmt.Errorf("team %d is not open", teamNo)
	}
	flags, ok := autoFlags(req)
	if !ok {
		return wire.Response{}, errors.New("quest_start has invalid auto battle flags")
	}
	if flags != (save.AutoFlags{}) && (!ctx.Battles.AutoBattle(int32(quest)) || !a.HasCleared(area)) {
		return wire.Response{}, errors.New("auto battle is only for cleared areas of quests that allow it")
	}
	if _, ok := teamLeader(a, teamNo); !ok {
		return wire.Response{}, fmt.Errorf("team %d has no leader", teamNo)
	}
	resend := a.Battle != nil && a.Battle.Area == area && a.Battle.Team == teamNo && a.Battle.Auto == flags && sameList(a.Battle.Enemies, enemies)
	if !resend {
		info, rules, err := areaRules(ctx, quest, area)
		if err != nil {
			return wire.Response{}, err
		}
		if ctx.Battles.IsDaily(info.ID) && ctx.Config != nil && !ctx.Config.DailyIsland.Open {
			return wire.Response{}, fmt.Errorf("area %d is on the Daily island, which is closed in the settings", area)
		}
		won := func(id int32) bool { return cleared(ctx, a, int64(id)) }
		if ctx.Events != nil && ctx.Events.Has(info.ID) {
			if !ctx.Events.AreaOpen(info.ID, ctx.Clock.Now()) {
				return wire.Response{}, fmt.Errorf("event area %d is outside its event's dates", area)
			}
			if !ctx.Events.Unlocked(info.ID, won) {
				return wire.Response{}, fmt.Errorf("event area %d needs an earlier stage won first", area)
			}
		} else if !ctx.Battles.Unlocked(info.ID, won) {
			return wire.Response{}, fmt.Errorf("area %d is still locked", area)
		}
		if !rules.ValidLineup(int32s(enemies)) {
			return wire.Response{}, fmt.Errorf("these enemies cannot appear in area %d", area)
		}
		if err := spendEnergy(ctx, a, int64(info.Energy)); err != nil {
			return wire.Response{}, err
		}
		helper, friend, err := pickHelper(ctx, a, req)
		if err != nil {
			return wire.Response{}, err
		}
		// Starting a new battle drops any unfinished one, with no reward.
		a.BattlesStarted++
		a.Battle = &save.Battle{Quest: quest, Area: area, Team: teamNo, Enemies: enemies, Auto: flags, Started: ctx.Clock.Now().UTC(),
			Helper: &helper, Friend: friend}
	}
	helper := a.Battle.Helper
	if helper == nil { // a battle saved before helpers were kept
		c, err := companion(ctx)
		if err != nil {
			return wire.Response{}, err
		}
		helper = &c
	}
	energy, toFull := energyNow(ctx, a)
	decks := []any{}
	for _, c := range team(a, teamNo) {
		m := cardJSON(c)
		m["deck_status"] = c.Teams[teamNo]
		decks = append(decks, m)
	}
	return wire.Response{Code: "s90001", Result: map[string]any{
		"decks": decks, "friend_card": friendCardJSON(*helper, 0),
		"action_point": energy, "time_to_max_action_point": toFull,
		"continue_price": 0, "speed2x_pack_nb": 0,
		"vendor": map[string]any{"bonus_drop_rate": 0, "today_drop_rest": 0},
	}}, nil
}

// questEnd closes a won battle: experience, Bits, drops and the area clear.
// Answer: "s90002" with the new totals.
//
// A first clear reward is kept right away but, as the game does not show it
// on the results screen, it appears with the next login.
func questEnd(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	if ctx.Battles == nil {
		return wire.Response{}, errors.New("battles need the game files")
	}
	a := ctx.Account
	b := a.Battle
	if b == nil {
		return wire.Response{}, errors.New("quest_end without a battle in progress")
	}
	quest, _ := req.Int("quest_id")
	area, _ := req.Int("quest_area_id")
	enemies, ok := intList(req.Params["enemy"])
	if quest != b.Quest || area != b.Area || !ok || !sameList(enemies, b.Enemies) {
		return wire.Response{}, errors.New("quest_end does not match the battle in progress")
	}
	if teamNo, ok := req.Int("use_deck_no"); ok && teamNo != b.Team {
		return wire.Response{}, errors.New("quest_end team differs from the battle in progress")
	}
	if id, ok := req.Int("friend_user_id"); ok && b.Helper != nil && id != b.Helper.ID {
		return wire.Response{}, errors.New("quest_end helper differs from the battle in progress")
	}
	if flags, ok := autoFlags(req); !ok || flags != b.Auto {
		return wire.Response{}, errors.New("quest_end auto battle flags differ from the battle in progress")
	}
	// The game asks about its fusion lesson (0 or 1) only in one early area;
	// anything else is not a value it sends.
	if step, ok := req.Int("check_tutorial_fusion_step"); ok && step != 0 && step != 1 {
		return wire.Response{}, errors.New("quest_end has an unexpected check_tutorial_fusion_step")
	}
	exp, ok1 := req.Int("exp")
	gold, ok2 := req.Int("gold")
	cards, ok3 := intList(req.Params["card"])
	items, ok4 := itemLines(req.Params["item"])
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return wire.Response{}, errors.New("quest_end has a malformed exp, gold, card or item")
	}
	_, rules, err := areaRules(ctx, quest, area)
	if err != nil {
		return wire.Response{}, err
	}
	if err := rules.Check(int32s(enemies), masters.Result{Exp: exp, Bits: gold, Cards: int32s(cards), Items: int32s(items)}); err != nil {
		return wire.Response{}, err
	}

	// The multipliers apply to the checked amounts only.
	exp = scale(exp, ctx.Config.Rewards.ExpMultiplier)
	gold = scale(gold, ctx.Config.Rewards.BitsMultiplier)
	level, ok := ctx.Battles.LevelFor(a.Exp + exp)
	if !ok || a.Bits+gold > math.MaxInt32 {
		return wire.Response{}, errors.New("experience or Bits past the game's limits")
	}
	newCards := []any{}
	for _, id := range cards {
		c, err := newCard(ctx, a, id)
		if err != nil {
			return wire.Response{}, err
		}
		newCards = append(newCards, cardJSON(c))
	}
	for _, id := range items {
		a.AddItems(id, 1)
	}
	a.Exp += exp
	if level != a.Level {
		a.Level = level
		refillEnergy(a)
	}
	a.Bits += gold
	a.FriendPoints = min(math.MaxInt32, a.FriendPoints+battleFriendPoints(ctx, b.Friend))
	if b.Helper != nil {
		a.Social.LastHelper = b.Helper
	}
	shownBits, shownPoints, shownItems := a.Bits, a.FriendPoints, itemsJSON(a)
	countWinForMissions(ctx, a, quest, area)
	if ctx.Battles.IsDaily(int32(area)) {
		if !a.HasCleared(area) {
			a.Cleared = append(a.Cleared, save.Clear{Quest: quest, Area: area})
		}
		if err := giveIslandReward(ctx, a, area); err != nil {
			return wire.Response{}, err
		}
	} else if !a.HasCleared(area) {
		a.Cleared = append(a.Cleared, save.Clear{Quest: quest, Area: area})
		if err := giveFirstClear(ctx, a, area); err != nil {
			return wire.Response{}, err
		}
	}
	a.Battle = nil

	energy, toFull := energyNow(ctx, a)
	return wire.Response{Code: "s90002", Result: map[string]any{
		"quest": clearedJSON(a), "emergency": []any{}, "cards": newCards, "item": shownItems,
		"quest_reward": []any{}, "event_scenario_reward": []any{}, "vendor": []any{}, "ranking": []any{}, "get_orbe": []any{},
		"level": a.Level, "exp": a.Exp, "gold": shownBits, "friend_point": shownPoints,
		"action_point": energy, "action_point_recover_time": energyInterval(ctx), "time_to_max_action_point": toFull,
		"card_book": albumString(ctx, a), "experience": map[string]any{"from_battle": exp, "bonus": 0},
		// The game forgets its fusion lesson progress every time it starts.
		// Step 2 means "done", which shows the Training Zone and Gear Spin
		// buttons without making the player fuse cards first.
		"tutorial_fusion_info": map[string]any{"step": 2},
	}}, nil
}

// giveUpContexts are the ways a battle can end without a win: quitting from
// the pause menu, or losing (two screens).
var giveUpContexts = map[string]bool{"opt_give_up": true, "game_over_reminder": true, "game_over_popup": true}

// giveUp closes a battle that was quit or lost. Nothing is earned and the
// energy is not given back. The game reports the enemies met so far and the
// cards it had seen dropping; both must fit the battle. Answer: "s90006"
// with the unchanged totals.
func giveUp(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	if ctx.Battles == nil {
		return wire.Response{}, errors.New("battles need the game files")
	}
	a := ctx.Account
	b := a.Battle
	if b == nil {
		return wire.Response{}, errors.New("give_up without a battle in progress")
	}
	quest, _ := req.Int("quest_id")
	area, _ := req.Int("quest_area_id")
	met, ok1 := intList(req.Params["enemy"])
	if req.Params["enemy"] == nil {
		met, ok1 = nil, true // quitting before any enemy appeared
	}
	lost, ok2 := intList(req.Params["card"])
	context, _ := req.String("give_up_context")
	if quest != b.Quest || area != b.Area || !ok1 || !ok2 || !giveUpContexts[context] {
		return wire.Response{}, errors.New("give_up does not match the battle in progress")
	}
	left := map[int64]int{}
	for _, e := range b.Enemies {
		left[e]++
	}
	droppable := map[int64]int{}
	for _, e := range met {
		if left[e] == 0 {
			return wire.Response{}, errors.New("give_up reports an enemy that was not in this battle")
		}
		left[e]--
		if card, ok := ctx.Battles.CanDropCard(int32(e)); ok {
			droppable[int64(card)]++
		}
	}
	for _, c := range lost {
		if droppable[c] == 0 {
			return wire.Response{}, errors.New("give_up reports a card these enemies cannot drop")
		}
		droppable[c]--
	}
	a.Battle = nil
	energy, toFull := energyNow(ctx, a)
	return wire.Response{Code: "s90006", Result: map[string]any{
		"gold": a.Bits, "coin": a.Coins, "friend_point": a.FriendPoints,
		"action_point": energy, "action_point_recover_time": energyInterval(ctx), "time_to_max_action_point": toFull,
		// The game updates one item from this count: the continue item.
		"item_count": itemCount(a, continueItem),
	}}, nil
}

// continueItem is the item whose stock the give up answer carries.
const continueItem = 33

func itemCount(a *save.Account, id int64) int64 {
	for _, it := range a.Items {
		if it.ID == id {
			return it.Count
		}
	}
	return 0
}

// giveFirstClear hands over an area's first clear rewards.
func giveFirstClear(ctx *Ctx, a *save.Account, area int64) error {
	for _, r := range ctx.Battles.FirstClear(int32(area)) {
		if err := giveReward(ctx, a, int64(r.Type), int64(r.ObjectID), int64(r.Count)); err != nil {
			return fmt.Errorf("area %d first clear: %w", area, err)
		}
	}
	return nil
}

// giveIslandReward hands over a Daily island battle's rewards once a week
// (weeks start on Monday in the settings' time zone).
func giveIslandReward(ctx *Ctx, a *save.Account, area int64) error {
	year, week := today(ctx).ISOWeek()
	now := fmt.Sprintf("%04d-W%02d", year, week)
	if a.IslandWeek != now {
		a.IslandWeek, a.IslandRewards = now, nil
	}
	if slices.Contains(a.IslandRewards, area) {
		return nil
	}
	a.IslandRewards = append(a.IslandRewards, area)
	return giveFirstClear(ctx, a, area)
}

// giveReward credits one reward by the game's type numbers: 1 card, 2 item,
// 3 Bits, 4 friend points, 7 premium currency.
func giveReward(ctx *Ctx, a *save.Account, typ, object, n int64) error {
	switch typ {
	case 1:
		for i := int64(0); i < n; i++ {
			if _, err := newCard(ctx, a, object); err != nil {
				return err
			}
		}
	case 2:
		a.AddItems(object, n)
	case 3:
		a.Bits = min(math.MaxInt32, a.Bits+n)
	case 4:
		a.FriendPoints = min(math.MaxInt32, a.FriendPoints+n)
	case 7:
		a.Coins = min(math.MaxInt32, a.Coins+n)
	default:
		return fmt.Errorf("unknown reward type %d", typ)
	}
	return nil
}

// newCard adds a level 1 copy of a card.
func newCard(ctx *Ctx, a *save.Account, cardID int64) (save.Card, error) {
	s, ok := ctx.Cards[cardID]
	if !ok {
		return save.Card{}, fmt.Errorf("card %d is not in the game files", cardID)
	}
	return a.AddCard(save.Card{CardID: cardID, Level: 1, HP: s.HP, Attack: s.Attack, Speed: s.Speed,
		Defense: s.Defense, Support: s.Support, LevelLimit: s.LevelLimit}), nil
}

// cleared says whether an area counts as won. The first story area is the
// tutorial battle, which the game plays without the server.
func cleared(ctx *Ctx, a *save.Account, area int64) bool {
	if area == int64(ctx.Battles.FirstStoryArea()) && len(a.Cards) > 0 {
		return true
	}
	return a.HasCleared(area)
}

func areaRules(ctx *Ctx, quest, area int64) (masters.Area, *masters.Rules, error) {
	info, ok := ctx.Battles.Area(int32(area))
	if !ok || int64(info.QuestID) != quest {
		return masters.Area{}, nil, fmt.Errorf("quest %d has no area %d", quest, area)
	}
	rules, err := ctx.Battles.Rules(info.ID)
	return info, rules, err
}

func clearedJSON(a *save.Account) []any {
	out := []any{}
	for _, c := range a.Cleared {
		out = append(out, map[string]any{"quest_id": c.Quest, "quest_area_id": c.Area, "step": 2})
	}
	return out
}

func itemsJSON(a *save.Account) []any {
	out := []any{}
	for _, it := range a.Items {
		out = append(out, map[string]any{"item_id": it.ID, "count": it.Count})
	}
	return out
}

// auto says whether the call asks for auto battle.
// autoFlags reads the auto battle switches: each 0 or 1, and never used
// without being offered.
func autoFlags(req *wire.Request) (save.AutoFlags, bool) {
	f := save.AutoFlags{}
	f.Available, _ = req.Int("autobattle_available")
	f.Used, _ = req.Int("autobattle_used")
	ok := (f.Available == 0 || f.Available == 1) && (f.Used == 0 || f.Used == 1) && f.Used <= f.Available
	return f, ok
}

func scale(v int64, by float64) int64 {
	if by <= 0 {
		return v
	}
	return int64(math.Floor(float64(v) * by))
}

// intList reads a JSON list of whole numbers.
func intList(v any) ([]int64, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]int64, 0, len(list))
	for _, x := range list {
		n, ok := x.(json.Number)
		if !ok {
			return nil, false
		}
		i, err := n.Int64()
		if err != nil || i < math.MinInt32 || i > math.MaxInt32 {
			return nil, false
		}
		out = append(out, i)
	}
	return out, true
}

// itemLines reads the optional dropped items: [{"item_id": 8, "count": 1}].
func itemLines(v any) ([]int64, bool) {
	if v == nil {
		return nil, true
	}
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	var out []int64
	for _, x := range list {
		m, ok := x.(map[string]any)
		if !ok || len(m) != 2 {
			return nil, false
		}
		id, ok1 := number(m, "item_id")
		count, ok2 := number(m, "count")
		if !ok1 || !ok2 || count != 1 {
			return nil, false
		}
		out = append(out, id)
	}
	return out, true
}

func sameList(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func int32s(v []int64) []int32 {
	out := make([]int32, len(v))
	for i, x := range v {
		out[i] = int32(x)
	}
	return out
}
