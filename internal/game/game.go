// Package game holds the game rules: one handler per call the game makes.
//
// To add a call, write a handler in a file named after the game system
// (tutorial.go, shop.go, quest.go...), register it in init with Register, and
// add a test. docs/porting-guide.md walks through a full example.
package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"revival/internal/assets"
	"revival/internal/bundle"
	"revival/internal/clock"
	"revival/internal/config"
	"revival/internal/masters"
	"revival/internal/save"
	"revival/internal/wire"
)

// Env is what the server shares with every call.
type Env struct {
	Save   *save.Store
	Clock  clock.Clock
	Config *config.Config

	Bundle      *bundle.Bundle              // the data bundle the game downloads at start; nil without game files
	Downloads   []assets.Download           // the other files the game may download
	Changed     map[string][]byte           // downloads the settings change, by name; sent instead of the file
	Cards       map[int64]masters.CardStats // card starting numbers, from the game files
	Battles     *masters.Battles            // areas, enemies and level tables, from the game files
	Shop        []masters.Product           // the item shop, in display order
	Growth      *masters.Growth             // card leveling, evolution and limit break tables
	Eggs        []EggOffer                  // eggs on sale, from the settings and the card table
	Daily       []masters.DailyReward       // the daily login calendar
	Events      *masters.Events             // events on show; nil when closed
	EditorCards []EditorCard                // cards the account editor can give
	EditorItems []EditorItem                // items the account editor can give
	// BundleFor builds the bundle for a save's progress; when nil, Bundle
	// is the same for everyone.
	BundleFor func(a *save.Account) (*bundle.Bundle, error)
}

// Ctx is what a handler gets for one call.
//
// Account is a private copy of the save. For calls marked ChangesSave, the
// copy is written to disk, together with the answer, only if the handler
// returns no error. A handler never writes to disk itself, so a call either
// fully happens or does not happen at all. For other calls, changes to the
// copy are thrown away.
type Ctx struct {
	*Env
	Account *save.Account
}

// Handler answers one call.
type Handler func(ctx *Ctx, req *wire.Request) (wire.Response, error)

// Call describes a registered call.
type Call struct {
	Script  string // "registAPI"
	Action  string // "regist_name"
	APIID   int    // the number the game uses for this call, for the docs and logs
	Handler Handler

	// ChangesSave marks calls that modify progress. Their answers are
	// remembered, so if the game sends the same call again (for example after
	// losing the connection) it gets the same answer instead of being paid twice.
	ChangesSave bool

	// OwnRepeats marks save-changing calls whose params can legitimately
	// repeat (starting the same battle twice). No receipt is kept: the
	// handler itself recognizes a resent call from the saved progress.
	OwnRepeats bool

	// NewEachTime marks calls where the same params really can mean doing it
	// again (buying a second egg of the same pack). The receipt then also
	// keys on the game's tick, so only a resent copy of the same call matches.
	NewEachTime bool

	// PerBattle marks calls that close a battle (winning, giving up). The
	// receipt also keys on the battle's number, so winning the same area
	// twice with the same result pays twice, while a resent end of one
	// battle still is not paid twice.
	PerBattle bool
}

var calls = map[string]Call{}

// Register adds a call. It is meant to be used from init functions.
func Register(c Call) {
	key := c.Script + "/" + c.Action
	if _, taken := calls[key]; taken {
		panic("game: call registered twice: " + key)
	}
	calls[key] = c
}

// Lookup finds the call for a request.
func Lookup(req *wire.Request) (Call, bool) {
	c, ok := calls[req.Name()]
	return c, ok
}

// Calls lists every registered call, sorted by API number, for docs and the
// startup summary.
func Calls() []Call {
	list := make([]Call, 0, len(calls))
	for _, c := range calls {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].APIID != list[j].APIID {
			return list[i].APIID < list[j].APIID
		}
		return list[i].Script+list[i].Action < list[j].Script+list[j].Action
	})
	return list
}

// Serve runs a known call and returns the JSON body to send.
//
// For calls that change the save, the new progress and a receipt of the
// answer are written in one step. If the game repeats the call (it does this
// after a lost connection or a crash), the receipt is sent again and nothing
// is paid twice.
func Serve(env *Env, c Call, req *wire.Request) ([]byte, error) {
	if !c.ChangesSave {
		resp, err := c.Handler(&Ctx{Env: env, Account: env.Save.View()}, req)
		if err != nil {
			return nil, err
		}
		return encode(resp)
	}
	key := receiptKey(req)
	if c.NewEachTime {
		key += "#" + req.Tick
	}
	var body []byte
	err := env.Save.Update(func(a *save.Account) error {
		key := key
		if c.PerBattle {
			key += fmt.Sprintf("#battle%d", a.BattlesStarted)
		}
		if c.OwnRepeats {
			resp, err := c.Handler(&Ctx{Env: env, Account: a}, req)
			if err != nil {
				return err
			}
			syncAlbum(&Ctx{Env: env, Account: a}, a)
			body, err = encode(resp)
			return err
		}
		if answer, ok := a.FindReceipt(key); ok {
			body = answer
			return errRepeat
		}
		resp, err := c.Handler(&Ctx{Env: env, Account: a}, req)
		if err != nil {
			return err
		}
		syncAlbum(&Ctx{Env: env, Account: a}, a)
		if body, err = encode(resp); err != nil {
			return err
		}
		a.AddReceipt(key, env.Clock.Now(), body)
		return nil
	})
	if err == errRepeat {
		return body, nil
	}
	if err != nil {
		return nil, err
	}
	return body, nil
}

// errRepeat stops Update without writing when a receipt already answers the call.
var errRepeat = errors.New("repeated call")

// receiptKey identifies a call by its route and its exact params. A repeated
// call carries the same params, so it gets the same key.
// volatileParams change when the game resends the same call: after a
// crash it resends a saved battle end with a new b2 (time spent).
var volatileParams = map[string]bool{"b2": true, "msg_id": true}

// receiptKey names a call by its params without the volatile ones (map
// keys are sorted when encoded, so the same params give the same key).
func receiptKey(req *wire.Request) string {
	kept := make(map[string]any, len(req.Params))
	for k, v := range req.Params {
		if !volatileParams[k] {
			kept[k] = v
		}
	}
	params, err := json.Marshal(kept)
	if err != nil {
		params = req.Raw
	}
	return fmt.Sprintf("%s#%s", req.Name(), params)
}

func encode(resp wire.Response) ([]byte, error) { return resp.Body() }

// CurrentBundle is the data bundle for the save as it is now.
func (e *Env) CurrentBundle() (*bundle.Bundle, error) {
	if e.BundleFor != nil {
		return e.BundleFor(e.Save.View())
	}
	return e.Bundle, nil
}
