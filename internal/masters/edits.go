package masters

import (
	"fmt"
	"maps"
	"slices"

	"revival/internal/tbl"
)

// EnemyEdit changes one enemy of enemy_param.tbl; nil keeps the value.
type EnemyEdit struct {
	Enemy                                            int32
	Card, CardChance, ItemSet, ItemChance, Exp, Bits *int32
}

// RewardEdit is one first clear reward: type (1 card, 2 item, 3 Bits,
// 4 friend points, 7 premium currency), object and count.
type RewardEdit struct{ Type, Object, Count int32 }

// TableEdits are changes from the settings, made to the tables before the
// server reads them and the game downloads them.
type TableEdits struct {
	Enemies  []EnemyEdit
	ItemSets map[int32][10]int32
	Rewards  map[int32][]RewardEdit // area -> its new first clear rewards
}

// Positions in enemy_param.tbl (after enemyBase, one every 4 bytes).
const (
	enemyExp        = enemyBase + 4*7
	enemyBits       = enemyBase + 4*8
	enemyCard       = enemyBase + 4*10
	enemyCardChance = enemyBase + 4*11
	enemyItemSet    = enemyBase + 4*12
	enemyItemChance = enemyBase + 4*13
)

// EditTables applies the edits to tables, checking every number against
// the game files.
func EditTables(tables map[string][]byte, e TableEdits) error {
	if len(e.Enemies) == 0 && len(e.ItemSets) == 0 && len(e.Rewards) == 0 {
		return nil
	}
	open := func(name string, min int) (*tbl.Table, error) {
		t, err := tbl.Read(tables[name])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if len(t.Rows) == 0 || t.Stride < min {
			return nil, fmt.Errorf("%s is empty or smaller than expected", name)
		}
		return t, nil
	}
	ids := func(t *tbl.Table) map[int32]bool {
		out := map[int32]bool{}
		for _, r := range t.Rows {
			out[tbl.Int(r, 0)] = true
		}
		return out
	}
	cardT, err := open("card.tbl", 4)
	if err != nil {
		return err
	}
	itemT, err := open("item.tbl", 4)
	if err != nil {
		return err
	}
	cards, items := ids(cardT), ids(itemT)

	sets, err := open("enemy_dropset.tbl", 44)
	if err != nil {
		return err
	}
	known := ids(sets)
	for _, id := range slices.Sorted(maps.Keys(e.ItemSets)) {
		list := e.ItemSets[id]
		for _, it := range list {
			if it != 0 && !items[it] {
				return fmt.Errorf("item set %d: item %d is not in the game files", id, it)
			}
		}
		var row []byte
		for _, r := range sets.Rows {
			if tbl.Int(r, 0) == id {
				row = r
			}
		}
		if row == nil {
			row = make([]byte, sets.Stride)
			tbl.SetInt(row, 0, id)
			sets.Rows = append(sets.Rows, row)
			known[id] = true
		}
		for i, it := range list {
			tbl.SetInt(row, 4+4*i, it)
		}
	}
	tables["enemy_dropset.tbl"] = sets.Bytes()

	if len(e.Enemies) > 0 {
		enemies, err := open("enemy_param.tbl", enemyItemChance+4)
		if err != nil {
			return err
		}
		rows := map[int32][]byte{}
		for _, r := range enemies.Rows {
			rows[tbl.Int(r, 0)] = r
		}
		for _, ed := range e.Enemies {
			row := rows[ed.Enemy]
			if row == nil {
				return fmt.Errorf("enemy %d is not in the game files", ed.Enemy)
			}
			if ed.Card != nil && *ed.Card != 0 && !cards[*ed.Card] {
				return fmt.Errorf("enemy %d: card %d is not in the game files", ed.Enemy, *ed.Card)
			}
			if ed.ItemSet != nil && *ed.ItemSet != 0 && !known[*ed.ItemSet] {
				return fmt.Errorf("enemy %d: item set %d is neither in the game files nor in battles.item_sets", ed.Enemy, *ed.ItemSet)
			}
			for _, f := range []struct {
				at int
				v  *int32
			}{{enemyCard, ed.Card}, {enemyCardChance, ed.CardChance}, {enemyItemSet, ed.ItemSet},
				{enemyItemChance, ed.ItemChance}, {enemyExp, ed.Exp}, {enemyBits, ed.Bits}} {
				if f.v != nil {
					tbl.SetInt(row, f.at, *f.v)
				}
			}
		}
		tables["enemy_param.tbl"] = enemies.Bytes()
	}

	if len(e.Rewards) > 0 {
		areaT, err := open("quest_area.tbl", 4)
		if err != nil {
			return err
		}
		areas := ids(areaT)
		rewards, err := open("quest_reward.tbl", rewardDeleted+1)
		if err != nil {
			return err
		}
		next := int32(0)
		var kept [][]byte
		for _, r := range rewards.Rows {
			next = max(next, tbl.Int(r, 0))
			if _, replaced := e.Rewards[tbl.Int(r, 4)]; !replaced {
				kept = append(kept, r)
			}
		}
		for _, area := range slices.Sorted(maps.Keys(e.Rewards)) {
			list := e.Rewards[area]
			if !areas[area] {
				return fmt.Errorf("first clear rewards: area %d is not in the game files", area)
			}
			for _, rw := range list {
				if (rw.Type == 1 && !cards[rw.Object]) || (rw.Type == 2 && !items[rw.Object]) {
					return fmt.Errorf("first clear rewards of area %d: %s %d is not in the game files",
						area, map[int32]string{1: "card", 2: "item"}[rw.Type], rw.Object)
				}
				next++
				row := make([]byte, rewards.Stride)
				tbl.SetInt(row, 0, next)
				tbl.SetInt(row, 4, area)
				tbl.SetInt(row, 8, rw.Type)
				tbl.SetInt(row, 12, rw.Object)
				tbl.SetInt(row, 16, rw.Count)
				kept = append(kept, row)
			}
		}
		rewards.Rows = kept
		tables["quest_reward.tbl"] = rewards.Bytes()
	}
	return nil
}
