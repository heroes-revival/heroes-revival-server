package masters

import (
	"fmt"
	"math"

	"revival/internal/tbl"
)

// Growth holds what the server needs to level, evolve and limit break cards.
type Growth struct {
	cards     map[int32]cardInfo
	levelUp   map[[3]int32][5]int32 // (growth type, route, zone) -> hp, attack, speed, defense, support added per level
	cardTotal map[int32]int32       // card level -> total exp needed
	evolution map[int32]Evolution
	exceed    map[[2]int32]exceedRecipe // (card, current limit breaks) -> recipe
}

type cardInfo struct {
	key, growthType, rarity, leaderCapacity, levelLimit, attribute, image int32
	exceedGrowthType, exceedPoints                                        int32
	bookID, bookOrder                                                     int32 // album place; 0 = not in the album
	stats                                                                 [5]int32
}

// Evolution is one recipe: a base card becomes a target card.
type Evolution struct {
	ID, Base, Target int32
	// For each of the five material slots: a required card species (by
	// key) and level, or else an attribute and minimum level; -1 = unused.
	Slots     [5]MaterialSlot
	Item      int32 // -1 when none
	ItemCount int32
}

// MaterialSlot is one material an evolution needs.
type MaterialSlot struct {
	Used      bool
	Species   int32 // card key; 0 = any card of Attribute
	Attribute int32
	MinLevel  int32
}

type exceedRecipe struct {
	result, material, item int32
	others                 bool // needs more than one identical copy
}

// Field positions (see docs/data-formats.md).
const (
	cardKey              = 0x04
	cardType             = 0x20
	cardRarity           = 0x24
	cardLeaderCapacity   = 0x2C
	cardAttribute        = 0x68
	cardImage            = 0x80
	cardBookID           = 0x08
	cardBookOrder        = 0x88
	cardExceedPoints     = 0x988
	cardExceedGrowthType = 0x98C
)

// Fusion numbers from the game: experience weights by rarity and bonuses
// for materials of the receiver's attribute (0 to 5 of them).
var (
	rarityWeight    = [10]int64{1, 2, 3, 4, 5, 6, 6, 6, 6, 6}
	sameAttrPercent = [6]int64{10, 15, 16, 17, 18, 19}
)

// LoadGrowth reads card.tbl, card_levelup_param.tbl, card_exp_table.tbl,
// card_evolution.tbl, card_evolution_material.tbl and card_exceed_limit.tbl.
func LoadGrowth(tables map[string][]byte) (*Growth, error) {
	g := &Growth{cards: map[int32]cardInfo{}, levelUp: map[[3]int32][5]int32{}, cardTotal: map[int32]int32{},
		evolution: map[int32]Evolution{}, exceed: map[[2]int32]exceedRecipe{}}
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
	rows, err := read("card.tbl", cardExceedGrowthType+4)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		c := cardInfo{key: tbl.Int(r, cardKey), growthType: tbl.Int(r, cardType), rarity: tbl.Int(r, cardRarity),
			leaderCapacity: tbl.Int(r, cardLeaderCapacity), levelLimit: tbl.Int(r, cardLevelLimit),
			attribute: tbl.Int(r, cardAttribute), image: tbl.Int(r, cardImage),
			exceedPoints: tbl.Int(r, cardExceedPoints), exceedGrowthType: tbl.Int(r, cardExceedGrowthType),
			bookID: tbl.Int(r, cardBookID), bookOrder: tbl.Int(r, cardBookOrder)}
		for i, off := range []int{cardHP, cardAttack, cardSpeed, cardDefense, cardSupport} {
			c.stats[i] = tbl.Int(r, off)
		}
		g.cards[tbl.Int(r, 0)] = c
	}
	if rows, err = read("card_levelup_param.tbl", 0x24); err != nil {
		return nil, err
	}
	for _, r := range rows {
		var d [5]int32
		for i := range d {
			d[i] = tbl.Int(r, 0x10+4*i)
		}
		g.levelUp[[3]int32{tbl.Int(r, 4), tbl.Int(r, 8), tbl.Int(r, 12)}] = d
	}
	if rows, err = read("card_exp_table.tbl", 0x10); err != nil {
		return nil, err
	}
	for _, r := range rows {
		g.cardTotal[tbl.Int(r, 4)] = tbl.Int(r, 12)
	}
	if rows, err = read("card_evolution.tbl", 64); err != nil {
		return nil, err
	}
	for _, r := range rows {
		e := Evolution{ID: tbl.Int(r, 0), Base: tbl.Int(r, 4), Target: tbl.Int(r, 8),
			Item: tbl.Int(r, 13*4), ItemCount: tbl.Int(r, 14*4)}
		for s := 0; s < 5; s++ {
			attr, lv := tbl.Int(r, (3+s)*4), tbl.Int(r, (8+s)*4)
			if attr != -1 {
				e.Slots[s] = MaterialSlot{Used: true, Attribute: attr, MinLevel: lv}
			}
		}
		g.evolution[e.ID] = e
	}
	if rows, err = read("card_evolution_material.tbl", 20); err != nil {
		return nil, err
	}
	seen := map[[2]int32]bool{}
	for _, r := range rows {
		recipe, slot, key, lv := tbl.Int(r, 4), tbl.Int(r, 8), tbl.Int(r, 12), tbl.Int(r, 16)
		// Rows with slot 0 are unused placeholders in the original table.
		if slot < 1 || slot > 5 {
			continue
		}
		if seen[[2]int32{recipe, slot}] {
			return nil, fmt.Errorf("card_evolution_material.tbl lists recipe %d slot %d twice", recipe, slot)
		}
		seen[[2]int32{recipe, slot}] = true
		if e, ok := g.evolution[recipe]; ok {
			e.Slots[slot-1] = MaterialSlot{Used: true, Species: key, MinLevel: lv}
			g.evolution[recipe] = e
		}
	}
	if rows, err = read("card_exceed_limit.tbl", 48); err != nil {
		return nil, err
	}
	for _, r := range rows {
		card, result, breaks, material := tbl.Int(r, 4), tbl.Int(r, 8), tbl.Int(r, 12), tbl.Int(r, 16)
		if card <= 0 || breaks < 0 || tbl.Int(r, 44) != 0 {
			continue
		}
		rec := exceedRecipe{result: result, material: material, item: tbl.Int(r, 36)}
		for i := 5; i <= 8; i++ {
			if tbl.Int(r, i*4) > 0 {
				rec.others = true
			}
		}
		if tbl.Int(r, 40) != -1 && tbl.Int(r, 40) != 0 {
			rec.others = true
		}
		key := [2]int32{card, breaks}
		if _, dup := g.exceed[key]; dup {
			return nil, fmt.Errorf("card_exceed_limit.tbl lists card %d break %d twice", card, breaks)
		}
		g.exceed[key] = rec
	}
	return g, nil
}

