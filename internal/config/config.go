// Package config reads the settings file (config.jsonc).
//
// The file is JSON that also allows // and /* */ notes and a trailing comma.
// Only known settings are accepted, and every value is checked before the
// server starts, so a mistake is reported instead of silently ignored.
package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"revival/internal/texts"
)

//go:embed default.jsonc
var defaultFile []byte

// Default returns the settings file shipped with the server, notes included.
func Default() []byte { return append([]byte(nil), defaultFile...) }

// Config holds every setting. Add new settings here, in default.jsonc and in
// Validate, and describe them in docs/configuration.md.
type Config struct {
	Server struct {
		Address string `json:"address"`
		Port    int    `json:"port"`
	} `json:"server"`
	App struct {
		Make    bool   `json:"make"`
		Address string `json:"address"`
	} `json:"app"`
	Folders struct {
		Save      string `json:"save"`
		GameFiles string `json:"game_files"`
	} `json:"folders"`
	Time struct {
		Zone string `json:"zone"`
	} `json:"time"`
	Rewards struct {
		BitsMultiplier float64 `json:"bits_multiplier"`
		ExpMultiplier  float64 `json:"exp_multiplier"`
	} `json:"rewards"`
	Player struct {
		DefaultName string `json:"default_name"`
	} `json:"player"`
	Economy struct {
		EnergySecondsPerPoint int `json:"energy_seconds_per_point"`
		StartingBoxSlots      int `json:"starting_box_slots"`
		MaxBoxSlots           int `json:"max_box_slots"`
		LimitBreakBits        int `json:"limit_break_bits"`
		FriendPointsPerBattle int `json:"friend_points_per_battle"`
	} `json:"economy"`
	Shop struct {
		Products []ShopProduct `json:"products"`
	} `json:"shop"`
	Eggs       []Egg     `json:"eggs"`
	Gifts      []Gift    `json:"gifts"`
	AutoBattle bool      `json:"auto_battle"`
	Texts      []Text    `json:"texts"`
	Missions   []Mission `json:"missions"`
	GearSpin   GearSpin  `json:"gear_spin"`
	Training   Training  `json:"training"`
	Tower      Tower     `json:"tower"`
	Friends    Friends   `json:"friends"`
	PvP        PvP       `json:"pvp"`
	Events     struct {
		Open   bool         `json:"open"`
		Quests []EventQuest `json:"quests"`
	} `json:"events"`
	Battles     Battles `json:"battles"`
	DailyIsland struct {
		Open bool `json:"open"`
	} `json:"daily_island"`
	DailyLogin struct {
		Calendar          int64 `json:"calendar"`
		PremiumMultiplier int64 `json:"premium_multiplier"`
	} `json:"daily_login"`
	UnknownCalls struct {
		Mode string `json:"mode"`
	} `json:"unknown_calls"`

	// Location is the time zone from Time.Zone, filled in by Validate.
	Location *time.Location `json:"-"`
}

// EventQuest is one event from the game files shown on an events page.
type EventQuest struct {
	Quest int32 `json:"quest"`
	// Page: 0 is the events page itself; 20 (seasonal), 21 (story) and 22
	// (extra) are the pages its "Events" portals open.
	Page int32 `json:"page"`
	// DifficultyGroups keeps only these groups of battles; empty keeps all.
	DifficultyGroups []int32 `json:"difficulty_groups"`
	// StageByStage makes the island start the first stage not won yet.
	StageByStage bool `json:"stage_by_stage"`
	// Start and End ("2026-12-24 18:00", in time.zone) open the event only
	// in that window; empty means always. EveryYear repeats the window each
	// year (the year written is ignored).
	Start     string `json:"start,omitempty"`
	End       string `json:"end,omitempty"`
	EveryYear bool   `json:"every_year,omitempty"`

	// From and Until are Start and End read, filled in by Validate (zero
	// when not set).
	From, Until time.Time `json:"-"`
}

// EventTimeLayout is how event dates are written in the settings.
const EventTimeLayout = "2006-01-02 15:04"

// Battles changes the game's battle tables: what enemies drop and give,
// and the first clear rewards of areas. The game downloads the changed
// tables, so it shows and rolls the same drops the server checks.
type Battles struct {
	Enemies           []EnemyChange      `json:"enemies"`
	ItemSets          []ItemSet          `json:"item_sets"`
	FirstClearRewards []FirstClearReward `json:"first_clear_rewards"`
}

