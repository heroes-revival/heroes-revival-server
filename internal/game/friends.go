package game

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"

	"revival/internal/config"
	"revival/internal/save"
	"revival/internal/wire"
)

// Friends: there are no other players, so the server makes some. Before
// each battle the game asks for a list of helpers; each lends its leader
// for the battle, and the player can keep helpers as friends.

func init() {
	Register(Call{Script: "friendAPI", Action: "search2", APIID: 46, Handler: helperSearch, ChangesSave: true, NewEachTime: true})
	Register(Call{Script: "friendAPI", Action: "apply", APIID: 8, Handler: friendAdd, ChangesSave: true})
	Register(Call{Script: "friendAPI", Action: "approve", APIID: 10, Handler: friendApprove, ChangesSave: true})
	Register(Call{Script: "friendAPI", Action: "delete", APIID: 6, Handler: friendRemove, ChangesSave: true})
	Register(Call{Script: "friendAPI", Action: "get_friends", APIID: 66, Handler: friendList})
}

// Ids of the made players and of their cards, far from the player's own.
const (
	companionID  = 1
	friendIDBase = 4_000_000
	friendIDStop = 5_000_000
	friendCardID = 800_000_000 // + (friend - friendIDBase) * 5 + slot
	teamSize     = 5
	maxOffered   = 10
)

// Each band of helper levels: highest level, lowest and highest card
// rarity, and the levels its cards are at.
var friendBands = [...]struct{ level, lowRarity, highRarity, minLevel, maxLevel int64 }{
	{20, 0, 2, 1, 20}, {50, 1, 4, 10, 35}, {100, 3, 6, 25, 50}, {999, 4, 9, 40, 999},
}

var nameStart = [...]string{"Ba", "Cu", "Di", "Fa", "Go", "Ki", "Mo", "Nu", "Pe", "Ra", "Su", "Vo"}
var nameEnd = [...]string{"bo", "do", "ga", "ke", "lu", "mi", "po", "ru", "ta", "xi", "za", "zu"}

func friendsConfig(ctx *Ctx) config.Friends {
	if ctx.Config == nil || len(ctx.Config.Friends.Cards) == 0 {
		return config.Friends{MaxFriends: 20, Suggestions: 10, Companion: config.Companion{Name: "Partner", Team: []config.CompanionCard{{Card: 468}}}}
	}
	return ctx.Config.Friends
}

// CheckFriends makes sure every card the settings name for helpers exists.
func CheckFriends(f config.Friends, cards map[int64]bool) error {
	ids := slices.Clone(f.Cards)
	for _, c := range f.Companion.Team {
		ids = append(ids, c.Card)
	}
	for _, id := range ids {
		if !cards[id] {
			return fmt.Errorf("friends card %d is not in the game files", id)
		}
	}
	return nil
}

// friendCard makes one card of a made player at a level.
func friendCard(ctx *Ctx, id, level int64) (save.FriendCard, error) {
	s, ok := ctx.Cards[id]
	if !ok || ctx.Growth == nil {
		return save.FriendCard{}, fmt.Errorf("card %d is not in the game files", id)
	}
	level = max(1, min(level, s.LevelLimit))
	gain, err := ctx.Growth.StatGain(id, 1, level)
	if err != nil {
		return save.FriendCard{}, err
	}
	exp, _ := ctx.Growth.ExpForLevel(level)
	return save.FriendCard{CardID: id, Level: level, Exp: exp, HP: s.HP + gain[0], Attack: s.Attack + gain[1],
		Speed: s.Speed + gain[2], Defense: s.Defense + gain[3], Support: s.Support + gain[4], LevelLimit: s.LevelLimit}, nil
}

