package game

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"revival/internal/bundle"
	"revival/internal/config"
	"revival/internal/save"
	"revival/internal/wire"
)

// The arena (PvP): there are no other players, so the server makes the
// opponents. A season lasts a week; points earned there unlock prizes that
// wait in the arena's own prize box. Friendly fights are against friends.

func init() {
	reg := func(api int, script, action string, h Handler, flags func(*Call)) {
		c := Call{Script: script, Action: action, APIID: api, Handler: h, ChangesSave: true}
		flags(&c)
		Register(c)
	}
	ownRepeats := func(c *Call) { c.OwnRepeats = true }
	eachTime := func(c *Call) { c.NewEachTime = true }
	perBattle := func(c *Call) { c.PerBattle = true }
	plain := func(*Call) {}
	reg(69, "pvpMatchmakingListAPI", "pvp_list", pvpList, ownRepeats)
	reg(70, "pvpQuestEndAPI", "pvp_win", pvpEnd, perBattle)
	reg(71, "pvpQuestGiveupAPI", "pvp_lose", pvpEnd, perBattle)
	reg(72, "pvpQuestGiveupAPI", "pvp_giveup", pvpEnd, perBattle)
	reg(73, "pvpMatchmakingRefreshAPI", "pvp_refresh", pvpRefresh, eachTime)
	reg(74, "pvpMatchmakingRefreshWithCollectAPI", "pvp_refresh_with_collect", pvpRefresh, eachTime)
	reg(75, "pvpLeaderboardListAPI", "pvp_leaderboard_all", pvpLeaderboard, ownRepeats)
	reg(76, "pvpLeaderboardWinAPI", "pvp_leaderboard_win", pvpEnd, perBattle)
	reg(77, "pvpLeaderboardGiveupAPI", "pvp_leaderboard_lose", pvpEnd, perBattle)
	reg(78, "pvpLeaderboardGiveupAPI", "pvp_leaderboard_giveup", pvpEnd, perBattle)
	reg(79, "pvpCollectAllPrizesAPI", "collect_all_prizes", pvpCollect, eachTime)
	reg(80, "pvpCollectPrizeAPI", "collect_prize", pvpCollect, plain)
	reg(81, "pvpQuestStartAPI", "pvp_quest_start", pvpStart, ownRepeats)
	reg(82, "pvpQuestStartFriendlyAPI", "pvp_quest_start_friendly", pvpStart, ownRepeats)
}

// The arena quest and its text area; opponent and prize ids start at
// pvpIDBase.
const (
	PvPQuest  = 18001
	pvpArea   = 18002
	pvpIDBase = 14_000_000
	pvpCode   = "S17001"
)

// pvpSeasonStart is the Monday the first season of the settings starts on;
// the following weeks use the next seasons in turn.
var pvpSeasonStart = time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)

// The arena fight endings: whether each is a win and friendly.
var pvpEndings = map[string]struct{ win, friendly bool }{
	"pvp_win": {true, false}, "pvp_lose": {false, false}, "pvp_giveup": {false, false},
	"pvp_leaderboard_win": {true, true}, "pvp_leaderboard_lose": {false, true}, "pvp_leaderboard_giveup": {false, true},
}

func pvpConfig(ctx *Ctx) config.PvP {
	if ctx.Config == nil {
		return config.PvP{}
	}
	return ctx.Config.PvP
}

func pvpOpen(ctx *Ctx, a *save.Account) error {
	p := pvpConfig(ctx)
	if !p.Open || len(p.Seasons) == 0 {
		return errors.New("the arena is closed in the settings")
	}
	if a.Level < p.MinimumLevel {
		return fmt.Errorf("the arena opens at level %d", p.MinimumLevel)
	}
	return nil
}

// pvpLoginFields are the arena values of the login: on, and its energy
// (never used).
func pvpLoginFields() map[string]any {
	return map[string]any{"pvp_enabled": 1, "pvp_action_point_refill_date": 0,
		"pvp_max_energy_points": 80, "pvp_energy_point_time": 300}
}

func pvpWeek(ctx *Ctx) (string, time.Time) {
	day := today(ctx)
	monday := time.Date(day.Year(), day.Month(), day.Day()-(int(day.Weekday())+6)%7, 0, 0, 0, 0, time.UTC)
	year, week := monday.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", year, week), monday
}

