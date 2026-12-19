package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"revival/internal/bundle"
	"revival/internal/config"
	"revival/internal/masters"
	"revival/internal/save"
	"revival/internal/wire"
)

// The endless tower: tiers of four battles. The game counts battles from 0
// (battle 4 is the first of tier 2). Each tier's enemy is one card, with its
// numbers raised a little more every tier.

func init() {
	Register(Call{Script: "towerBattleShowAPI", Action: "towerBattleShowAPI", APIID: 93, Handler: towerShow})
	// Starting the same battle twice resumes it, so the handler recognizes a
	// resent start itself.
	Register(Call{Script: "towerBattleStartAPI", Action: "towerBattleStartAPI", APIID: 91, Handler: towerStart, ChangesSave: true, OwnRepeats: true})
	Register(Call{Script: "towerBattleContinueAPI", Action: "towerBattleContinueAPI", APIID: 92, Handler: towerWin, ChangesSave: true, PerBattle: true})
	Register(Call{Script: "towerBattleLoseAPI", Action: "towerBattleLoseAPI", APIID: 94, Handler: towerGiveUp, ChangesSave: true, PerBattle: true})
}

// The tower's fixed numbers: its quest and the area that holds its text,
// rounds per battle (3 to 6), and the season window.
const (
	TowerQuest       = 21001
	towerCaptionArea = 21002
	towerOpens       = "2020-01-01 00:00:00"
	towerEnd         = "2037-12-31 00:00:00"
)

var towerRounds = [4]int64{3, 4, 5, 6}

// towerEnemy is the enemy id of a tier (the first tier's is 2, as the game's
// own tutorial arrow expects; the others 100 + tier).
func towerEnemy(tier int64) int64 {
	if tier == 1 {
		return 2
	}
	return 100 + tier
}

func towerOpen(ctx *Ctx, a *save.Account) bool {
	return ctx.Config != nil && ctx.Config.Tower.Open && a.Level >= ctx.Config.Tower.MinimumLevel
}

// towerLimits are the highest tier and battle the player may start: the tier
// after the last one finished, from its first battle, or any battle reached.
func towerLimits(ctx *Ctx, a *save.Account) (tier, battle int64) {
	if !towerOpen(ctx, a) {
		return 0, -1
	}
	tiers, t := ctx.Config.Tower.Tiers, a.Tower
	if t.ClearedTier == 0 {
		return 1, min(t.MaxBattle, 3)
	}
	top := min(t.ClearedTier+1, tiers)
	return top, min(tiers*4-1, max(4*(top-1), t.MaxBattle))
}

func towerMatrix(battle int64) [][]int64 {
	rounds := make([][]int64, towerRounds[battle%4])
	for i := range rounds {
		rounds[i] = []int64{towerEnemy(1 + battle/4)}
	}
	return rounds
}

func towerPrize(cfg config.Tower, tier int64) (bits, coins int64) {
	for _, p := range cfg.PrizeOverrides {
		if p.Tier == tier {
			return p.Bits, p.Coins
		}
	}
	return cfg.PrizeBits, cfg.PrizeCoins
}

func towerGifts(cfg config.Tower, tier int64) []any {
	bits, coins := towerPrize(cfg, tier)
	gifts := []any{map[string]any{"id": 1, "oid": 3, "type": 3, "count": bits}}
	if coins > 0 {
		gifts = append(gifts, map[string]any{"id": 2, "oid": 3, "type": 7, "count": coins})
	}
	return gifts
}

// wantedFields fill the tower's "wanted" panel; the game's tutorial points
// at its first button.
func wantedFields(ctx *Ctx) map[string]any {
	return map[string]any{"wanted": []any{map[string]any{"card_id": ctx.Config.Tower.Enemies[0], "status": 1}}, "wanted_expire": towerEnd}
}

// towerShow is the tower menu: how far the player may go. Answer "S20001".
func towerShow(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	tier, battle := towerLimits(ctx, a)
	result := map[string]any{"last_tier": tier, "last_battle": battle, "leaderboard_count": 0, "tower_prize_count": 0,
		"friends": []any{}, "wanted": []any{}, "wanted_expire": towerOpens, "cleared_sec_left": 0, "wanted_reward": []any{}}
	if towerOpen(ctx, a) {
		for k, v := range wantedFields(ctx) {
			result[k] = v
		}
	}
	return wire.Response{Code: "S20001", Result: result}, nil
}

