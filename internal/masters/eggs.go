package masters

import (
	"fmt"
	"sort"
)

// PoolCard is one card an egg can hatch, with its chance in percent.
type PoolCard struct {
	CardID int64
	Chance float64
}

// EggPool builds the cards an egg can hatch. Stars are the card's rarity
// plus one. chances gives each star's share in percent; inside a star every
// card has the same chance. Without explicit cards the pool is every album
// card with stars in range; with them, only those. Cards whose picture is
// missing (hasArt false) are left out so a hatch never shows a blank card.
func (g *Growth) EggPool(chances map[int]float64, explicit []int64, hasArt func(image int64) bool) ([]PoolCard, error) {
	byStar := map[int][]int64{}
	add := func(id int32, c cardInfo) {
		star := int(c.rarity) + 1
		if chances[star] > 0 && hasArt(int64(c.image)) {
			byStar[star] = append(byStar[star], int64(id))
		}
	}
	if len(explicit) > 0 {
		for _, id := range explicit {
			c, ok := g.cards[int32(id)]
			if !ok {
				return nil, fmt.Errorf("egg card %d is not in the game files", id)
			}
			add(int32(id), c)
		}
	} else {
		for id, c := range g.cards {
			if c.bookID > 0 && c.bookOrder > 0 {
				add(id, c)
			}
		}
	}
	stars := make([]int, 0, len(chances))
	for star, chance := range chances {
		if chance <= 0 {
			continue
		}
		if len(byStar[star]) == 0 {
			return nil, fmt.Errorf("no card with %d stars can be hatched, but it has a chance", star)
		}
		stars = append(stars, star)
	}
	sort.Ints(stars)
	var out []PoolCard
	for _, star := range stars {
		ids := byStar[star]
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			out = append(out, PoolCard{CardID: id, Chance: chances[star] / float64(len(ids))})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the egg can hatch nothing")
	}
	return out, nil
}