// pvpMarks are this season's prize marks.
func pvpMarks(ctx *Ctx) []config.PvPReward {
	seasons := pvpConfig(ctx).Seasons
	_, monday := pvpWeek(ctx)
	n := int64(monday.Sub(pvpSeasonStart).Hours()/24) / 7
	k := int(((n % int64(len(seasons))) + int64(len(seasons))) % int64(len(seasons)))
	return seasons[k]
}

func pvpNextID(a *save.Account) int64 {
	a.PvP.NextID++
	return pvpIDBase + a.PvP.NextID - 1
}

// pvpSeason starts a new season when the week changed and makes the first
// opponents. Prizes already won stay in the box.
func pvpSeason(ctx *Ctx, a *save.Account) error {
	week, _ := pvpWeek(ctx)
	p := &a.PvP
	if p.Week != week {
		p.Week, p.Points, p.Best, p.Offered, p.Standings, p.Played, p.Match = week, 0, 0, nil, nil, nil, nil
	}
	if len(p.Offered) == 0 {
		return pvpNewOpponents(ctx, a)
	}
	return nil
}

// pvpNewOpponents offers three made players: weaker, even and stronger,
// with points near the player's. The first ones of a season also fill its
// leaderboard.
func pvpNewOpponents(ctx *Ctx, a *save.Account) error {
	p := &a.PvP
	p.Lists++
	band := min(p.Points/1500, 5)
	p.Offered = nil
	for _, step := range [...]struct{ level, points int64 }{{-20, -200}, {0, 0}, {20, 200}} {
		id := pvpNextID(a)
		level := max(1, min(999, (a.Level*(100+step.level+5*band)+50)/100))
		f, err := makePlayer(ctx, a, id, level, formatBase36(id-pvpIDBase))
		if err != nil {
			return err
		}
		p.Offered = append(p.Offered, save.PvPOpponent{Points: max(0, p.Points+step.points), Player: f})
	}
	p.RefreshedAt = ctx.Clock.Now().Unix()
	if len(p.Standings) == 0 {
		p.Standings = slices.Clone(p.Offered)
	}
	return nil
}

// pvpLeader is a team's leading card as the arena shows it.
func pvpLeader(c save.FriendCard) map[string]any {
	return map[string]any{"card_id": c.CardID, "card_level": c.Level, "card_attack": c.Attack, "card_speed": c.Speed,
		"card_defense": c.Defense, "runes": []any{}, "card_hit_point": c.HP, "card_level_limit": c.LevelLimit,
		"card_exceed_point": 0, "card_support": c.Support}
}

func pvpRow(o save.PvPOpponent) map[string]any {
	m := pvpLeader(o.Player.Team[0])
	for k, v := range map[string]any{"user_id": o.Player.ID, "level": o.Player.Level, "name": o.Player.Name,
		"facebook_id": "", "pvp_points": o.Points, "vip_name_effect_id": -1, "league_id": 0} {
		m[k] = v
	}
	return m
}

func pvpOpponentJSON(ctx *Ctx, o save.PvPOpponent, played, friendly bool) map[string]any {
	m := pvpRow(o)
	delete(m, "pvp_points")
	win, loss := pvpConfig(ctx).WinPoints, pvpConfig(ctx).LossPoints
	if friendly {
		win, loss = 0, 0
	}
	team := []any{}
	for _, c := range o.Player.Team[1:] {
		team = append(team, map[string]any{"card_id": c.CardID, "card_level": c.Level, "card_attack": c.Attack,
			"card_speed": c.Speed, "card_defense": c.Defense, "runes": []any{}, "card_hitpoint": c.HP, "card_bits": 0})
	}
	for k, v := range map[string]any{"opponent_id": o.Player.ID, "opponent_pvp_points": o.Points, "win_pvp_points": win,
		"lose_pvp_points": loss, "status": boolInt(!played), "rank": 99999, "cost": 0, "card_bits": 0, "team": team} {
		m[k] = v
	}
	return m
}