// EnemyChange changes one enemy; fields left out keep the game's value.
type EnemyChange struct {
	Enemy      int32  `json:"enemy"`
	Card       *int32 `json:"card,omitempty"`        // 0: drops no card
	CardChance *int32 `json:"card_chance,omitempty"` // same unit as the game table
	ItemSet    *int32 `json:"item_set,omitempty"`    // 0: drops no item
	ItemChance *int32 `json:"item_chance,omitempty"`
	Exp        *int32 `json:"exp,omitempty"`
	Bits       *int32 `json:"bits,omitempty"`
}

// ItemSet is the item an enemy drops at each rank, 1 to 10. Fewer than 10
// items repeat the last one for the higher ranks; 0 is nothing.
type ItemSet struct {
	ID    int32   `json:"id"`
	Items []int32 `json:"items"`
}

// FirstClearReward replaces the rewards of an area won the first time
// (each week again on the Daily island).
type FirstClearReward struct {
	Area    int32   `json:"area"`
	Rewards []Prize `json:"rewards"`
}

// Gift is a present every save receives once in its gift box.
type Gift struct {
	ID     int    `json:"id"`
	What   string `json:"what"`   // "coin", "bits", "friend_points", "item" or "card"
	Number int64  `json:"number"` // the item or card number; unused otherwise
	Count  int64  `json:"count"`
}

// Mission is one goal on the missions screen.
type Mission struct {
	ID          int    `json:"id"`   // 1 to 2047, used once
	Goal        string `json:"goal"` // one of MissionGoals
	Target      int64  `json:"target"`
	Rarity      int64  `json:"rarity,omitempty"`  // rarity_team_win: card stars minus one (0 to 9)
	Friends     string `json:"friends,omitempty"` // friends: "in_game" or "social"
	Description string `json:"description"`
	Reward      Prize  `json:"reward"`
}

// Tower is the endless tower: tiers of four battles against stronger and
// stronger enemies.
type Tower struct {
	Open            bool         `json:"open"`
	Name            string       `json:"name"`
	Caption         string       `json:"caption"`
	MinimumLevel    int64        `json:"minimum_level"`
	Tiers           int64        `json:"tiers"`
	StatStepPercent int64        `json:"stat_step_percent"`
	PrizeBits       int64        `json:"prize_bits"`
	PrizeCoins      int64        `json:"prize_coins"`
	PrizeOverrides  []TowerPrize `json:"prize_overrides"`
	Enemies         []int64      `json:"enemies"`
}

// Friends are the computer-made players offered as helpers before each
// battle; the player can keep some of them as friends.
type Friends struct {
	MaxFriends  int       `json:"max_friends"`
	Suggestions int       `json:"suggestions"`
	Companion   Companion `json:"companion"`
	Cards       []int64   `json:"cards"`
}

// PvP is the arena: fights against made players for points, in weekly
// seasons with prizes at point marks.
type PvP struct {
	Open         bool          `json:"open"`
	Name         string        `json:"name"`
	Caption      string        `json:"caption"`
	MinimumLevel int64         `json:"minimum_level"`
	WinPoints    int64         `json:"win_points"`
	LossPoints   int64         `json:"loss_points"`
	FriendlyBits int64         `json:"friendly_bits"`
	Seasons      [][]PvPReward `json:"seasons"`
}

// PvPReward is what reaching some points in a season gives.
type PvPReward struct {
	Points int64   `json:"points"`
	Prizes []Prize `json:"prizes"`
}

// ShopProduct is one product of the item shop: a single item ("item" and
// "count") or a pack ("contents"). Products of the game's own shop table
// take what is left out (item, count, price, name) from it.
type ShopProduct struct {
	ID       int32   `json:"id"`
	Item     int32   `json:"item,omitempty"`
	Count    int32   `json:"count,omitempty"`
	Price    *int32  `json:"price,omitempty"`
	Name     string  `json:"name,omitempty"`
	Caption  string  `json:"caption,omitempty"`
	Image    int32   `json:"image,omitempty"`
	Contents []Prize `json:"contents,omitempty"`
}

