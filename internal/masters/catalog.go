package masters

import (
	"fmt"
	"sort"

	"revival/internal/tbl"
)

// CardEntry is one card of the card table, for the catalog.
type CardEntry struct {
	ID, Type, Stars, Attribute, Image, Album, LevelLimit int32
	HP, Attack, Speed, Defense, Support                  int32
	Name                                                 string
}

// ItemEntry is one item of the item table, for the catalog.
type ItemEntry struct {
	ID, Image     int32
	Name, Caption string
}

// CardCatalog lists every card of card.tbl, by id.
func CardCatalog(tables map[string][]byte) ([]CardEntry, error) {
	t, err := tbl.Read(tables["card.tbl"])
	if err != nil {
		return nil, fmt.Errorf("card.tbl: %w", err)
	}
	var out []CardEntry
	for _, r := range t.Rows {
		if len(r) < cardName+cardNameSize || len(r) < cardBookOrder+4 {
			continue
		}
		out = append(out, CardEntry{ID: tbl.Int(r, 0), Type: tbl.Int(r, cardType), Stars: tbl.Int(r, cardRarity) + 1,
			Attribute: tbl.Int(r, cardAttribute), Image: tbl.Int(r, cardImage), Album: tbl.Int(r, cardBookID),
			LevelLimit: tbl.Int(r, cardLevelLimit), HP: tbl.Int(r, cardHP), Attack: tbl.Int(r, cardAttack),
			Speed: tbl.Int(r, cardSpeed), Defense: tbl.Int(r, cardDefense), Support: tbl.Int(r, cardSupport),
			Name: tbl.Text(r, cardName, cardNameSize)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// ItemCatalog lists every item of item.tbl, by id.
func ItemCatalog(tables map[string][]byte) ([]ItemEntry, error) {
	t, err := tbl.Read(tables["item.tbl"])
	if err != nil {
		return nil, fmt.Errorf("item.tbl: %w", err)
	}
	var out []ItemEntry
	for _, r := range t.Rows {
		if len(r) < itemImage+4 {
			continue
		}
		out = append(out, ItemEntry{ID: tbl.Int(r, 0), Image: tbl.Int(r, itemImage),
			Name: tbl.Text(r, itemName, itemNameSize), Caption: tbl.Text(r, itemCaption, itemCaptionSize)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// EnemyEntry is one enemy, for the catalog.
type EnemyEntry struct {
	ID, Image, Card, CardChance, ItemSet, ItemChance, Exp, Bits int32
	Items                                                       [10]int32 // the item set, rank 1 to 10
	Areas                                                       []int32   // where it can appear
}

// AreaEntry is one battle area, for the catalog.
type AreaEntry struct {
	ID, Quest, Energy, Rounds int32
	Name                      string
	Rewards                   []Reward
	Enemies                   []int32
}

// EnemyCatalog lists every enemy, by id.
func (b *Battles) EnemyCatalog() []EnemyEntry {
	where := b.enemyAreas()
	var out []EnemyEntry
	for id, e := range b.enemies {
		out = append(out, EnemyEntry{ID: id, Image: e.image, Card: e.card, CardChance: e.cardRate, ItemSet: e.dropset,
			ItemChance: e.itemRate, Exp: e.exp, Bits: e.bits, Items: b.dropsets[e.dropset], Areas: where[id]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AreaCatalog lists every battle area, by id, with names from quest_area.tbl.
func (b *Battles) AreaCatalog(tables map[string][]byte) []AreaEntry {
	names := map[int32]string{}
	if t, err := tbl.Read(tables["quest_area.tbl"]); err == nil && t.Stride >= areaNameAt+areaNameSize {
		for _, r := range t.Rows {
			names[tbl.Int(r, 0)] = tbl.Text(r, areaNameAt, areaNameSize)
		}
	}
	enemies := map[int32][]int32{}
	for enemy, areas := range b.enemyAreas() {
		for _, a := range areas {
			enemies[a] = append(enemies[a], enemy)
		}
	}
	var out []AreaEntry
	for id, a := range b.areas {
		list := enemies[id]
		sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
		out = append(out, AreaEntry{ID: id, Quest: a.QuestID, Energy: a.Energy, Rounds: a.Rounds, Name: names[id],
			Rewards: b.rewards[id], Enemies: list})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// enemyAreas maps each enemy to the areas where it can appear.
func (b *Battles) enemyAreas() map[int32][]int32 {
	seen := map[[2]int32]bool{}
	out := map[int32][]int32{}
	for area, rounds := range b.sets {
		for _, set := range rounds {
			for _, m := range b.groups[set.group] {
				if k := [2]int32{m.enemy, area}; !seen[k] {
					seen[k] = true
					out[m.enemy] = append(out[m.enemy], area)
				}
			}
		}
	}
	for _, list := range out {
		sort.Slice(list, func(i, j int) bool { return list[i] < list[j] })
	}
	return out
}

// Where the area name is in quest_area.tbl.
const (
	areaNameAt   = 0x0C
	areaNameSize = 0x3FE
)
