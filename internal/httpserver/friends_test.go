package httpserver

import (
	"strings"
	"testing"

	"revival/internal/config"
)

func TestFriends(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	search := func(exclude string) []any {
		t.Helper()
		code, out := h.call("friendAPI", "search2", `{"apiID":46,"invite_id":"","friends":10,"fb":0,"all":10,"current_team":0,"exclude":`+exclude+`}`)
		if code != 200 {
			t.Fatalf("search: %d %s", code, h.logs.String())
		}
		users, _ := result(t, out)["user"].([]any)
		return users
	}
	id := func(u any) float64 { return u.(map[string]any)["search_user_id"].(float64) }
	first := search("[]")
	if len(first) != 3 || id(first[0]) != 1 {
		t.Fatalf("companion and two made players: %v", first)
	}
	again := search("[]")
	if id(again[1]) == id(first[1]) {
		t.Fatal("every search brings new players")
	}
	// The same search resent (same tick) gets the same answer.
	h.tick--
	if resent := search("[]"); id(resent[1]) != id(again[1]) {
		t.Fatal("a resent search must give the same list")
	}
	made := int(id(again[1]))
	apply := func(id int, where string) int {
		code, _ := h.call("friendAPI", "apply", `{"apiID":8,"request_id":`+itoa(id)+`,"apply_context":"`+where+`"}`)
		return code
	}
	if apply(int(id(first[1])), "search_id") == 200 {
		t.Fatal("only players of the last search can be added")
	}
	if code := apply(made, "search_id"); code != 200 {
		t.Fatalf("add: %d %s", code, h.logs.String())
	}
	_, out := h.call("friendAPI", "get_friends", `{"apiID":66}`)
	friends := result(t, out)["friends"].(map[string]any)["result"].(map[string]any)["user"].([]any)
	if len(friends) != 1 || friends[0].(map[string]any)["friend_user_id"] != float64(made) {
		t.Fatalf("friend list: %v", out)
	}
	// A battle with the friend gives twice the friend points.
	start := `{"apiID":39,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"autobattle_used":0,"autobattle_available":0,"friend_user_id":` + itoa(made) + `}`
	code, out := h.call("questAPI", "quest_start", start)
	if code != 200 || result(t, out)["friend_card"].(map[string]any)["card_id"] == nil {
		t.Fatalf("start with a friend: %d %v", code, out)
	}
	end := `{"apiID":40,"quest_id":2,"quest_area_id":2,"use_deck_no":0,"enemy":[501,503],"exp":60,"gold":35,"card":[],"item":[],"autobattle_used":0,"autobattle_available":0,"friend_user_id":` + itoa(made) + `}`
	before := h.store.View().FriendPoints
	if code, _ := h.call("questAPI", "quest_end", end); code != 200 || h.store.View().FriendPoints-before != 100 {
		t.Fatalf("friend battle: %d, points %d -> %d %s", code, before, h.store.View().FriendPoints, h.logs.String())
	}
	if apply(1, "battle_end") == 200 {
		t.Fatal("battle_end adds only the last battle's helper")
	}
	// The companion can be kept, then the list is full (2) and searches offer only friends.
	search("[]")
	if apply(1, "search_id") != 200 {
		t.Fatal("the companion can be kept")
	}
	if users := search("[]"); len(users) != 2 {
		t.Fatalf("a full list offers only the friends: %v", users)
	}
	if users := search("[" + itoa(made) + "]"); len(users) != 1 {
		t.Fatalf("excluded friends are left out: %v", users)
	}
	code, out = h.call("friendAPI", "delete", `{"apiID":6,"friend_user_id":`+itoa(made)+`}`)
	if code != 200 || len(result(t, out)["friend"].([]any)) != 1 {
		t.Fatalf("delete: %d %v", code, out)
	}
	if code, _ := h.call("questAPI", "quest_start", strings.Replace(start, `"enemy":[501,503]`, `"enemy":[501]`, 1)); code == 200 {
		t.Fatal("a removed friend cannot help")
	}
}

func TestCompanionFollowsSettings(t *testing.T) {
	h := newHarness(t, "refuse")
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.call("friendAPI", "search2", `{"apiID":46,"current_team":0,"exclude":[]}`)
	if code, _ := h.call("friendAPI", "apply", `{"apiID":8,"request_id":1,"apply_context":"search_id"}`); code != 200 {
		t.Fatal("the companion can be kept")
	}
	h.env.Config.Friends.Companion.Team = []config.CompanionCard{{Card: 5, Level: 2}}
	_, out := h.call("friendAPI", "get_friends", `{"apiID":66}`)
	f := result(t, out)["friends"].(map[string]any)["result"].(map[string]any)["user"].([]any)[0].(map[string]any)
	if c := f["leader_card"].(map[string]any); c["card_id"] != float64(5) || c["level"] != float64(2) {
		t.Fatalf("a kept companion uses the current settings: %v", c)
	}
}