func pvpRewards(ctx *Ctx) []any {
	out := []any{}
	for i, r := range pvpMarks(ctx) {
		items := []any{}
		for _, g := range r.Prizes {
			typ, object, count := prizeJSON(g)
			items = append(items, map[string]any{"prize_type": typ, "prize_object_id": object, "prize_count": count})
		}
		out = append(out, map[string]any{"id": r.Points, "type": 1, "order": i + 1, "league_id": 0,
			"name": fmt.Sprintf("%d Arena Points", r.Points), "description": "", "value": r.Points, "items": items})
	}
	return out
}

func pvpPrizeJSON(p save.PvPPrize) map[string]any {
	return map[string]any{"id": p.ID, "quest_id": PvPQuest, "pvp_reward_id": p.Mark, "pvp_reward_type": 1,
		"status": 1 + boolInt(p.Taken), "name": fmt.Sprintf("%d Arena Points", p.Mark), "description": "",
		"insert_date": p.Inserted, "league_id": 0, "object_type": p.Type, "object_id": p.Object, "object_count": p.Count}
}

func pvpInbox(a *save.Account) []any {
	out := []any{}
	for _, p := range a.PvP.Prizes {
		if !p.Taken {
			out = append(out, pvpPrizeJSON(p))
		}
	}
	return out
}

func pvpMatchmaking(ctx *Ctx, a *save.Account) map[string]any {
	p := a.PvP
	rank := 1
	for _, o := range p.Standings {
		if o.Points > p.Points {
			rank++
		}
	}
	user := pvpLoginFields()
	delete(user, "pvp_enabled")
	for k, v := range map[string]any{"pvp_points": p.Points, "league_id": 0, "rank": rank, "pvp_energy_retry": 0,
		"matchmaking_refresh_date": p.RefreshedAt} {
		user[k] = v
	}
	list := []any{}
	for _, o := range p.Offered {
		list = append(list, pvpOpponentJSON(ctx, o, slices.Contains(p.Played, o.Player.ID), false))
	}
	// No created_at: a value different from the login's makes the game
	// think the account changed and go back to the title screen.
	return map[string]any{"user_info": user, "matchmaking_list": list, "prizes_defeat_all": []any{},
		"rewards": pvpRewards(ctx), "prize_inbox": pvpInbox(a), "pvp_info_url": "", "league_promotion": 0,
		"serverTS": ServerTime(ctx.Clock.Now())}
}

func pvpQuestCheck(req *wire.Request) error {
	if q, ok := req.Int("quest_id"); ok && q != PvPQuest {
		return fmt.Errorf("the arena is quest %d, not %d", PvPQuest, q)
	}
	if area, ok := req.Int("quest_area_id"); ok && area != pvpArea {
		return fmt.Errorf("the arena is area %d, not %d", pvpArea, area)
	}
	return nil
}

// pvpList is the arena screen. Answer "S17001": the player's points and
// rank, the opponents, the season's prize marks and the prize box.
func pvpList(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if err := pvpOpen(ctx, a); err != nil {
		return wire.Response{}, err
	}
	if err := pvpQuestCheck(req); err != nil {
		return wire.Response{}, err
	}
	if err := pvpSeason(ctx, a); err != nil {
		return wire.Response{}, err
	}
	return wire.Response{Code: pvpCode, Result: pvpMatchmaking(ctx, a)}, nil
}

// pvpRefresh offers new opponents (free). Answer: as the arena screen.
func pvpRefresh(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if err := pvpOpen(ctx, a); err != nil {
		return wire.Response{}, err
	}
	if ids, ok := req.Params["prize_ids"].([]any); ok && len(ids) > 0 {
		return wire.Response{}, errors.New("the arena has no prizes for beating every opponent")
	}
	if err := pvpSeason(ctx, a); err != nil {
		return wire.Response{}, err
	}
	if a.PvP.Match != nil {
		return wire.Response{}, errors.New("opponents cannot change during a fight")
	}
	if err := pvpNewOpponents(ctx, a); err != nil {
		return wire.Response{}, err
	}
	return wire.Response{Code: pvpCode, Result: pvpMatchmaking(ctx, a)}, nil
}

