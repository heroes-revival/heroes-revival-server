package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"revival/internal/config"
	"revival/internal/save"
	"revival/internal/wire"
)

// Missions: goals from the settings, listed and collected with one call.

func init() {
	// The list is asked again and again with the same params, so the handler
	// recognizes a repeated collection itself (no receipt).
	Register(Call{Script: "missionAPI", Action: "get_missions_list", APIID: 68, Handler: missionsList, ChangesSave: true, OwnRepeats: true})
}

// The game's numbers for missions with nothing to collect, and the time
// that keeps the (unused) daily missions refresh button disabled.
const missionsDisableRefresh = 86401

// countWinForMissions counts a won battle for the missions.
func countWinForMissions(ctx *Ctx, a *save.Account, quest, area int64) {
	m := &a.Missions
	if a.Battle != nil {
		var ids []int64
		for _, c := range team(a, a.Battle.Team) {
			ids = append(ids, c.ID)
		}
		countTeamWin(ctx, a, ids)
	}
	if ctx.Battles != nil && ctx.Battles.IsDaily(int32(area)) {
		day := today(ctx).Format("2006-01-02")
		if m.IslandDay != day {
			m.IslandDay, m.IslandWon, m.IslandCounted = day, map[int64][]int64{}, false
		}
		if m.IslandWon == nil {
			m.IslandWon = map[int64][]int64{}
		}
		if !slices.Contains(m.IslandWon[quest], area) {
			m.IslandWon[quest] = append(m.IslandWon[quest], area)
		}
		all := ctx.Battles.AreasOf(int32(quest))
		if !m.IslandCounted && len(all) > 0 && len(m.IslandWon[quest]) >= len(all) {
			m.IslandCounted = true
			m.IslandDays++
		}
	}
}

// countTeamWin counts a battle won by these cards (owned card ids) when they
// are five different cards of one rarity.
func countTeamWin(ctx *Ctx, a *save.Account, owned []int64) {
	species, rarities := map[int64]bool{}, map[int64]bool{}
	var rarity int64
	for _, id := range owned {
		c, ok := findCard(a, id)
		if !ok {
			return
		}
		species[c.CardID] = true
		rarity = ctx.Cards[c.CardID].Rarity
		rarities[rarity] = true
	}
	if len(owned) == 5 && len(species) == 5 && len(rarities) == 1 {
		if a.Missions.RarityWins == nil {
			a.Missions.RarityWins = map[int64]int64{}
		}
		a.Missions.RarityWins[rarity]++
	}
}

// missionProgress is how far the player is toward a mission.
func missionProgress(ctx *Ctx, a *save.Account, ms config.Mission) int64 {
	switch ms.Goal {
	case "level":
		return a.Level
	case "album":
		return int64(strings.Count(albumString(ctx, a), "2"))
	case "rarity_team_win":
		return a.Missions.RarityWins[ms.Rarity]
	case "hard_drives_used":
		return a.Missions.HardDrivesUsed
	case "premium_egg_cards":
		return a.Missions.PremiumEggCards
	case "daily_island":
		return a.Missions.IslandDays
	case "tower_tier":
		return a.Tower.ClearedTier
	case "friends":
		if ms.Friends == "in_game" {
			return int64(len(a.Social.Friends))
		}
	}
	return 0 // social network friends, flash and race events: not on this server
}

// prizeJSON gives a reward's type, object and count as the game reads them.
// Currencies carry fixed object numbers (premium and Bits 3, friend points 1).
func prizeJSON(p config.Prize) (typ, object, count int64) {
	typ = config.GiftTypes[p.What]
	switch p.What {
	case "coin", "bits":
		return typ, 3, p.Count
	case "friend_points":
		return typ, 1, p.Count
	}
	return typ, p.Number, p.Count
}

func missionsJSON(ctx *Ctx, a *save.Account) ([]any, int) {
	rows, ready := []any{}, 0
	for _, ms := range ctx.Config.Missions {
		progress := min(missionProgress(ctx, a, ms), ms.Target)
		status := 0
		switch {
		case slices.Contains(a.Missions.Collected, int64(ms.ID)):
			status = 2
		case progress >= ms.Target:
			status = 1
			ready++
		}
		typ, obj, count := prizeJSON(ms.Reward)
		rows = append(rows, map[string]any{"mission_id": ms.ID, "display_id": ms.ID, "status": status,
			"client_progress_count": progress, "client_progress_max": ms.Target,
			"reward_type": typ, "reward_object_id": obj, "reward_count": count,
			"description": ms.Description, "description_param": map[string]any{"param": []any{}}})
	}
	return rows, ready
}

// missionsList lists the missions and, with reward_collect 1, collects
// reward_mission_id first. Answer "S15001". After a collection the game also
// gets the whole account in result.result (update_player_info 1) and the
// reward in reward_info.
func missionsList(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	if ctx.Config == nil {
		return wire.Response{}, errors.New("missions need the settings")
	}
	a := ctx.Account
	if n, _ := req.Int("refresh_daily_missions"); n != 0 {
		return wire.Response{}, errors.New("daily missions do not exist on this server")
	}
	if n, _ := req.Int("reward_is_daily_missions"); n != 0 {
		return wire.Response{}, errors.New("daily missions do not exist on this server")
	}
	collect, _ := req.Int("reward_collect")
	var reward map[string]any
	if collect == 1 {
		id, ok := req.Int("reward_mission_id")
		i := slices.IndexFunc(ctx.Config.Missions, func(m config.Mission) bool { return int64(m.ID) == id })
		if !ok || i < 0 {
			return wire.Response{}, fmt.Errorf("mission %d is not in the settings", id)
		}
		ms := ctx.Config.Missions[i]
		// Collected already: a resent call. Answer with the account as it is,
		// without paying again.
		if !slices.Contains(a.Missions.Collected, id) {
			if missionProgress(ctx, a, ms) < ms.Target {
				return wire.Response{}, fmt.Errorf("mission %d is not done yet", id)
			}
			typ, obj, count := prizeJSON(ms.Reward)
			// A card is given even with a full box, as the game expects
			// (refusing froze the game in the lab).
			if err := giveReward(ctx, a, typ, ms.Reward.Number, count); err != nil {
				return wire.Response{}, fmt.Errorf("mission %d: %w", id, err)
			}
			a.Missions.Collected = append(a.Missions.Collected, id)
			syncAlbum(ctx, a)
			reward = map[string]any{"type": typ, "object_id": obj, "count": count}
		}
	}
	rows, ready := missionsJSON(ctx, a)
	day := today(ctx)
	left := int64(day.AddDate(0, 0, 1).Sub(ctx.Clock.Now()).Seconds())
	result := map[string]any{
		"update_player_info": 0, "missions": rows, "daily_missions": []any{},
		"missions_to_collect":                   map[string]any{"daily_missions_rewards": 0, "missions_rewards": ready},
		"daily_missions_refresh_cost_count":     0,
		"daily_missions_refresh_cost_type":      0,
		"daily_missions_refresh_cost_object_id": -1,
		"daily_missions_disable_refresh_time":   missionsDisableRefresh,
		"daily_missions_remaining_time":         max(1, left),
	}
	if collect == 1 {
		account, err := login(ctx, req)
		if err != nil {
			return wire.Response{}, err
		}
		result["result"], result["update_player_info"] = account.Result, 1
		if reward != nil {
			result["reward_info"] = reward
		}
	}
	return wire.Response{Code: "S15001", Result: result}, nil
}