// FusionMaterial is one card fed to another.
type FusionMaterial struct {
	CardID int64
	Level  int64
}

// FusionExp is the experience a card gains from materials, as the game
// previews it.
func (g *Growth) FusionExp(receiver int64, materials []FusionMaterial) (int64, error) {
	r, ok := g.cards[int32(receiver)]
	if !ok || len(materials) == 0 || len(materials) > 5 {
		return 0, fmt.Errorf("fusion needs a known card and 1 to 5 materials")
	}
	var base, weight, same int64 = 0, 10, 0
	for _, m := range materials {
		c, ok := g.cards[int32(m.CardID)]
		if !ok {
			return 0, fmt.Errorf("card %d is not in the game files", m.CardID)
		}
		base += 100*int64(c.leaderCapacity) + 100*m.Level
		if c.rarity >= 0 && c.rarity <= 9 {
			weight += rarityWeight[c.rarity]
		} else {
			weight++
		}
		if c.attribute == r.attribute {
			same++
		}
	}
	return min(math.MaxInt32, base*weight*sameAttrPercent[same]/100), nil
}

// LevelLimit is a card's table level limit.
func (g *Growth) LevelLimit(cardID int64) int64 { return int64(g.cards[int32(cardID)].levelLimit) }

// ExpForLevel is the total experience a card needs to reach a level.
func (g *Growth) ExpForLevel(lv int64) (int64, bool) {
	n, ok := g.cardTotal[int32(lv)]
	return int64(n), ok
}

// LevelForExp is the highest card level reached with exp, capped at limit.
func (g *Growth) LevelForExp(exp, limit int64) int64 {
	best := int64(1)
	for lv, total := range g.cardTotal {
		if int64(total) <= exp && int64(lv) > best {
			best = int64(lv)
		}
	}
	return min(best, limit)
}

// StatGain is what a card's numbers grow by from level from to level to.
// Levels above the card's table limit (after limit breaks) use its other
// growth type. The levels are split in three equal zones.
func (g *Growth) StatGain(cardID, from, to int64) ([5]int64, error) {
	var out [5]int64
	c, ok := g.cards[int32(cardID)]
	if !ok {
		return out, fmt.Errorf("card %d is not in the game files", cardID)
	}
	third := int64(c.levelLimit) / 3
	for lv := from + 1; lv <= to; lv++ {
		zone := int32(2)
		if lv <= third {
			zone = 0
		} else if lv <= 2*third {
			zone = 1
		}
		typ := c.growthType
		if lv > int64(c.levelLimit) {
			typ = c.exceedGrowthType
		}
		d, ok := g.levelUp[[3]int32{typ, 0, zone}]
		if !ok {
			return out, fmt.Errorf("no growth numbers for type %d zone %d", typ, zone)
		}
		for i := range out {
			out[i] += int64(d[i])
		}
	}
	return out, nil
}

// Evolution finds a recipe.
func (g *Growth) Evolution(id int64) (Evolution, bool) {
	e, ok := g.evolution[int32(id)]
	return e, ok && e.Base > 0 && e.Target > 0
}

// CardFacts are the table numbers evolution needs about a card.
type CardFacts struct {
	Key, Type, Attribute, Image, LevelLimit int64
	Stats                                   [5]int64 // hp, attack, speed, defense, support at level 1
	ExceedPoints                            int64    // how many limit breaks the card allows
}

// Facts looks a card up.
func (g *Growth) Facts(cardID int64) (CardFacts, bool) {
	c, ok := g.cards[int32(cardID)]
	f := CardFacts{Key: int64(c.key), Type: int64(c.growthType), Attribute: int64(c.attribute), Image: int64(c.image),
		LevelLimit: int64(c.levelLimit), ExceedPoints: int64(c.exceedPoints)}
	for i, v := range c.stats {
		f.Stats[i] = int64(v)
	}
	return f, ok
}

// SimpleLimitBreak says whether a card's next limit break (after breaks
// already done) needs exactly one identical copy and nothing else, the only
// kind supported so far.
func (g *Growth) SimpleLimitBreak(cardID, breaks int64) bool {
	r, ok := g.exceed[[2]int32{int32(cardID), int32(breaks)}]
	return ok && r.result == int32(cardID) && r.material == int32(cardID) && !r.others && r.item == -1
}