// pvpStart opens a fight: against an opponent on show (81) or a friend
// (82, friendly). The same start again resumes it. Answer "S17001" with
// speed2x_pack_nb -1, and for a friendly fight the opponent.
func pvpStart(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if err := pvpOpen(ctx, a); err != nil {
		return wire.Response{}, err
	}
	if err := pvpQuestCheck(req); err != nil {
		return wire.Response{}, err
	}
	friendly := req.Action == "pvp_quest_start_friendly"
	id, ok := req.Int("opponent_id")
	if f, okF := req.Int("friendly"); !ok || !okF || f != int64(boolInt(friendly)) {
		return wire.Response{}, errors.New("the arena start has a malformed opponent_id or friendly")
	}
	if err := pvpSeason(ctx, a); err != nil {
		return wire.Response{}, err
	}
	m := a.PvP.Match
	if m == nil || m.Opponent.Player.ID != id || m.Friendly != friendly {
		var found *save.PvPOpponent
		if friendly {
			found = pvpFriendly(ctx, a, id)
		} else if !slices.Contains(a.PvP.Played, id) {
			if i := slices.IndexFunc(a.PvP.Offered, func(o save.PvPOpponent) bool { return o.Player.ID == id }); i >= 0 {
				found = &a.PvP.Offered[i]
			}
		}
		if found == nil {
			return wire.Response{}, fmt.Errorf("opponent %d is not on show", id)
		}
		if _, ok := teamLeader(a, a.PvPTeam); !ok {
			return wire.Response{}, errors.New("the arena team has no leader")
		}
		// Starting another fight drops the open one, with no result.
		a.BattlesStarted++
		m = &save.PvPMatch{Opponent: *found, Friendly: friendly}
		a.PvP.Match = m
	}
	result := map[string]any{"speed2x_pack_nb": -1}
	if friendly {
		result["friendly_opponent"] = pvpOpponentJSON(ctx, m.Opponent, false, true)
	}
	return wire.Response{Code: pvpCode, Result: result}, nil
}

// pvpFriendly finds the player of a friendly fight. The game offers one on
// every row of the friends' leaderboard, the player's own too: that is a
// fight against the player's own team.
func pvpFriendly(ctx *Ctx, a *save.Account, id int64) *save.PvPOpponent {
	if id == a.PlayerID {
		f := save.Friend{ID: id, Name: PlayerName(ctx.Env, a), Level: a.Level}
		for _, c := range team(a, a.PvPTeam) {
			f.Team = append(f.Team, pvpCard(c))
		}
		if len(f.Team) == 0 {
			return nil
		}
		return &save.PvPOpponent{Points: a.PvP.Points, Player: f}
	}
	if i := keptFriend(a, id); i >= 0 {
		return &save.PvPOpponent{Player: friends(ctx, a)[i]}
	}
	return nil
}

// pvpCard is one of the player's own cards as an opponent's card.
func pvpCard(c save.Card) save.FriendCard {
	return save.FriendCard{CardID: c.CardID, Level: c.Level, HP: c.HP, Attack: c.Attack, Speed: c.Speed,
		Defense: c.Defense, Support: c.Support, LevelLimit: c.LevelLimit}
}

// pvpUnlock puts the prizes of the marks newly reached in the box.
func pvpUnlock(ctx *Ctx, a *save.Account, before int64) {
	for _, r := range pvpMarks(ctx) {
		if before < r.Points && r.Points <= a.PvP.Best {
			for _, g := range r.Prizes {
				typ, object, count := prizeJSON(g)
				a.PvP.Prizes = append(a.PvP.Prizes, save.PvPPrize{ID: pvpNextID(a), Week: a.PvP.Week, Mark: r.Points,
					Type: typ, Object: object, Count: count, Inserted: ServerTime(ctx.Clock.Now())})
			}
		}
	}
}