func towerParams(ctx *Ctx, req *wire.Request) (tier, battle, teamNo int64, err error) {
	quest, ok1 := req.Int("quest_id")
	tier, ok2 := req.Int("tier")
	battle, ok3 := req.Int("battle")
	teamNo, ok4 := req.Int("use_deck_no")
	if !ok1 || !ok2 || !ok3 || !ok4 || quest != TowerQuest || battle < 0 || tier != 1+battle/4 || tier > ctx.Config.Tower.Tiers {
		return 0, 0, 0, errors.New("the tower call has a bad quest, tier or battle")
	}
	return tier, battle, teamNo, nil
}

func towerDecks(a *save.Account, teamNo int64) ([]any, []int64) {
	decks, ids := []any{}, []int64{}
	for _, c := range team(a, teamNo) {
		m := cardJSON(c)
		m["deck_status"] = c.Teams[teamNo]
		decks = append(decks, m)
		ids = append(ids, c.ID)
	}
	return decks, ids
}

// towerStart opens a tower battle (or resumes the same one). A tier is
// entered from its first battle; later battles open from the win before.
// Answer "S20001" with the team and each round's enemies.
func towerStart(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if !towerOpen(ctx, a) {
		return wire.Response{}, errors.New("the tower is not open for this player")
	}
	_, battle, teamNo, err := towerParams(ctx, req)
	if err != nil {
		return wire.Response{}, err
	}
	if _, top := towerLimits(ctx, a); battle > top || teamNo != a.QuestTeam {
		return wire.Response{}, fmt.Errorf("tower battle %d with team %d cannot start", battle, teamNo)
	}
	decks, ids := towerDecks(a, teamNo)
	if len(ids) == 0 {
		return wire.Response{}, errors.New("the team is empty")
	}
	b := a.Tower.Battle
	if b == nil || b.Number != battle || b.Team != teamNo || !slices.Equal(b.Cards, ids) {
		if battle%4 != 0 {
			return wire.Response{}, errors.New("a tier is entered from its first battle")
		}
		a.BattlesStarted++
		b = &save.TowerBattle{Number: battle, Team: teamNo, Cards: ids, Rounds: towerMatrix(battle)}
		a.Tower.Battle = b
	}
	energy, toFull := energyNow(ctx, a)
	return wire.Response{Code: "S20001", Result: map[string]any{
		"decks": decks, "round_enemies": b.Rounds, "speed2x_pack_nb": 0,
		"action_point": energy, "time_to_max_action_point": toFull,
		"continue_price": 0, "vendor": map[string]any{"bonus_drop_rate": 0, "today_drop_rest": 0},
	}}, nil
}

// towerRewardLimits are the most experience and Bits a tower battle can
// give, as the game computes them: per enemy, 25 per battle number (the
// last round counts two battles more), at most 5000.
func towerRewardLimits(b *save.TowerBattle) int64 {
	var total int64
	for i, round := range b.Rounds {
		n := b.Number
		if i == len(b.Rounds)-1 {
			n += 2
		}
		total += int64(len(round)) * min(5000, 25*n)
	}
	return total
}