// companion is the helper from the settings.
func companion(ctx *Ctx) (save.Friend, error) {
	c := friendsConfig(ctx).Companion
	f := save.Friend{ID: companionID, Name: c.Name, Level: max(1, c.Level)}
	for _, m := range c.Team {
		level := m.Level
		if level == 0 {
			level = 999
		}
		card, err := friendCard(ctx, m.Card, level)
		if err != nil {
			return save.Friend{}, err
		}
		f.Team = append(f.Team, card)
	}
	return f, nil
}

// makeFriend makes the helper for one place of one search. The same
// player, search, place and level always give the same helper.
func makeFriend(ctx *Ctx, a *save.Account, search, slot int64) (save.Friend, error) {
	serial := (search-1)*maxOffered + slot
	if serial < 0 || friendIDBase+serial >= friendIDStop {
		return save.Friend{}, errors.New("no more helper ids")
	}
	return makePlayer(ctx, a, friendIDBase+serial, a.Level, formatBase36(serial))
}

// makePlayer makes a player with id around a level (80% to 120% of it).
// The same save, id and level always give the same player.
func makePlayer(ctx *Ctx, a *save.Account, id, around int64, tag string) (save.Friend, error) {
	draw := func(what string, n int64) int64 {
		h := sha256.Sum256(fmt.Appendf(nil, "%d|%d|%d|%s", a.PlayerID, id, around, what))
		return int64(binary.BigEndian.Uint64(h[:8]) % uint64(n))
	}
	around = max(1, min(999, around))
	low, high := (4*around+4)/5, min(999, 6*around/5)
	level := low + draw("level", max(1, high-low+1))
	band := friendBands[len(friendBands)-1]
	for _, b := range friendBands {
		if level <= b.level {
			band = b
			break
		}
	}
	var pool, lower []int64
	for _, id := range friendsConfig(ctx).Cards {
		r := ctx.Cards[id].Rarity
		if r >= band.lowRarity && r <= band.highRarity {
			pool = append(pool, id)
		} else if r < band.lowRarity {
			lower = append(lower, id)
		}
	}
	if len(pool) == 0 {
		pool = lower
	}
	if len(pool) == 0 {
		return save.Friend{}, errors.New("no friends card fits the helper's level")
	}
	f := save.Friend{ID: id, Level: level,
		Name: nameStart[draw("name start", int64(len(nameStart)))] + nameEnd[draw("name end", int64(len(nameEnd)))] + strings.ToUpper(tag)}
	left := slices.Clone(pool)
	for i := range teamSize {
		if len(left) == 0 {
			left = slices.Clone(pool)
		}
		k := draw(fmt.Sprint("card ", i), int64(len(left)))
		id := left[k]
		left = slices.Delete(left, int(k), int(k)+1)
		limit := ctx.Cards[id].LevelLimit
		lo := min(limit, band.minLevel)
		hi := min(limit, band.maxLevel, max(band.minLevel, level+3))
		c, err := friendCard(ctx, id, lo+draw(fmt.Sprint("level ", i), max(1, hi-lo+1)))
		if err != nil {
			return save.Friend{}, err
		}
		f.Team = append(f.Team, c)
	}
	return f, nil
}

func formatBase36(n int64) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	s := ""
	for n > 0 || s == "" {
		s = string(digits[n%36]) + s
		n /= 36
	}
	if len(s) < 4 {
		s = strings.Repeat("0", 4-len(s)) + s
	}
	return s[len(s)-4:]
}

// friendCardJSON is a made player's card the way the game reads it. The
// made players' cards also carry their (empty) team places and runes.
func friendCardJSON(f save.Friend, slot int) map[string]any {
	c := f.Team[slot]
	m := map[string]any{
		"card_id": c.CardID, "user_card_id": helperCardID + slot, "level": c.Level, "exp": c.Exp,
		"hp": c.HP, "attack": c.Attack, "speed": c.Speed, "defense": c.Defense, "support": c.Support,
		"price": 0, "exceed_point": 0, "level_limit": c.LevelLimit, "locked": 0,
	}
	if f.ID != companionID {
		m["user_card_id"] = friendCardID + (f.ID-friendIDBase)*teamSize + int64(slot)
		m["route"], m["runes"] = 0, []any{}
		for i := range 5 {
			m[fmt.Sprint("deck_status", i)] = 0
		}
	}
	return m
}