// Companion is the helper always offered first until kept as a friend.
// The first card of its team leads (and helps in battles); the whole team
// fights in friendly arena fights.
type Companion struct {
	Name  string          `json:"name"`
	Level int64           `json:"level"` // the player level shown
	Team  []CompanionCard `json:"team"`
}

// CompanionCard is one card of the companion's team.
type CompanionCard struct {
	Card  int64 `json:"card"`
	Level int64 `json:"level"` // 0 means the card's highest level
}

// TowerPrize replaces the prize of one tier.
type TowerPrize struct {
	Tier  int64 `json:"tier"`
	Bits  int64 `json:"bits"`
	Coins int64 `json:"coins"`
}

// Training is the training zone: cards left in a slot gain experience
// over time.
type Training struct {
	Open           bool  `json:"open"`
	Slots          int   `json:"slots"`
	UnlockLevel    int64 `json:"unlock_level"`
	SecondsPerStep int64 `json:"seconds_per_step"`
	ExpPerStep     int64 `json:"exp_per_step"`
	MaxLevel       int64 `json:"max_level"`
}

// GearSpin is the prize wheel on the home screen.
type GearSpin struct {
	Open          bool         `json:"open"`
	FreeEveryHour int64        `json:"free_every_hours"`
	PaidFirstBits int64        `json:"paid_first_bits"` // 0 = no paid spins while waiting
	PaidStepBits  int64        `json:"paid_step_bits"`
	Prizes        []WheelPrize `json:"prizes"`
}

// WheelPrize is one slot of the wheel and how often it comes up.
type WheelPrize struct {
	Prize
	Weight int64 `json:"weight"`
}

// Prize is a reward: what, the item or card number, and how many. For a
// card, Instead is given when the card is not in the game tables (for
// example a card added only by a table override).
type Prize struct {
	What    string `json:"what"`
	Number  int64  `json:"number,omitempty"`
	Count   int64  `json:"count"`
	Instead *Prize `json:"instead,omitempty"`
}

// MissionGoals are the goals the server counts.
var MissionGoals = map[string]string{
	"level":             "player level",
	"album":             "cards in the album",
	"rarity_team_win":   "battles won with five different cards of one rarity",
	"friends":           "friends kept",
	"hard_drives_used":  "hard drives used",
	"premium_egg_cards": "cards from eggs paid with premium currency",
	"flash_events":      "flash events completed (none exist yet)",
	"race_events":       "race events completed (none exist yet)",
	"daily_island":      "days with all battles of a Daily island quest won",
	"tower_tier":        "highest tower tier (no tower yet)",
}

// GiftTypes are the game's numbers for each kind of present.
var GiftTypes = map[string]int64{"card": 1, "item": 2, "bits": 3, "friend_points": 4, "coin": 7}

// Egg is one egg (the game calls them "gasha") on sale.
type Egg struct {
	ID      int                `json:"id"`
	Name    string             `json:"name"`
	Caption string             `json:"caption"`
	Picture int                `json:"picture"`
	PayWith string             `json:"pay_with"` // "coin", "friend_points" or "item:<number>"
	Chances map[string]float64 `json:"star_chance_percent"`
	Cards   []int64            `json:"cards"` // optional: only these cards
	Packs   []EggPack          `json:"packs"`
}

// EggPack is one way to buy an egg: so many cards (plus bonus cards) for a price.
type EggPack struct {
	Cards int `json:"cards"`
	Bonus int `json:"bonus"`
	Price int `json:"price"`
}

// PayItem is the item an egg costs, or 0 when it costs coins or friend points.
func (e Egg) PayItem() int64 {
	var n int64
	if _, err := fmt.Sscanf(e.PayWith, "item:%d", &n); err != nil {
		return 0
	}
	return n
}

// StarChances turns the star keys into numbers.
func (e Egg) StarChances() map[int]float64 {
	out := map[int]float64{}
	for k, v := range e.Chances {
		var star int
		fmt.Sscanf(k, "%d", &star)
		out[star] = v
	}
	return out
}