// towerWin settles a won tower battle and opens the next one (the tier's
// next battle, or the next tier's first): continuing goes straight into
// it. After the last tier nothing opens. The first win of a tier pays its
// prize. Answer "S20001": the account, the prize (tier_gift), the new
// limits and the next battle's enemies.
func towerWin(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if !towerOpen(ctx, a) {
		return wire.Response{}, errors.New("the tower is not open for this player")
	}
	tier, battle, teamNo, err := towerParams(ctx, req)
	if err != nil {
		return wire.Response{}, err
	}
	b := a.Tower.Battle
	enemies, ok1 := intList(req.Params["enemy"])
	bosses, ok2 := intList(req.Params["bosses"])
	exp, ok3 := req.Int("exp")
	gold, ok4 := req.Int("gold")
	if b == nil || b.Number != battle || b.Team != teamNo || !ok1 || !ok2 || !ok3 || !ok4 {
		return wire.Response{}, errors.New("this tower win does not match the battle in progress")
	}
	var flat []int64
	for _, r := range b.Rounds[:len(b.Rounds)-1] {
		flat = append(flat, r...)
	}
	if !sameList(enemies, flat) || !sameList(bosses, b.Rounds[len(b.Rounds)-1]) {
		return wire.Response{}, errors.New("this tower win reports other enemies")
	}
	if limit := towerRewardLimits(b); exp < 0 || gold < 0 || exp > limit || gold > limit {
		return wire.Response{}, fmt.Errorf("a tower battle gives at most %d experience and Bits", limit)
	}
	cfg := ctx.Config.Tower
	t := &a.Tower
	var next [][]int64
	if battle%4 == 3 {
		t.ClearedTier = max(t.ClearedTier, tier)
	}
	if battle%4 == 3 && tier >= cfg.Tiers {
		t.MaxBattle = max(t.MaxBattle, battle)
		t.Battle = nil
	} else {
		next = towerMatrix(battle + 1)
		t.MaxBattle = max(t.MaxBattle, battle+1)
		t.Battle = &save.TowerBattle{Number: battle + 1, Team: b.Team, Cards: b.Cards, Rounds: next}
	}
	gifts := []any{}
	var prizeBits, prizeCoins int64
	if battle%4 == 0 && t.PaidTier < tier {
		prizeBits, prizeCoins = towerPrize(cfg, tier)
		gifts = towerGifts(cfg, tier)
		t.PaidTier = tier
	}
	exp = scale(exp, ctx.Config.Rewards.ExpMultiplier)
	gold = scale(gold, ctx.Config.Rewards.BitsMultiplier)
	level, ok := ctx.Battles.LevelFor(a.Exp + exp)
	if !ok || a.Bits+gold+prizeBits > math.MaxInt32 || a.Coins+prizeCoins > math.MaxInt32 {
		return wire.Response{}, errors.New("experience, Bits or premium currency past the game's limits")
	}
	a.Exp += exp
	if level != a.Level {
		a.Level = level
		refillEnergy(a)
	}
	a.Bits += gold + prizeBits
	a.Coins += prizeCoins
	countTeamWin(ctx, a, b.Cards)
	account, err := login(ctx, req)
	if err != nil {
		return wire.Response{}, err
	}
	top, last := towerLimits(ctx, a)
	if next == nil {
		next = [][]int64{}
	}
	result := map[string]any{"result": account.Result, "tier_gift": gifts, "max_tier": top, "max_battle": last,
		"round_enemies": next, "experience": map[string]any{"from_battle": exp, "bonus": 0},
		"wanted_reward": []any{}, "cleared_sec_left": 0}
	for k, v := range wantedFields(ctx) {
		result[k] = v
	}
	return wire.Response{Code: "S20001", Result: result}, nil
}

var towerGiveUpContexts = map[string]bool{"lose": true, "opt_give_up": true, "opt_give_up_continue": true}

// towerGiveUp closes the tower battle in progress (lost, quit, or leaving
// after a win). Without one open it changes nothing: after the last tier, or
// after a crash, the game may give up a battle only it knows about.
// Answer "S20001" with the account.
func towerGiveUp(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	if c, _ := req.Params["give_up_context"].(string); !towerGiveUpContexts[c] {
		return wire.Response{}, errors.New("the tower give up has an unknown give_up_context")
	}
	ctx.Account.Tower.Battle = nil
	account, err := login(ctx, req)
	if err != nil {
		return wire.Response{}, err
	}
	return wire.Response{Code: "S20001", Result: map[string]any{"result": account.Result}}, nil
}

// TowerData is what the tower adds to the data bundle.
type TowerData struct {
	Extras   bundle.QuestExtras
	Tables   map[string][]byte
	Settings map[string]string
}

