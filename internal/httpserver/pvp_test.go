package httpserver

import (
	"testing"
	"time"

	"revival/internal/config"
)

func TestPvP(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.PvP = config.PvP{Open: true, Name: "Arena", Caption: "Arena", MinimumLevel: 1, WinPoints: 100, LossPoints: 30,
		FriendlyBits: 100, Seasons: [][]config.PvPReward{{
			{Points: 100, Prizes: []config.Prize{{What: "bits", Count: 600}, {What: "coin", Count: 20}}},
			{Points: 200, Prizes: []config.Prize{{What: "card", Number: 5, Count: 1}}}}}}
	call := func(script, action, params string) (int, map[string]any) {
		t.Helper()
		code, out := h.call(script, action, params)
		if code != 200 {
			t.Fatalf("%s/%s: %d %s", script, action, code, h.logs.String())
		}
		if out["result_code"] != "S17001" {
			t.Fatalf("%s/%s answered %v", script, action, out["result_code"])
		}
		return code, out
	}
	match := func(id float64) string {
		return `"quest_id":18001,"quest_area_id":18002,"opponent_id":` + itoa(int(id))
	}
	_, out := call("pvpMatchmakingListAPI", "pvp_list", `{"apiID":69,"quest_id":18001,"refresh_count":0}`)
	r := result(t, out)
	list := r["matchmaking_list"].([]any)
	if len(list) != 3 || len(r["rewards"].([]any)) != 2 || r["user_info"].(map[string]any)["pvp_points"] != float64(0) {
		t.Fatalf("arena screen: %v", r)
	}
	if _, has := r["created_at"]; has {
		t.Fatal("created_at sends the game back to the title screen")
	}
	foe := list[1].(map[string]any)
	id := foe["opponent_id"].(float64)
	if len(foe["team"].([]any)) != 4 || foe["status"] != float64(1) || foe["win_pvp_points"] != float64(100) {
		t.Fatalf("opponent: %v", foe)
	}
	start := `{"apiID":81,` + match(id) + `,"friendly":0,"retry":0}`
	call("pvpQuestStartAPI", "pvp_quest_start", start)
	started := h.store.View().BattlesStarted
	if _, out := call("pvpQuestStartAPI", "pvp_quest_start", start); result(t, out)["speed2x_pack_nb"] != float64(-1) || h.store.View().BattlesStarted != started {
		t.Fatal("a resent start resumes the same fight")
	}
	win := `{"apiID":70,` + match(id) + `,"fight_turns":4,"b2":1.5,"refresh_count":0}`
	_, out = call("pvpQuestEndAPI", "pvp_win", win)
	r = result(t, out)
	if r["user_info"].(map[string]any)["pvp_points"] != float64(100) || len(r["prize_inbox"].([]any)) != 2 ||
		r["matchmaking_list"].([]any)[1].(map[string]any)["status"] != float64(0) {
		t.Fatalf("after a win: %v", r)
	}
	// Resent with another b2 after a crash: nothing changes.
	if _, out := call("pvpQuestEndAPI", "pvp_win", `{"apiID":70,`+match(id)+`,"fight_turns":4,"b2":9.5,"refresh_count":0}`); result(t, out)["user_info"].(map[string]any)["pvp_points"] != float64(100) {
		t.Fatal("a resent win must not count twice")
	}
	if code, _ := h.call("pvpQuestStartAPI", "pvp_quest_start", `{"apiID":81,`+match(id)+`,"friendly":0,"retry":0}`); code == 200 {
		t.Fatal("an opponent fought this season cannot be fought again")
	}
	_, out = call("pvpMatchmakingRefreshAPI", "pvp_refresh", `{"apiID":73,"quest_id":18001,"refresh_count":0}`)
	other := result(t, out)["matchmaking_list"].([]any)[0].(map[string]any)["opponent_id"].(float64)
	if other == id {
		t.Fatal("a refresh brings new opponents")
	}
	call("pvpQuestStartAPI", "pvp_quest_start", `{"apiID":81,`+match(other)+`,"friendly":0,"retry":0}`)
	_, out = call("pvpQuestGiveupAPI", "pvp_lose", `{"apiID":71,`+match(other)+`,"fight_turns":4,"b2":1,"refresh_count":0}`)
	if result(t, out)["user_info"].(map[string]any)["pvp_points"] != float64(70) {
		t.Fatalf("a loss takes 30 points: %v", out)
	}
	// Taking the prizes of the 100 points mark.
	prize := result(t, out)["prize_inbox"].([]any)[0].(map[string]any)["id"].(float64)
	bits, coins := h.store.View().Bits, h.store.View().Coins
	_, out = call("pvpCollectPrizeAPI", "collect_prize", `{"apiID":80,"prize_id":`+itoa(int(prize))+`}`)
	r = result(t, out)
	if len(r["collected_prizes"].([]any)) != 2 || r["update_player_info"] != float64(1) || r["result"] == nil ||
		h.store.View().Bits != bits+600 || h.store.View().Coins != coins+20 {
		t.Fatalf("collect: %v", r)
	}
	// A friendly fight against a friend pays Bits, no points.
	_, out = h.call("friendAPI", "search2", `{"apiID":46,"current_team":0,"exclude":[]}`)
	friend := result(t, out)["user"].([]any)[1].(map[string]any)["search_user_id"].(float64)
	h.call("friendAPI", "apply", `{"apiID":8,"request_id":`+itoa(int(friend))+`,"apply_context":"search_id"}`)
	_, out = call("pvpLeaderboardListAPI", "pvp_leaderboard_all", `{"apiID":75,"type":0,"quest_id":18001}`)
	if r := result(t, out); len(r["global_friends_leaderboard"].([]any)) != 2 || len(r["global_leaderboard"].([]any)) != 4 {
		t.Fatalf("leaderboard: %v", r)
	}
	_, out = call("pvpQuestStartFriendlyAPI", "pvp_quest_start_friendly", `{"apiID":82,`+match(friend)+`,"friendly":1,"retry":0}`)
	if f := result(t, out)["friendly_opponent"].(map[string]any); f["win_pvp_points"] != float64(0) {
		t.Fatalf("friendly opponent: %v", f)
	}
	bits = h.store.View().Bits
	_, out = call("pvpLeaderboardWinAPI", "pvp_leaderboard_win", `{"apiID":76,"type":1,`+match(friend)+`,"b2":2}`)
	if h.store.View().Bits != bits+100 || result(t, out)["update_player_info"] != float64(1) || h.store.View().PvP.Points != 70 {
		t.Fatalf("friendly win: %v", out)
	}
	call("pvpLeaderboardWinAPI", "pvp_leaderboard_win", `{"apiID":76,"type":1,`+match(friend)+`,"b2":3}`)
	if h.store.View().Bits != bits+100 {
		t.Fatal("a resent friendly win must not pay twice")
	}
	// Every friends' row offers a fight, the player's own too.
	_, out = call("pvpLeaderboardListAPI", "pvp_leaderboard_all", `{"apiID":75,"type":0,"quest_id":18001}`)
	for _, row := range result(t, out)["global_friends_leaderboard"].([]any) {
		id := row.(map[string]any)["user_id"].(float64)
		_, out = call("pvpQuestStartFriendlyAPI", "pvp_quest_start_friendly", `{"apiID":82,`+match(id)+`,"friendly":1,"retry":0}`)
		if f := result(t, out)["friendly_opponent"].(map[string]any); f["opponent_id"] != id || f["card_id"] != row.(map[string]any)["card_id"] {
			t.Fatalf("friendly opponent %v: %v", id, f)
		}
		call("pvpLeaderboardWinAPI", "pvp_leaderboard_win", `{"apiID":76,"type":1,`+match(id)+`,"b2":2}`)
	}
	if h.store.View().PvP.Points != 70 {
		t.Fatal("friendly fights change no points")
	}
	// A new week starts a new season; the prize box stays.
	h.clock.T = h.clock.T.Add(7 * 24 * time.Hour)
	_, out = call("pvpMatchmakingListAPI", "pvp_list", `{"apiID":69,"quest_id":18001,"refresh_count":0}`)
	if r := result(t, out); r["user_info"].(map[string]any)["pvp_points"] != float64(0) {
		t.Fatalf("new season: %v", r)
	}
	call("pvpCollectAllPrizesAPI", "collect_all_prizes", `{"apiID":79}`)
	if h.store.View().Coins != coins+20 {
		t.Fatal("collecting all again gives nothing new")
	}
}