// pvpEnd closes a fight: won, lost or given up, in the arena (70 to 72:
// points; answer as the arena screen) or friendly (76 to 78: Bits for a
// win; answer as the leaderboard). Ending a fight already ended changes
// nothing.
func pvpEnd(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	end := pvpEndings[req.Action]
	if err := pvpOpen(ctx, a); err != nil {
		return wire.Response{}, err
	}
	if err := pvpQuestCheck(req); err != nil {
		return wire.Response{}, err
	}
	id, ok := req.Int("opponent_id")
	if !ok {
		return wire.Response{}, errors.New("the arena result has no opponent_id")
	}
	if err := pvpSeason(ctx, a); err != nil {
		return wire.Response{}, err
	}
	m := a.PvP.Match
	paid := false
	switch {
	case m != nil && m.Opponent.Player.ID == id && m.Friendly == end.friendly:
		a.PvP.Match = nil
		if end.friendly {
			if end.win {
				a.Bits = min(maxInt32, a.Bits+pvpConfig(ctx).FriendlyBits)
				paid = true
			}
			break
		}
		before := a.PvP.Best
		if end.win {
			a.PvP.Points = min(maxInt32, a.PvP.Points+pvpConfig(ctx).WinPoints)
		} else {
			a.PvP.Points = max(0, a.PvP.Points-pvpConfig(ctx).LossPoints)
		}
		a.PvP.Best = max(a.PvP.Best, a.PvP.Points)
		a.PvP.Played = append(a.PvP.Played, id)
		pvpUnlock(ctx, a, before)
	case end.friendly || slices.Contains(a.PvP.Played, id):
		// Already ended (the game may send it again after a crash).
	default:
		return wire.Response{}, fmt.Errorf("no fight against %d is in progress", id)
	}
	if !end.friendly {
		return wire.Response{Code: pvpCode, Result: pvpMatchmaking(ctx, a)}, nil
	}
	result, err := pvpLeaderboardJSON(ctx, a)
	if err != nil {
		return wire.Response{}, err
	}
	if paid {
		if err := pvpSync(ctx, req, result); err != nil {
			return wire.Response{}, err
		}
	}
	return wire.Response{Code: pvpCode, Result: result}, nil
}

const maxInt32 = 1<<31 - 1

// pvpSync adds the whole account to an answer, for calls that change it.
func pvpSync(ctx *Ctx, req *wire.Request, result map[string]any) error {
	account, err := login(ctx, req)
	if err != nil {
		return err
	}
	r := account.Result.(map[string]any)
	for k, v := range pvpLoginFields() {
		r[k] = v
	}
	result["update_player_info"], result["result"] = 1, r
	return nil
}

func pvpRanked(rows []map[string]any) []any {
	sort.SliceStable(rows, func(i, j int) bool {
		pi, pj := rows[i]["pvp_points"].(int64), rows[j]["pvp_points"].(int64)
		if pi != pj {
			return pi > pj
		}
		return rows[i]["user_id"].(int64) < rows[j]["user_id"].(int64)
	})
	out := make([]any, len(rows))
	for i, r := range rows {
		r["rank"] = i + 1
		out[i] = r
	}
	return out
}

func pvpLeaderboardJSON(ctx *Ctx, a *save.Account) (map[string]any, error) {
	leader, ok := teamLeader(a, a.PvPTeam)
	if !ok {
		return nil, errors.New("the arena team has no leader")
	}
	player := func() map[string]any {
		m := pvpLeader(pvpCard(leader))
		m["card_exceed_point"] = leader.ExceedPoint
		for k, v := range map[string]any{"user_id": a.PlayerID, "name": PlayerName(ctx.Env, a), "level": a.Level, "pvp_points": a.PvP.Points,
			"facebook_id": "", "vip_name_effect_id": -1, "league_id": 0} {
			m[k] = v
		}
		return m
	}
	global := []map[string]any{player()}
	for _, o := range a.PvP.Standings {
		global = append(global, pvpRow(o))
	}
	mates := []map[string]any{player()}
	for _, f := range friends(ctx, a) {
		mates = append(mates, pvpRow(save.PvPOpponent{Player: f}))
	}
	ranked := pvpRanked(global)
	return map[string]any{"global_leaderboard": ranked, "league_leaderboard": ranked, "daily_leaderboard": []any{},
		"global_friends_leaderboard": pvpRanked(mates), "prize_inbox": pvpInbox(a)}, nil
}

// pvpLeaderboard is the leaderboard screen: this season's arena players
// and the friends (to pick one for a friendly fight). Answer "S17001".
func pvpLeaderboard(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	if err := pvpOpen(ctx, a); err != nil {
		return wire.Response{}, err
	}
	if err := pvpSeason(ctx, a); err != nil {
		return wire.Response{}, err
	}
	result, err := pvpLeaderboardJSON(ctx, a)
	if err != nil {
		return wire.Response{}, err
	}
	return wire.Response{Code: pvpCode, Result: result}, nil
}

