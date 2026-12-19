package game

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"revival/internal/bundle"
	"revival/internal/wire"
)

// The calls the game makes while starting: the list of files to download and
// the login. They are answered from the save and the game files.

func init() {
	Register(Call{Script: "commonAPI", Action: "get_image_list", APIID: 50, Handler: imageList})
	Register(Call{Script: "homeAPI", Action: "login", APIID: 0, Handler: loginCall})
}

// ServerTime formats "now" the way the game expects: UTC, "YYYY-MM-DD HH:MM:SS".
// Every answer that carries the time must use the same clock, or the game's
// idea of "now" jumps around.
func ServerTime(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05") }

// imageList tells the game which files it should have, with their MD5, so it
// downloads the ones it is missing. The data bundle comes first and is fetched
// at the splash screen ("init"); battle sprites, portraits and a few others are
// fetched then too; card pictures are fetched when the game first shows them.
func imageList(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	b, err := ctx.CurrentBundle()
	if err != nil {
		return wire.Response{}, fmt.Errorf("data bundle: %w", err)
	}
	if b == nil {
		return wire.Response{}, errors.New("the game files are missing, so there is no data bundle to offer (see docs/game-files.md)")
	}
	files := []map[string]any{{"file_name": bundle.FileName, "mode": "init", "md5": b.MD5, "lang": "EN"}}
	for _, d := range ctx.Downloads {
		files = append(files, map[string]any{"file_name": d.Name, "mode": downloadMode(d.Name), "md5": d.MD5, "lang": "EN"})
	}
	return wire.Response{
		Code: "S20000",
		Result: map[string]any{
			"type":      0,
			"dldSrv":    "http://" + req.Host + "/main_resource",
			"file_list": files,
		},
		// This one answer carries the time at the top level, next to "result".
		Root: map[string]any{"server_time": ServerTime(ctx.Clock.Now())},
	}, nil
}

func downloadMode(name string) string {
	switch {
	case strings.HasPrefix(name, "enemy_"), strings.HasPrefix(name, "ch_"),
		strings.HasPrefix(name, "texts_"), strings.HasSuffix(name, ".AGS"),
		strings.HasPrefix(name, "item_drop_l_"):
		return "init"
	}
	return ""
}

// login sends the whole account. For now it covers a brand-new player; owned
// cards, teams and progress arrive as those parts of the game are ported.
func login(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	a := ctx.Account
	energy, toFull := energyNow(ctx, a)
	out := wire.Response{
		Code: "s70000",
		Result: map[string]any{
			"user_id":             a.PlayerID,
			"user_key":            userKey(a.PlayerID),
			"name":                PlayerName(ctx.Env, a),
			"level":               a.Level,
			"exp":                 a.Exp,
			"gold":                a.Bits,
			"coin":                a.Coins,
			"friend_point":        a.FriendPoints,
			"action_point":        energy,
			"max_action_point":    maxEnergy(ctx, a.Level),
			"tutorial_step":       a.TutorialStep,
			"card_book":           albumString(ctx, a),
			"quest":               clearedJSON(a),
			"emergency":           []any{},
			"vendor":              []any{},
			"decks":               teamsJSON(a),
			"use_deck_no":         a.QuestTeam,
			"pvp_use_deck_no":     a.PvPTeam,
			"pvp_def_use_deck_no": a.PvPDefenseTeam,
			"cards":               cardsJSON(a),
			"item":                itemsJSON(a),
			"gift_box_list":       []any{},
			"serverTS":            ServerTime(ctx.Clock.Now()),

			// The game divides by the energy recovery interval, so a missing or
			// zero value stops it at the first tutorial message.
			"action_point_recover_time": energyInterval(ctx),
			"time_to_max_action_point":  toFull,

			// The map's top bar builds its energy button from an image the game
			// only creates when PvP is on. Without this the map crashes.
			"pvp_enabled": 1,

			// Without this the game reads 0 and refuses every battle because
			// the creature box looks full.
			"max_digimon_count": boxSlots(ctx, a),
		},
	}
	if trainingOpen(ctx, a) {
		out.Result.(map[string]any)["training_slots"] = trainingJSON(ctx, a)
	}
	return out, nil
}

// loginCall is the login itself; the account copies other calls send
// leave out the arena energy.
func loginCall(ctx *Ctx, req *wire.Request) (wire.Response, error) {
	out, err := login(ctx, req)
	if err == nil && pvpConfig(ctx).Open {
		for k, v := range pvpLoginFields() {
			out.Result.(map[string]any)[k] = v
		}
	}
	return out, err
}

func userKey(id int64) string {
	const digits = "0123456789"
	b := []byte("LOCAL_000000000")
	for i := len(b) - 1; id > 0 && i >= 6; i-- {
		b[i] = digits[id%10]
		id /= 10
	}
	return string(b)
}