// Load reads and checks a settings file.
func Load(name string) (*Config, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse reads and checks settings from memory. Settings missing from the
// file keep their default values.
func Parse(data []byte) (*Config, error) {
	var c Config
	if err := decode(defaultFile, &c); err != nil {
		return nil, fmt.Errorf("built-in defaults are broken: %w", err)
	}
	if err := decode(data, &c); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Text is a change to one of the game's texts.
type Text struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// movedSettings are settings of earlier versions and where they went.
var movedSettings = map[string]string{
	"shop_products": `now "shop": {"products": [...]}, where each product is {"id": number}`,
}

func decode(data []byte, c *Config) error {
	clean, err := StripNotes(data)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(clean))
	dec.DisallowUnknownFields()
	if err := dec.Decode(c); err != nil {
		return explain(clean, err)
	}
	return nil
}

// Validate checks every value and fills in derived fields.
func (c *Config) Validate() error {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if net.ParseIP(c.Server.Address) == nil {
		add(`server.address must be an IP address like "0.0.0.0" or "127.0.0.1", not %q`, c.Server.Address)
	}
	if c.Server.Port < 1024 || c.Server.Port > 65535 {
		add("server.port must be between 1024 and 65535, not %d", c.Server.Port)
	}
	if strings.TrimSpace(c.Folders.Save) == "" {
		add("folders.save cannot be empty")
	}
	if strings.TrimSpace(c.Folders.GameFiles) == "" {
		add("folders.game_files cannot be empty")
	}
	switch zone := c.Time.Zone; zone {
	case "", "local":
		c.Location = time.Local
	default:
		loc, err := time.LoadLocation(zone)
		if err != nil {
			add(`time.zone %q is not a known time zone (try "local" or a name like "America/Sao_Paulo")`, zone)
		}
		c.Location = loc
	}
	checkRange := func(name string, v, lo, hi float64) {
		if v < lo || v > hi {
			add("%s must be between %g and %g, not %g", name, lo, hi, v)
		}
	}
	checkRange("rewards.bits_multiplier", c.Rewards.BitsMultiplier, 0.5, 10)
	checkRange("rewards.exp_multiplier", c.Rewards.ExpMultiplier, 0.5, 10)
	if n := len([]rune(c.Player.DefaultName)); n > 12 {
		add("player.default_name must have at most 12 characters")
	}
	checkInt := func(name string, v, lo, hi int) {
		if v < lo || v > hi {
			add("%s must be between %d and %d, not %d", name, lo, hi, v)
		}
	}
	checkInt("economy.energy_seconds_per_point", c.Economy.EnergySecondsPerPoint, 10, 3600)
	checkInt("economy.max_box_slots", c.Economy.MaxBoxSlots, 250, 2000)
	checkInt("economy.starting_box_slots", c.Economy.StartingBoxSlots, 10, max(250, c.Economy.MaxBoxSlots))
	checkInt("economy.limit_break_bits", c.Economy.LimitBreakBits, 0, 1000000)
	checkInt("economy.friend_points_per_battle", c.Economy.FriendPointsPerBattle, 0, 100000)
	seen := map[int32]bool{}
	for i, p := range c.Shop.Products {
		where := fmt.Sprintf("shop.products[%d]", i)
		if p.ID <= 0 || p.ID > 99999 || seen[p.ID] {
			add("%s.id must be a product number from 1 to 99999 used once, not %d", where, p.ID)
		}
		seen[p.ID] = true
		if p.Price != nil && (*p.Price < 0 || *p.Price > 1000000) {
			add("%s.price must be from 0 to 1000000", where)
		}
		if p.Item < 0 || p.Count < 0 || p.Count > 1000 || p.Image < 0 || (p.Item > 0) != (p.Count > 0) {
			add("%s.item and count go together (count up to 1000)", where)
		}
		if len(p.Contents) > 0 && p.Item > 0 {
			add("%s has both an item and contents; a pack only has contents", where)
		}
		cards := int32(0)
		for k, g := range p.Contents {
			if (g.What != "card" && g.What != "item") || g.Number <= 0 || g.Count < 1 || g.Count > 1000 {
				add(`%s.contents[%d] must be a "card" or an "item" with a number and a count from 1 to 1000`, where, k)
			}
			if g.What == "card" {
				cards += int32(g.Count)
			}
		}
		if cards > 30 {
			add("%s gives more than 30 cards", where)
		}
	}
	eggIDs := map[int]bool{}
	for i, e := range c.Eggs {
		where := fmt.Sprintf("eggs[%d]", i)
		if e.ID <= 0 || e.ID == 4 || eggIDs[e.ID] {
			add("%s.id must be a positive number used once (4 is the tutorial egg), not %d", where, e.ID)
		}
		eggIDs[e.ID] = true
		if strings.TrimSpace(e.Name) == "" {
			add("%s.name cannot be empty", where)
		}
		if e.PayWith != "coin" && e.PayWith != "friend_points" && e.PayItem() <= 0 {
			add(`%s.pay_with must be "coin", "friend_points" or "item:<number>", not %q`, where, e.PayWith)
		}
		if len(e.Packs) < 1 || len(e.Packs) > 3 {
			add("%s.packs must list 1 to 3 packs", where)
		}
		for _, p := range e.Packs {
			if p.Cards < 1 || p.Bonus < 0 || p.Cards+p.Bonus > 30 || p.Price < 0 {
				add("%s.packs: each pack needs 1 or more cards, at most 30 with the bonus, and a price of 0 or more", where)
			}
		}
		total := 0.0
		for k, v := range e.Chances {
			star := 0
			if _, err := fmt.Sscanf(k, "%d", &star); err != nil || star < 1 || star > 10 || v < 0 {
				add("%s.star_chance_percent: stars go from \"1\" to \"10\" with chances of 0 or more (problem: %q)", where, k)
			}
			total += v
		}
		if total <= 0 {
			add("%s.star_chance_percent must give some star a chance", where)
		}
	}
	if c.DailyLogin.Calendar < 1 || c.DailyLogin.Calendar > 1000 {
		add("daily_login.calendar must be a calendar number from the game files (1 to 1000), not %d", c.DailyLogin.Calendar)
	}
	if c.DailyLogin.PremiumMultiplier < 1 || c.DailyLogin.PremiumMultiplier > 100 {
		add("daily_login.premium_multiplier must be from 1 to 100, not %d", c.DailyLogin.PremiumMultiplier)
	}
	if a := c.App.Address; a != "" {
		u, err := url.Parse(a)
		if err != nil || u.Scheme != "http" || u.Hostname() == "" || len(u.Hostname()) > 63 || u.Port() == "" || a != "http://"+u.Host {
			add(`app.address must look like "http://192.168.0.20:18080", not %q`, a)
		}
	}
	changed := map[string]bool{}
	for i, t := range c.Texts {
		if t.From == "" || changed[t.From] {
			add("texts[%d].from must be a text of the game used once, not %q", i, t.From)
		}
		changed[t.From] = true
		if err := texts.Check(t.From, t.To); err != nil {
			add("texts[%d]: %v", i, err)
		}
	}
	eventIDs := map[int32]bool{}
	for i, e := range c.Events.Quests {
		where := fmt.Sprintf("events.quests[%d]", i)
		if e.Quest <= 0 || eventIDs[e.Quest] {
			add("%s.quest must be a quest number used once, not %d", where, e.Quest)
		}
		eventIDs[e.Quest] = true
		if e.Page != 0 && (e.Page < 20 || e.Page > 29) {
			add("%s.page must be 0 (the events page) or 20 to 29 (pages opened by its portals), not %d", where, e.Page)
		}
		e.From, e.Until = time.Time{}, time.Time{}
		for _, d := range []struct {
			name, text string
			to         *time.Time
		}{{"start", e.Start, &e.From}, {"end", e.End, &e.Until}} {
			if d.text == "" {
				continue
			}
			loc := c.Location
			if loc == nil {
				loc = time.UTC
			}
			t, err := time.ParseInLocation(EventTimeLayout, d.text, loc)
			if err != nil {
				add(`%s.%s must be a date and time like "2026-12-24 18:00", not %q`, where, d.name, d.text)
				continue
			}
			*d.to = t
		}
		if e.EveryYear && (e.Start == "" || e.End == "") {
			add("%s.every_year needs both start and end", where)
		}
		if !e.From.IsZero() && !e.Until.IsZero() && !e.Until.After(e.From) && !e.EveryYear {
			add("%s.end must come after start", where)
		}
		if e.EveryYear && !e.From.IsZero() && !e.Until.IsZero() && e.Until.Sub(e.From) > 365*24*time.Hour {
			add("%s: a window repeated every year must be shorter than a year", where)
		}
		c.Events.Quests[i] = e
	}
	enemyIDs, setIDs, areaIDs := map[int32]bool{}, map[int32]bool{}, map[int32]bool{}
	for i, e := range c.Battles.Enemies {
		where := fmt.Sprintf("battles.enemies[%d]", i)
		if e.Enemy <= 0 || enemyIDs[e.Enemy] {
			add("%s.enemy must be an enemy number used once, not %d", where, e.Enemy)
		}
		enemyIDs[e.Enemy] = true
		for _, f := range []struct {
			name string
			v    *int32
			max  int32
		}{{"card", e.Card, 1 << 30}, {"card_chance", e.CardChance, 1000000}, {"item_set", e.ItemSet, 1 << 30},
			{"item_chance", e.ItemChance, 1000000}, {"exp", e.Exp, 10000000}, {"bits", e.Bits, 10000000}} {
			if f.v != nil && (*f.v < 0 || *f.v > f.max) {
				add("%s.%s must be from 0 to %d, not %d", where, f.name, f.max, *f.v)
			}
		}
	}
	for i, s := range c.Battles.ItemSets {
		where := fmt.Sprintf("battles.item_sets[%d]", i)
		if s.ID <= 0 || setIDs[s.ID] {
			add("%s.id must be a number used once, not %d", where, s.ID)
		}
		setIDs[s.ID] = true
		if len(s.Items) < 1 || len(s.Items) > 10 {
			add("%s.items needs 1 to 10 items (one for each rank)", where)
		}
		for _, it := range s.Items {
			if it < 0 {
				add("%s.items cannot have negative numbers", where)
			}
		}
	}
	missionIDs := map[int]bool{}
	for i, m := range c.Missions {
		where := fmt.Sprintf("missions[%d]", i)
		if m.ID < 1 || m.ID > 2047 || missionIDs[m.ID] {
			add("%s.id must be a number from 1 to 2047 used once, not %d", where, m.ID)
		}
		missionIDs[m.ID] = true
		if _, ok := MissionGoals[m.Goal]; !ok {
			add("%s.goal %q is not one the server counts", where, m.Goal)
		}
		if m.Target < 1 {
			add("%s.target must be at least 1", where)
		}
		if m.Goal == "rarity_team_win" && (m.Rarity < 0 || m.Rarity > 9) {
			add("%s.rarity must be from 0 to 9", where)
		}
		if m.Goal == "friends" && m.Friends != "in_game" && m.Friends != "social" {
			add(`%s.friends must be "in_game" or "social"`, where)
		}
		if m.Description == "" {
			add("%s.description is empty", where)
		}
		if _, ok := GiftTypes[m.Reward.What]; !ok || m.Reward.Count < 1 || ((m.Reward.What == "item" || m.Reward.What == "card") && m.Reward.Number <= 0) {
			add(`%s.reward needs a known "what", a count and, for items and cards, a number`, where)
		}
		if in := m.Reward.Instead; in != nil {
			if _, ok := GiftTypes[in.What]; !ok || in.Count < 1 || in.What == "card" || in.Instead != nil || (in.What == "item" && in.Number <= 0) {
				add(`%s.reward.instead must be a currency or an item with a count`, where)
			}
		}
	}
	{
		f := c.Friends
		checkInt("friends.max_friends", f.MaxFriends, 1, 100)
		checkInt("friends.suggestions", f.Suggestions, 1, 10)
		if n := len([]rune(f.Companion.Name)); n == 0 || n > 20 {
			add("friends.companion.name must have 1 to 20 characters")
		}
		if f.Companion.Level < 0 || f.Companion.Level > 999 {
			add("friends.companion.level must be from 0 to 999")
		}
		if n := len(f.Companion.Team); n < 1 || n > 5 {
			add("friends.companion.team needs 1 to 5 cards")
		}
		for i, c := range f.Companion.Team {
			if c.Card <= 0 || c.Level < 0 || c.Level > 999 {
				add("friends.companion.team[%d] needs a card number and a level from 0 to 999", i)
			}
		}
		if len(f.Cards) == 0 {
			add("friends.cards needs at least one card")
		}
	}
	checkPrize := func(where string, g Prize) {
		if _, ok := GiftTypes[g.What]; !ok || g.Count < 1 || g.Count > 1000000 || (g.What == "card" && g.Count > 30) ||
			((g.What == "item" || g.What == "card") && g.Number <= 0) {
			add(`%s needs a known "what", a count from 1 to 1000000 (cards: up to 30) and, for items and cards, a number`, where)
		}
		if in := g.Instead; in != nil {
			if _, ok := GiftTypes[in.What]; !ok || in.Count < 1 || in.What == "card" || in.Instead != nil || (in.What == "item" && in.Number <= 0) {
				add(`%s.instead must be a currency or an item with a count`, where)
			}
		}
	}
	for i, r := range c.Battles.FirstClearRewards {
		where := fmt.Sprintf("battles.first_clear_rewards[%d]", i)
		if r.Area <= 0 || areaIDs[r.Area] {
			add("%s.area must be an area number used once, not %d", where, r.Area)
		}
		areaIDs[r.Area] = true
		if len(r.Rewards) > 10 {
			add("%s.rewards can have up to 10 rewards", where)
		}
		for k, g := range r.Rewards {
			checkPrize(fmt.Sprintf("%s.rewards[%d]", where, k), g)
			if g.Instead != nil {
				add("%s.rewards[%d]: \"instead\" is not used here; a missing card or item stops the start", where, k)
			}
		}
	}
	if p := c.PvP; p.Open {
		if p.Name == "" || p.Caption == "" || p.MinimumLevel < 1 {
			add("pvp.name and pvp.caption cannot be empty and pvp.minimum_level must be at least 1")
		}
		if p.WinPoints < 0 || p.LossPoints < 0 || p.FriendlyBits < 0 || p.WinPoints > 100000 || p.LossPoints > 100000 || p.FriendlyBits > 1000000 {
			add("pvp.win_points and pvp.loss_points must be from 0 to 100000 and pvp.friendly_bits from 0 to 1000000")
		}
		if len(p.Seasons) == 0 {
			add("pvp.seasons needs at least one season")
		}
		for i, season := range p.Seasons {
			last := int64(0)
			for j, r := range season {
				where := fmt.Sprintf("pvp.seasons[%d][%d]", i, j)
				if r.Points <= last {
					add("%s.points must be above the mark before it", where)
				}
				last = r.Points
				for k, g := range r.Prizes {
					checkPrize(fmt.Sprintf("%s.prizes[%d]", where, k), g)
				}
			}
		}
	}
	if w := c.Tower; w.Open {
		if w.Name == "" || w.Caption == "" {
			add("tower.name and tower.caption cannot be empty")
		}
		if w.MinimumLevel < 1 || w.Tiers < 1 || w.Tiers > 50 {
			add("tower.minimum_level must be at least 1 and tower.tiers from 1 to 50")
		}
		if w.StatStepPercent < 0 || w.StatStepPercent > 1000 || w.PrizeBits < 0 || w.PrizeCoins < 0 || w.PrizeBits > 1000000 || w.PrizeCoins > 1000000 {
			add("tower.stat_step_percent must be from 0 to 1000 and the prizes from 0 to 1000000")
		}
		if len(w.Enemies) == 0 {
			add("tower.enemies needs at least one card number")
		}
		seenTier := map[int64]bool{}
		for i, p := range w.PrizeOverrides {
			if p.Tier < 1 || p.Tier > w.Tiers || seenTier[p.Tier] || p.Bits < 0 || p.Coins < 0 || p.Bits > 1000000 || p.Coins > 1000000 {
				add("tower.prize_overrides[%d] needs a tier from 1 to tower.tiers, used once, and prizes from 0 to 1000000", i)
			}
			seenTier[p.Tier] = true
		}
	}
	if t := c.Training; t.Open {
		if t.Slots < 1 || t.Slots > 3 {
			add("training.slots must be from 1 to 3")
		}
		if t.UnlockLevel < 1 || t.SecondsPerStep < 1 || t.ExpPerStep < 1 || t.MaxLevel < 2 {
			add("training needs unlock_level, seconds_per_step and exp_per_step of at least 1 and max_level of at least 2")
		}
	}
	if g := c.GearSpin; g.Open {
		if g.FreeEveryHour < 1 || g.FreeEveryHour > 168 {
			add("gear_spin.free_every_hours must be from 1 to 168")
		}
		if g.PaidFirstBits < 0 || g.PaidStepBits < 0 || g.PaidFirstBits > 1000000 || g.PaidStepBits > 1000000 {
			add("gear_spin paid spin prices must be from 0 to 1000000")
		}
		if len(g.Prizes) < 1 || len(g.Prizes) > 12 {
			add("gear_spin.prizes must have 1 to 12 slots (the wheel shows 12)")
		}
		for i, p := range g.Prizes {
			if _, ok := GiftTypes[p.What]; !ok || p.Count < 1 || p.Weight < 1 || ((p.What == "item" || p.What == "card") && p.Number <= 0) {
				add(`gear_spin.prizes[%d] needs a known "what", a count, a weight of at least 1 and, for items and cards, a number`, i)
			}
		}
	}
	giftIDs := map[int]bool{}
	for i, g := range c.Gifts {
		where := fmt.Sprintf("gifts[%d]", i)
		if g.ID <= 0 || g.ID >= 1000000 || giftIDs[g.ID] {
			add("%s.id must be a number from 1 to 999999 used once, not %d", where, g.ID)
		}
		giftIDs[g.ID] = true
		if _, ok := GiftTypes[g.What]; !ok {
			add(`%s.what must be "coin", "bits", "friend_points", "item" or "card", not %q`, where, g.What)
		}
		if (g.What == "item" || g.What == "card") && g.Number <= 0 {
			add("%s.number must name the item or card", where)
		}
		if g.Count < 1 || g.Count > 1000000 || (g.What == "card" && g.Count > 30) {
			add("%s.count must be from 1 to 1000000 (cards: up to 30)", where)
		}
	}
	switch c.UnknownCalls.Mode {
	case "answer_empty", "refuse":
	default:
		add(`unknown_calls.mode must be "answer_empty" or "refuse", not %q`, c.UnknownCalls.Mode)
	}
	if len(problems) > 0 {
		return errors.New("settings need fixing:\n  - " + strings.Join(problems, "\n  - "))
	}
	return nil
}

// StripNotes turns JSONC into plain JSON: it removes // and /* */ notes and
// commas right before } or ], and leaves text inside quotes untouched.
// Line breaks are kept so error positions still match the original file.
func StripNotes(src []byte) ([]byte, error) {
	out := make([]byte, 0, len(src))
	inString, escaped := false, false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inString {
			out = append(out, ch)
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch {
		case ch == '"':
			inString = true
			out = append(out, ch)
		case ch == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				out = append(out, '\n')
			}
		case ch == '/' && i+1 < len(src) && src[i+1] == '*':
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				return nil, errors.New("a /* note is never closed with */")
			}
			for _, c := range src[i : i+2+end+2] {
				if c == '\n' {
					out = append(out, '\n')
				}
			}
			i += 2 + end + 1
		default:
			out = append(out, ch)
		}
	}
	if inString {
		return nil, errors.New("a quoted text is never closed")
	}
	return dropTrailingCommas(out), nil
}