func friendLine(ctx *Ctx, f save.Friend, kept bool, idKey string) map[string]any {
	return map[string]any{
		idKey: f.ID, "name": f.Name, "level": f.Level, "elapsed_time": 0,
		"continuous_login_count": 0, "friend_count": 0, "max_friend_count": friendsConfig(ctx).MaxFriends,
		"is_friend": boolInt(kept), "is_fb_friend": 0, "fb": "", "leader_card": friendCardJSON(f, 0), "vip_name_effect_id": -1,
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func keptFriend(a *save.Account, id int64) int {
	return slices.IndexFunc(a.Social.Friends, func(f save.Friend) bool { return f.ID == id })
}

// friends are the friends kept. The companion always has its team from
// the current settings.
func friends(ctx *Ctx, a *save.Account) []save.Friend {
	out := slices.Clone(a.Social.Friends)
	for i, f := range out {
		if f.ID == companionID {
			if c, err := companion(ctx); err == nil {
				out[i] = c
			}
		}
	}
	return out
}

// visibleHelpers are the friends the game did not leave out, then the
// helpers of the last search.
func visibleHelpers(ctx *Ctx, a *save.Account) []save.Friend {
	var out []save.Friend
	seen := map[int64]bool{}
	for _, f := range friends(ctx, a) {
		if !slices.Contains(a.Social.Excluded, f.ID) {
			out, seen[f.ID] = append(out, f), true
		}
	}
	for _, f := range a.Social.Offered {
		if !seen[f.ID] {
			out, seen[f.ID] = append(out, f), true
		}
	}
	return out
}

// helperSearch makes a new list of helpers: the companion first (until
// kept as a friend), then new made players, plus the friends. With the
// friend list full only the friends are offered, so the game never asks
// to add one more. Answer: empty status, "user" list.
func helperSearch(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	excluded, ok := excludedIDs(req.Params["exclude"])
	if team, okTeam := req.Int("current_team"); !ok || !okTeam || team < 0 || team > 4 {
		return wire.Response{}, errors.New("search2 has a malformed current_team or exclude")
	}
	cfg := friendsConfig(ctx)
	s := &a.Social
	s.Searches++
	s.Excluded = excluded
	s.Offered = nil
	if len(s.Friends) < cfg.MaxFriends {
		if keptFriend(a, companionID) < 0 && !slices.Contains(excluded, companionID) {
			c, err := companion(ctx)
			if err != nil {
				return wire.Response{}, err
			}
			s.Offered = append(s.Offered, c)
		}
		for slot := int64(0); len(s.Offered) < cfg.Suggestions; slot++ {
			f, err := makeFriend(ctx, a, s.Searches, slot)
			if err != nil {
				return wire.Response{}, err
			}
			s.Offered = append(s.Offered, f)
		}
	}
	users := []any{}
	for _, f := range visibleHelpers(ctx, a) {
		users = append(users, friendLine(ctx, f, keptFriend(a, f.ID) >= 0, "search_user_id"))
	}
	return wire.Response{Code: "", Result: map[string]any{"user": users}}, nil
}

// excludedIDs reads the helpers the game leaves out: bare ids, or rows
// with "exclude_id".
func excludedIDs(v any) ([]int64, bool) {
	rows, ok := v.([]any)
	if !ok {
		return nil, v == nil
	}
	for i, r := range rows {
		if m, isMap := r.(map[string]any); isMap && len(m) == 1 {
			rows[i] = m["exclude_id"]
		}
	}
	out, ok := intList(rows)
	if !ok || slices.ContainsFunc(out, func(n int64) bool { return n < 1 }) {
		return nil, false
	}
	return out, true
}

// friendAdd keeps a helper as a friend: one from the last search
// ("search_id") or the helper of the last battle won ("battle_end"). The
// game takes it as a friend at once. Answer: just "s40000".
func friendAdd(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	id, ok1 := req.Int("request_id")
	where, ok2 := req.String("apply_context")
	if !ok1 || !ok2 {
		return wire.Response{}, errors.New("apply is missing request_id or apply_context")
	}
	done := wire.Response{Code: "s40000", NoResult: true}
	if keptFriend(a, id) >= 0 {
		return done, nil
	}
	var found *save.Friend
	switch where {
	case "search_id":
		if i := slices.IndexFunc(a.Social.Offered, func(f save.Friend) bool { return f.ID == id }); i >= 0 {
			found = &a.Social.Offered[i]
		}
	case "battle_end":
		if h := a.Social.LastHelper; h != nil && h.ID == id {
			found = h
		}
	default:
		return wire.Response{}, fmt.Errorf("apply has an unknown apply_context %q", where)
	}
	if found == nil {
		return wire.Response{}, fmt.Errorf("player %d was not offered", id)
	}
	if len(a.Social.Friends) >= friendsConfig(ctx).MaxFriends {
		return wire.Response{}, errors.New("the friend list is full")
	}
	a.Social.Friends = append(a.Social.Friends, *found)
	return done, nil
}

func friendsJSON(ctx *Ctx, a *save.Account) []any {
	out := []any{}
	for _, f := range friends(ctx, a) {
		out = append(out, friendLine(ctx, f, true, "friend_user_id"))
	}
	return out
}

// friendApprove accepts a friend request. Made players are friends at
// once, so it only confirms one already kept. Answer: "s40000", the friends.
func friendApprove(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	id, _ := req.Int("request_id")
	if keptFriend(ctx.Account, id) < 0 {
		return wire.Response{}, fmt.Errorf("player %d is not a friend", id)
	}
	return wire.Response{Code: "s40000", Result: map[string]any{"friend": friendsJSON(ctx, ctx.Account)}}, nil
}

// friendRemove stops being friends; the player is no longer offered.
// Answer: "s40000", the friends left.
func friendRemove(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	id, _ := req.Int("friend_user_id")
	i := keptFriend(a, id)
	if i < 0 {
		return wire.Response{}, fmt.Errorf("player %d is not a friend", id)
	}
	a.Social.Friends = slices.Delete(a.Social.Friends, i, i+1)
	a.Social.Offered = slices.DeleteFunc(a.Social.Offered, func(f save.Friend) bool { return f.ID == id })
	if h := a.Social.LastHelper; h != nil && h.ID == id {
		a.Social.LastHelper = nil
	}
	return wire.Response{Code: "s40000", Result: map[string]any{"friend": friendsJSON(ctx, a)}}, nil
}

// friendList is the friends screen. There are never friend requests or
// social network friends. Answer: "S40000", four lists.
func friendList(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	empty := func() map[string]any { return map[string]any{"result": map[string]any{"user": []any{}}} }
	return wire.Response{Code: "S40000", Result: map[string]any{
		"friends":         map[string]any{"result": map[string]any{"user": friendsJSON(ctx, ctx.Account)}},
		"invites_2_me":    empty(),
		"invites_from_me": empty(),
		"friends_fb":      empty(),
	}}, nil
}

// pickHelper finds the helper the game chose for a battle: one of the
// last search, or a friend. Without one it is the companion.
func pickHelper(ctx *Ctx, a *save.Account, req *wire.Request) (save.Friend, bool, error) {
	id, ok := req.Int("friend_user_id")
	for _, f := range visibleHelpers(ctx, a) {
		if ok && f.ID == id {
			return f, keptFriend(a, id) >= 0, nil
		}
	}
	if ok && id != companionID {
		return save.Friend{}, false, fmt.Errorf("helper %d was not offered", id)
	}
	c, err := companion(ctx)
	return c, keptFriend(a, companionID) >= 0, err
}
