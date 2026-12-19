package masters

import (
	"fmt"
	"sort"

	"revival/internal/tbl"
)

// Battles holds what the server needs from the game files to check a battle:
// which enemies each area can field, what each enemy gives, and how the
// story areas follow one another.
type Battles struct {
	areas    map[int32]Area
	story    []int32                      // story area ids in play order
	auto     map[int32]bool               // quests that allow auto battle
	daily    map[int32]bool               // the Daily island quests
	sets     map[int32]map[int32]roundSet // area -> round (-1 = any round) -> enemy group
	groups   map[int32][]groupMember      // enemy group -> members
	enemies  map[int32]enemy              // enemy id -> rewards
	dropsets map[int32][10]int32          // drop set -> item id per rank 1..10
	ranks    map[[2]int32]rank            // (rank type, rank) -> multipliers
	rewards  map[int32][]Reward           // area -> first clear rewards
	levels   []Level                      // player levels, ascending
	params   map[int64]LevelParams        // player level -> limits
}

// Area is one battle on the map.
type Area struct {
	ID, QuestID int32
	Rounds      int32
	Energy      int32 // energy a battle here costs
}

// Reward is one first clear reward of an area. Type: 1 card, 2 item,
// 3 Bits, 4 friend points, 7 premium currency (the game's "coin").
type Reward struct {
	Type, ObjectID, Count int32
}

// Level is one row of the player level table.
type Level struct {
	Level, TotalExp int64 // TotalExp is the experience needed to reach Level
}

// LevelParams are the player's limits at one level.
type LevelParams struct {
	MaxEnergy, MaxFriends int64
}

type roundSet struct {
	group              int32
	rankMin, rankMax   int32
	countMin, countMax int32
}

type groupMember struct {
	enemy, bossFlag, itemRate int32
}

type enemy struct {
	rankType, exp, bits, image, card, cardRate, dropset, itemRate int32
}

type rank struct {
	exp, bits, card, item int32 // multipliers, 10000 = x1
}

// Field positions (see docs/data-formats.md).
const (
	rewardDeleted = 0x14 // quest_reward.tbl: 1 = removed
	questType     = 0x408
	// questTypeDaily marks the Daily island quests (same as bundle.QuestTypeDaily).
	questTypeDaily = 10
	questPage      = 0x428
	questAuto      = 0x43C // 1 = auto battle allowed in cleared areas

	areaQuest  = 0x04
	areaRounds = 0xC10
	areaEnergy = 0xC14

	enemyBase = 0x68 // rank_type, size, hp, turns, attack, defence, attribute, exp, bit, image, card, card rate, drop set, item rate
)