func dropTrailingCommas(src []byte) []byte {
	out := make([]byte, 0, len(src))
	inString, escaped := false, false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			out = append(out, ch)
			continue
		}
		if ch == '"' {
			inString = true
		}
		if ch == ',' {
			j := i + 1
			for j < len(src) && (src[j] == ' ' || src[j] == '\t' || src[j] == '\r' || src[j] == '\n') {
				j++
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue
			}
		}
		out = append(out, ch)
	}
	return out
}

// explain turns a JSON error into a message with a line number.
func explain(data []byte, err error) error {
	var syntax *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		return fmt.Errorf("line %d: %v", lineOf(data, syntax.Offset), syntax)
	case errors.As(err, &typeErr):
		return fmt.Errorf("line %d: %s should be a %s", lineOf(data, typeErr.Offset), typeErr.Field, typeErr.Type)
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		field := strings.TrimPrefix(err.Error(), "json: unknown field ")
		if moved, ok := movedSettings[strings.Trim(field, `"`)]; ok {
			return fmt.Errorf("setting %s has moved: %s (see docs/configuration.md)", field, moved)
		}
		return fmt.Errorf("unknown setting %s (check the spelling)", field)
	}
	return err
}

func lineOf(data []byte, offset int64) int {
	if offset > int64(len(data)) {
		offset = int64(len(data))
	}
	return bytes.Count(data[:offset], []byte("\n")) + 1
}