// BuildTower prepares the tower's quest, tables and settings rows from the
// settings and the card table.
func BuildTower(cfg config.Tower, cards map[int64]masters.CardStats) (TowerData, error) {
	var d TowerData
	quest := func(id int32, start, end string) bundle.Row {
		return bundle.Row{{Key: "id", Value: id}, {Key: "type", Value: 20}, {Key: "background_image_id", Value: 1},
			{Key: "event_skit_id", Value: 0}, {Key: "event_skit_count", Value: 0}, {Key: "banner_id", Value: 0},
			{Key: "ranking_id", Value: -1}, {Key: "pattern_id", Value: 0}, {Key: "manage_id", Value: towerCaptionArea},
			{Key: "max_energy", Value: 0}, {Key: "world_map_page", Value: 0}, {Key: "name", Value: cfg.Name},
			{Key: "start_date", Value: start}, {Key: "end_date", Value: end}, {Key: "min_level", Value: cfg.MinimumLevel},
			{Key: "has_leagues", Value: 0}, {Key: "autobattle_mode", Value: 0}}
	}
	// The second row keeps the game alive at start-up after CONTINUE was
	// pressed on the last tier's end: the game then looks up quest -1. Its
	// window is in the future, so it appears in no list.
	d.Extras.Quests = []bundle.Row{quest(TowerQuest, towerOpens, towerEnd), quest(-1, "2037-12-29 00:00:00", "2037-12-30 00:00:00")}
	d.Extras.Areas = []bundle.Row{{{Key: "id", Value: towerCaptionArea}, {Key: "quest_id", Value: TowerQuest},
		{Key: "background_image_id", Value: 1}, {Key: "round", Value: 0}, {Key: "use_ap", Value: 0}, {Key: "scenario_id", Value: 0},
		{Key: "pop_up_table_flag", Value: 0}, {Key: "manage_id", Value: towerCaptionArea}, {Key: "scenario_flg", Value: 0},
		{Key: "before_quest_area_id", Value: 0}, {Key: "end_production_flag", Value: 0}, {Key: "max_items", Value: 0},
		{Key: "max_digimon", Value: 0}, {Key: "max_drops", Value: 0}, {Key: "name", Value: cfg.Name},
		{Key: "caption", Value: cfg.Caption}, {Key: "scenario_name", Value: ""}}}
	var enemies, tiers, rewards []bundle.Row
	for tier := int64(1); tier <= cfg.Tiers; tier++ {
		id := cfg.Enemies[(tier-1)%int64(len(cfg.Enemies))]
		c, ok := cards[id]
		if !ok {
			return d, fmt.Errorf("tower enemy card %d is not in the card table", id)
		}
		up := func(v int64) int64 { return v * (100 + cfg.StatStepPercent*(tier-1)) / 100 }
		atk, def, hp := up(c.Attack), up(c.Defense), up(c.HP)
		if atk < 1 || def < 1 || hp < 1 || hp > math.MaxInt32 || atk > math.MaxInt32 || def > math.MaxInt32 {
			return d, fmt.Errorf("tower tier %d enemy numbers are out of range", tier)
		}
		enemies = append(enemies, bundle.Row{{Key: "id", Value: towerEnemy(tier)}, {Key: "card_id", Value: id},
			{Key: "weight", Value: 1}, {Key: "turn_min", Value: 1}, {Key: "turn_max", Value: 1}, {Key: "bits", Value: 0},
			{Key: "xp", Value: 0}, {Key: "min_attack", Value: atk}, {Key: "max_attack", Value: atk},
			{Key: "min_defense", Value: def}, {Key: "max_defense", Value: def}, {Key: "min_hitpoints", Value: hp},
			{Key: "max_hitpoints", Value: hp}, {Key: "support", Value: c.Support}, {Key: "speed", Value: c.Speed}})
		tiers = append(tiers, bundle.Row{{Key: "tier", Value: tier}, {Key: "rarity", Value: 0}})
		rewards = append(rewards, bundle.Row{{Key: "id", Value: tier}, {Key: "quest_id", Value: TowerQuest},
			{Key: "tier", Value: tier}, {Key: "items", Value: towerGifts(cfg, tier)}})
	}
	d.Tables = map[string][]byte{}
	for name, rows := range map[string][]bundle.Row{"tower_card.json": enemies, "tower_custom_tier.json": tiers, "tower_tier_reward.json": rewards} {
		raw, err := json.Marshal(map[string][]bundle.Row{"table": rows})
		if err != nil {
			return d, err
		}
		d.Tables[name] = raw
	}
	d.Settings = map[string]string{"tower_enabled": "1", "tower_min_level_required": fmt.Sprint(cfg.MinimumLevel),
		"tower_energy_min": "0", "tower_energy_max": "0", "tower_energy_per_tier": "0",
		"tower_enemy_per_round_min": "1", "tower_enemy_per_round_max": "1",
		"tower_battle_min_bosses": "1", "tower_battle_max_bosses": "1"}
	for i, r := range towerRounds {
		d.Settings[fmt.Sprintf("tower_energy_cost_battle_%d", i+1)] = "0"
		d.Settings[fmt.Sprintf("tower_rounds_for_battle_%d", i+1)] = fmt.Sprint(r)
	}
	return d, nil
}