// LoadBattles reads the battle tables. tables maps file names to their bytes.
func LoadBattles(tables map[string][]byte) (*Battles, error) {
	b := &Battles{
		areas: map[int32]Area{}, sets: map[int32]map[int32]roundSet{}, groups: map[int32][]groupMember{},
		enemies: map[int32]enemy{}, dropsets: map[int32][10]int32{}, ranks: map[[2]int32]rank{},
		rewards: map[int32][]Reward{}, params: map[int64]LevelParams{}, auto: map[int32]bool{}, daily: map[int32]bool{},
	}
	read := func(name string, minStride int) ([][]byte, error) {
		raw, ok := tables[name]
		if !ok {
			return nil, fmt.Errorf("%s is missing from the game files", name)
		}
		t, err := tbl.Read(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if len(t.Rows) > 0 && t.Stride < minStride {
			return nil, fmt.Errorf("%s records are %d bytes, smaller than expected", name, t.Stride)
		}
		return t.Rows, nil
	}

	rows, err := read("quest.tbl", questPage+4)
	if err != nil {
		return nil, err
	}
	storyQuest := map[int32]bool{}
	for _, r := range rows {
		if page := tbl.Int(r, questPage); tbl.Int(r, questType) == 0 && page >= 1 && page <= 9 {
			storyQuest[tbl.Int(r, 0)] = true
		}
		if tbl.Int(r, questType) == questTypeDaily && tbl.Int(r, questPage) == 0 {
			b.daily[tbl.Int(r, 0)] = true
		}
		if len(r) >= questAuto+4 && tbl.Int(r, questAuto) == 1 {
			b.auto[tbl.Int(r, 0)] = true
		}
	}
	if rows, err = read("quest_area.tbl", areaEnergy+4); err != nil {
		return nil, err
	}
	for _, r := range rows {
		a := Area{ID: tbl.Int(r, 0), QuestID: tbl.Int(r, areaQuest), Rounds: tbl.Int(r, areaRounds), Energy: tbl.Int(r, areaEnergy)}
		b.areas[a.ID] = a
		if storyQuest[a.QuestID] {
			b.story = append(b.story, a.ID)
		}
	}
	sort.Slice(b.story, func(i, j int) bool { return b.story[i] < b.story[j] })

	if rows, err = read("enemy_tableset.tbl", 32); err != nil {
		return nil, err
	}
	for _, r := range rows {
		area, round := tbl.Int(r, 4), tbl.Int(r, 8)
		if b.sets[area] == nil {
			b.sets[area] = map[int32]roundSet{}
		}
		b.sets[area][round] = roundSet{group: tbl.Int(r, 12), rankMin: tbl.Int(r, 16), rankMax: tbl.Int(r, 20),
			countMin: tbl.Int(r, 24), countMax: tbl.Int(r, 28)}
	}
	if rows, err = read("enemy_encount.tbl", 32); err != nil {
		return nil, err
	}
	for _, r := range rows {
		g := tbl.Int(r, 4)
		b.groups[g] = append(b.groups[g], groupMember{enemy: tbl.Int(r, 8), bossFlag: tbl.Int(r, 20), itemRate: tbl.Int(r, 28)})
	}
	if rows, err = read("enemy_param.tbl", enemyBase+14*4); err != nil {
		return nil, err
	}
	for _, r := range rows {
		f := func(i int) int32 { return tbl.Int(r, enemyBase+4*i) }
		b.enemies[tbl.Int(r, 0)] = enemy{rankType: f(0), exp: f(7), bits: f(8), image: f(9), card: f(10), cardRate: f(11), dropset: f(12), itemRate: f(13)}
	}
	if rows, err = read("enemy_dropset.tbl", 44); err != nil {
		return nil, err
	}
	for _, r := range rows {
		var items [10]int32
		for i := range items {
			items[i] = tbl.Int(r, 4+4*i)
		}
		b.dropsets[tbl.Int(r, 0)] = items
	}
	if rows, err = read("enemy_rankset.tbl", 44); err != nil {
		return nil, err
	}
	for _, r := range rows {
		b.ranks[[2]int32{tbl.Int(r, 4), tbl.Int(r, 8)}] = rank{exp: tbl.Int(r, 28), bits: tbl.Int(r, 32), card: tbl.Int(r, 36), item: tbl.Int(r, 40)}
	}
	if rows, err = read("quest_reward.tbl", 20); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if len(r) > rewardDeleted && r[rewardDeleted] != 0 {
			continue // a reward the game removed
		}
		area := tbl.Int(r, 4)
		b.rewards[area] = append(b.rewards[area], Reward{Type: tbl.Int(r, 8), ObjectID: tbl.Int(r, 12), Count: tbl.Int(r, 16)})
	}
	if rows, err = read("exp_table.tbl", 16); err != nil {
		return nil, err
	}
	for _, r := range rows {
		b.levels = append(b.levels, Level{Level: int64(tbl.Int(r, 4)), TotalExp: int64(tbl.Int(r, 12))})
	}
	sort.Slice(b.levels, func(i, j int) bool { return b.levels[i].Level < b.levels[j].Level })
	if len(b.levels) == 0 {
		return nil, fmt.Errorf("exp_table.tbl has no levels")
	}
	if rows, err = read("parameter_table.tbl", 16); err != nil {
		return nil, err
	}
	for _, r := range rows {
		b.params[int64(tbl.Int(r, 4))] = LevelParams{MaxEnergy: int64(tbl.Int(r, 8)), MaxFriends: int64(tbl.Int(r, 12))}
	}
	return b, nil
}

