package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"revival/internal/save"
)

// The account editor: what the player changes from the editor page instead
// of from the game. The page itself is in internal/httpserver/editor.go.

// EditorCard is a card the editor can give. EditorItem is the same for items.
type EditorCard struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Stars      int64  `json:"stars"`
	LevelLimit int64  `json:"level_limit"`
	Picture    string `json:"picture"` // file name under /main_resource/
}

type EditorItem struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Edit is one set of changes. What is left out stays as it is.
type Edit struct {
	Name         *string    `json:"name"`
	Level        *int64     `json:"level"`
	Bits         *int64     `json:"bits"`
	Coins        *int64     `json:"coins"`
	FriendPoints *int64     `json:"friend_points"`
	BoxSlots     *int64     `json:"box_slots"`
	FillEnergy   bool       `json:"fill_energy"`
	Cards        []EditCard `json:"cards"` // cards to add
	Items        []EditItem `json:"items"` // how many of each item to have
}

// EditCard adds count copies of a card; level 0 means its highest.
type EditCard struct {
	Card  int64 `json:"card"`
	Level int64 `json:"level"`
	Count int64 `json:"count"`
}

// EditItem sets how many of an item the player has.
type EditItem struct {
	Item  int64 `json:"item"`
	Count int64 `json:"count"`
}

// The most the editor gives. They keep the numbers well inside what the
// game can hold, with room to earn more.
const (
	MaxEditMoney = 99_999_999
	MaxEditItems = 999
)

// PlayerName is the name the game shows: the chosen one, or the default
// from the settings.
func PlayerName(env *Env, a *save.Account) string {
	if a.Name == "" && env.Config != nil {
		return env.Config.Player.DefaultName
	}
	return a.Name
}

// EditorState is what the editor page shows about the account.
func EditorState(env *Env) map[string]any {
	ctx := &Ctx{Env: env, Account: env.Save.View()}
	a := ctx.Account
	items := map[int64]int64{}
	for _, it := range a.Items {
		items[it.ID] = it.Count
	}
	energy, _ := energyNow(ctx, a)
	out := map[string]any{
		"name": PlayerName(env, a), "level": a.Level, "bits": a.Bits, "coins": a.Coins,
		"friend_points": a.FriendPoints, "box_slots": boxSlots(ctx, a), "max_box_slots": maxBoxSlots(ctx),
		"card_count": len(a.Cards), "items": items, "energy": energy, "max_energy": maxEnergy(ctx, a.Level),
		"max_money": MaxEditMoney, "max_items": MaxEditItems, "max_name": MaxNameLength,
		"cards_allowed": len(a.Cards) > 0, "max_level": a.Level,
	}
	if env.Battles != nil {
		out["max_level"] = env.Battles.MaxLevel()
	}
	return out
}

// ApplyEdit makes every change of e, or none when one is not possible. The
// save as it was is kept as a backup first.
func ApplyEdit(env *Env, e Edit) error {
	return env.Save.UpdateWithBackup(func(a *save.Account) error {
		ctx := &Ctx{Env: env, Account: a}
		if e.Name != nil {
			name := strings.TrimSpace(*e.Name)
			if n := utf8.RuneCountInString(name); n < 1 || n > MaxNameLength {
				return fmt.Errorf("the name must have 1 to %d characters", MaxNameLength)
			}
			a.Name = name
		}
		for _, m := range []struct {
			what string
			from *int64
			to   *int64
		}{{"Bits", e.Bits, &a.Bits}, {"coins", e.Coins, &a.Coins}, {"friend points", e.FriendPoints, &a.FriendPoints}} {
			if m.from == nil || *m.from == *m.to {
				continue
			}
			if *m.from < 0 || *m.from > MaxEditMoney {
				return fmt.Errorf("%s must be from 0 to %d", m.what, MaxEditMoney)
			}
			*m.to = *m.from
		}
		if e.Level != nil && *e.Level != a.Level {
			if env.Battles == nil {
				return errors.New("changing the level needs the game files")
			}
			exp, ok := env.Battles.ExpForLevel(*e.Level)
			if !ok {
				return fmt.Errorf("the level must be from 1 to %d", env.Battles.MaxLevel())
			}
			a.Level, a.Exp = *e.Level, exp
			refillEnergy(a)
		}
		if e.FillEnergy {
			refillEnergy(a)
		}
		if e.BoxSlots != nil && *e.BoxSlots != boxSlots(ctx, a) {
			if *e.BoxSlots < 1 || *e.BoxSlots > maxBoxSlots(ctx) {
				return fmt.Errorf("the box must have from 1 to %d slots", maxBoxSlots(ctx))
			}
			a.Slots = *e.BoxSlots
		}
		for _, it := range e.Items {
			if err := editItem(env, a, it); err != nil {
				return err
			}
		}
		for _, c := range e.Cards {
			if err := editCard(ctx, a, c); err != nil {
				return err
			}
		}
		// The game refuses every battle while the box is over its size.
		if n := int64(len(a.Cards)); n > boxSlots(ctx, a) {
			if n > maxBoxSlots(ctx) {
				return fmt.Errorf("that makes %d cards, and the box holds at most %d", n, maxBoxSlots(ctx))
			}
			a.Slots = n
		}
		syncAlbum(ctx, a)
		return nil
	})
}

func editItem(env *Env, a *save.Account, it EditItem) error {
	if !slices.ContainsFunc(env.EditorItems, func(i EditorItem) bool { return i.ID == it.Item }) {
		return fmt.Errorf("item %d is not in the game files", it.Item)
	}
	have := slices.IndexFunc(a.Items, func(i save.Item) bool { return i.ID == it.Item })
	if have >= 0 && a.Items[have].Count == it.Count {
		return nil
	}
	if it.Count < 0 || it.Count > MaxEditItems {
		return fmt.Errorf("items go from 0 to %d of each", MaxEditItems)
	}
	if have >= 0 {
		a.Items[have].Count = it.Count
	} else if it.Count > 0 {
		a.AddItems(it.Item, it.Count)
	}
	return nil
}

func editCard(ctx *Ctx, a *save.Account, c EditCard) error {
	// The tutorial gives the first team, and only to an account without cards.
	if len(a.Cards) == 0 {
		return errors.New("finish the tutorial in the game before adding cards")
	}
	at := slices.IndexFunc(ctx.EditorCards, func(e EditorCard) bool { return e.ID == c.Card })
	if at < 0 {
		return fmt.Errorf("card %d cannot be added: it is not in the game files or has no pictures", c.Card)
	}
	limit := ctx.EditorCards[at].LevelLimit
	if c.Level == 0 {
		c.Level = limit
	}
	if c.Level < 1 || c.Level > limit {
		return fmt.Errorf("the level of card %d must be from 1 to %d", c.Card, limit)
	}
	if room := maxBoxSlots(ctx) - int64(len(a.Cards)); c.Count < 1 || c.Count > room {
		return fmt.Errorf("the count of card %d must be from 1 to %d, the free room in the biggest box", c.Card, room)
	}
	numbers, err := friendCard(ctx, c.Card, c.Level)
	if err != nil {
		return err
	}
	for range c.Count {
		if _, err := newCard(ctx, a, c.Card); err != nil {
			return err
		}
		n := &a.Cards[len(a.Cards)-1]
		n.Level, n.Exp = numbers.Level, numbers.Exp
		n.HP, n.Attack, n.Speed, n.Defense, n.Support = numbers.HP, numbers.Attack, numbers.Speed, numbers.Defense, numbers.Support
	}
	return nil
}