// pvpCollect takes prizes from the box: all of them (79) or the prizes of
// one mark (80, by one of its prize ids). Answer "S17001": the prizes
// taken (status 2) and the account.
func pvpCollect(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	take := func(p save.PvPPrize) bool { return !p.Taken }
	if req.Action == "collect_prize" {
		id, _ := req.Int("prize_id")
		i := slices.IndexFunc(a.PvP.Prizes, func(p save.PvPPrize) bool { return p.ID == id })
		if i < 0 {
			return wire.Response{}, fmt.Errorf("prize %d is not in the box", id)
		}
		week, mark := a.PvP.Prizes[i].Week, a.PvP.Prizes[i].Mark
		take = func(p save.PvPPrize) bool { return p.Week == week && p.Mark == mark }
	}
	rows := []any{}
	for i, p := range a.PvP.Prizes {
		if !take(p) {
			continue
		}
		if !p.Taken {
			if err := giveReward(ctx, a, p.Type, p.Object, p.Count); err != nil {
				return wire.Response{}, err
			}
			a.PvP.Prizes[i].Taken = true
		}
		rows = append(rows, pvpPrizeJSON(a.PvP.Prizes[i]))
	}
	result := map[string]any{"collected_prizes": rows}
	if err := pvpSync(ctx, req, result); err != nil {
		return wire.Response{}, err
	}
	return wire.Response{Code: pvpCode, Result: result}, nil
}

// PvPData is what the arena adds to the data bundle: its quest (type 18),
// the quest's text area and the arena settings.
type PvPData struct {
	Quests, Areas []bundle.Row
	Settings      map[string]string
}

// BuildPvP prepares the arena's bundle rows from the settings.
func BuildPvP(cfg config.PvP) PvPData {
	return PvPData{
		Quests: []bundle.Row{{{Key: "id", Value: int32(PvPQuest)}, {Key: "type", Value: 18}, {Key: "background_image_id", Value: 1},
			{Key: "event_skit_id", Value: 0}, {Key: "event_skit_count", Value: 0}, {Key: "banner_id", Value: 0},
			{Key: "ranking_id", Value: -1}, {Key: "pattern_id", Value: 0}, {Key: "manage_id", Value: pvpArea},
			{Key: "max_energy", Value: 0}, {Key: "world_map_page", Value: 0}, {Key: "name", Value: cfg.Name},
			{Key: "start_date", Value: "2020-01-01 00:00:00"}, {Key: "end_date", Value: "2037-12-31 00:00:00"},
			{Key: "min_level", Value: cfg.MinimumLevel}, {Key: "has_leagues", Value: 0}, {Key: "autobattle_mode", Value: 0}}},
		Areas: []bundle.Row{{{Key: "id", Value: int32(pvpArea)}, {Key: "quest_id", Value: int32(PvPQuest)},
			{Key: "background_image_id", Value: 1}, {Key: "round", Value: 0}, {Key: "use_ap", Value: 0}, {Key: "scenario_id", Value: 0},
			{Key: "pop_up_table_flag", Value: 0}, {Key: "manage_id", Value: pvpArea}, {Key: "scenario_flg", Value: 0},
			{Key: "before_quest_area_id", Value: 0}, {Key: "end_production_flag", Value: 0}, {Key: "max_items", Value: 0},
			{Key: "max_digimon", Value: 0}, {Key: "max_drops", Value: 0}, {Key: "name", Value: cfg.Name},
			{Key: "caption", Value: cfg.Caption}, {Key: "scenario_name", Value: ""}}},
		// Opponents can be changed for free once an hour; prizes last 14 days.
		Settings: map[string]string{"pvp_enabled": "1", "pvp_min_level": fmt.Sprint(cfg.MinimumLevel),
			"pvp_matchmaking_refresh_time_unit": "3600", "pvp_matchmaking_refresh_nb_of_time_units": "1",
			"pvp_matchmaking_refresh_type": "0", "pvp_matchmaking_refresh_object_id": "0",
			"pvp_matchmaking_refresh_count": "0", "pvp_prize_expire_dt": fmt.Sprint(14 * 86400),
			"pvp_fight_against_friend_cost": "0", "pvp_fight_against_you_cost": "0"},
	}
}