// Area finds a battle area.
func (b *Battles) Area(id int32) (Area, bool) {
	a, ok := b.areas[id]
	return a, ok
}

// FirstStoryArea is the tutorial battle, which the game plays without asking
// the server.
func (b *Battles) FirstStoryArea() int32 {
	if len(b.story) == 0 {
		return 0
	}
	return b.story[0]
}

// Unlocked says whether a story area can be played: it was cleared before,
// or the story area before it was.
func (b *Battles) Unlocked(id int32, cleared func(area int32) bool) bool {
	if cleared(id) {
		return true
	}
	for i, a := range b.story {
		if a == id {
			return i > 0 && cleared(b.story[i-1])
		}
	}
	return b.IsDaily(id) // the Daily island has no order: every battle is open
}

// IsDaily says whether an area belongs to the Daily island.
func (b *Battles) IsDaily(area int32) bool { return b.daily[b.areas[area].QuestID] }

// StoryQuests lists the story quests after the tutorial's, ascending.
func (b *Battles) StoryQuests() []int32 {
	seen := map[int32]bool{}
	var out []int32
	for i, area := range b.story {
		q := b.areas[area].QuestID
		if i == 0 || seen[q] || q == b.areas[b.story[0]].QuestID {
			continue
		}
		seen[q] = true
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// AllowAuto turns on auto battle for these quests (the data rule
// bundle.AutoBattle does the same for the game).
func (b *Battles) AllowAuto(quests []int32) {
	for _, q := range quests {
		b.auto[q] = true
	}
}

// AutoBattle says whether a quest allows auto battle. The original files
// allow it nowhere; it also needs a switch in the game's settings data.
func (b *Battles) AutoBattle(questID int32) bool { return b.auto[questID] }

// CanDropCard says whether an enemy can ever drop a card, and which.
func (b *Battles) CanDropCard(enemyID int32) (card int32, ok bool) {
	e, found := b.enemies[enemyID]
	if !found || e.card <= 0 || e.cardRate <= 0 {
		return 0, false
	}
	return e.card, true
}

// FirstClear lists the rewards for clearing an area the first time.
func (b *Battles) FirstClear(id int32) []Reward { return b.rewards[id] }

// LevelFor finds the player level for a total experience. ok is false past
// the end of the table.
func (b *Battles) LevelFor(total int64) (level int64, ok bool) {
	if total < 0 || total >= b.levels[len(b.levels)-1].TotalExp {
		return 0, false
	}
	level = b.levels[0].Level
	for _, l := range b.levels {
		if l.TotalExp <= total {
			level = l.Level
		}
	}
	return level, true
}

// MaxLevel is the highest player level: the table's last row only closes it.
func (b *Battles) MaxLevel() int64 {
	level, _ := b.LevelFor(b.levels[len(b.levels)-1].TotalExp - 1)
	return level
}

// ExpForLevel is the total experience with which a player level starts.
func (b *Battles) ExpForLevel(level int64) (int64, bool) {
	for _, l := range b.levels {
		if l.Level == level && level <= b.MaxLevel() {
			return l.TotalExp, true
		}
	}
	return 0, false
}

// Params gives the player's limits at a level.
func (b *Battles) Params(level int64) (LevelParams, bool) {
	p, ok := b.params[level]
	return p, ok
}

// AreasOf lists a quest's battle areas, ascending.
func (b *Battles) AreasOf(quest int32) []int32 {
	var out []int32
	for id, a := range b.areas {
		if a.QuestID == quest {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
