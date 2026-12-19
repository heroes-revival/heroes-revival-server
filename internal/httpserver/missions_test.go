package httpserver

import (
	"testing"

	"revival/internal/config"
	"revival/internal/save"
)

func TestMissions(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.Gifts = nil
	h.env.Config.Missions = []config.Mission{
		{ID: 1, Goal: "level", Target: 1, Description: "Reach level 1", Reward: config.Prize{What: "coin", Count: 100}},
		{ID: 2, Goal: "hard_drives_used", Target: 1, Description: "Use 1 hard drive", Reward: config.Prize{What: "card", Number: 88, Count: 1}},
		{ID: 3, Goal: "tower_tier", Target: 2, Description: "Reach tower tier 2", Reward: config.Prize{What: "bits", Count: 5}},
	}
	list := func(params string) (int, map[string]any) {
		return h.call("missionAPI", "get_missions_list", params)
	}
	code, out := list(`{"apiID":68}`)
	r := result(t, out)
	rows := r["missions"].([]any)
	if code != 200 || out["result_code"] != "S15001" || len(rows) != 3 || r["missions_to_collect"].(map[string]any)["missions_rewards"] != float64(1) {
		t.Fatalf("list: %d %v", code, out)
	}
	if m := rows[0].(map[string]any); m["status"] != float64(1) || m["reward_object_id"] != float64(3) {
		t.Fatalf("level mission: %v", m)
	}
	if code, _ := list(`{"apiID":68,"reward_collect":1,"reward_mission_id":2}`); code == 200 {
		t.Fatal("an unfinished mission must be refused")
	}
	if code, _ := list(`{"apiID":68,"reward_collect":1,"reward_mission_id":9}`); code == 200 {
		t.Fatal("an unknown mission must be refused")
	}
	code, out = list(`{"apiID":68,"reward_collect":1,"reward_mission_id":1}`)
	r = result(t, out)
	if code != 200 || r["update_player_info"] != float64(1) || r["reward_info"] == nil || r["result"].(map[string]any)["coin"] != float64(100) {
		t.Fatalf("collect: %d %v", code, out)
	}
	// Sent again: the account comes back, nothing is paid twice.
	_, out = list(`{"apiID":68,"reward_collect":1,"reward_mission_id":1}`)
	if r := result(t, out); r["reward_info"] != nil || h.store.View().Coins != 100 {
		t.Fatalf("collected twice: %v", r["reward_info"])
	}
	// Using a hard drive completes mission 2.
	h.give(save.Item{ID: 3, Count: 1})
	if code, out := h.call("itemAPI", "use", `{"apiID":36,"item_id":3,"count":1,"context":"impulse_set_hdd"}`); code != 200 {
		t.Fatalf("hard drive: %d %v", code, out)
	}
	before := len(h.store.View().Cards)
	if code, out := list(`{"apiID":68,"reward_collect":1,"reward_mission_id":2}`); code != 200 {
		t.Fatalf("collect 2: %d %v", code, out)
	}
	if n := len(h.store.View().Cards); n != before+1 {
		t.Fatalf("mission card: %d cards, want %d", n, before+1)
	}
	_, out = list(`{"apiID":68}`)
	rows = result(t, out)["missions"].([]any)
	if rows[0].(map[string]any)["status"] != float64(2) || rows[2].(map[string]any)["client_progress_count"] != float64(0) {
		t.Fatalf("after collecting: %v", rows)
	}
}
