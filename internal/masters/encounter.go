package masters

import (
	"errors"
	"fmt"
	"sort"
)

// The game picks the enemies of a battle itself, from the area's tables, and
// reports them when the battle starts. When the battle ends it reports the
// experience, Bits and drops it earned. The server checks both against the
// same tables, so progress always comes from a battle the game could really
// have produced.
//
// Each enemy gets one rank (picked by the game within the round's range).
// The rank scales its experience, Bits and drop chances. Each enemy drops at
// most one thing: its card or an item.

// Outcome is what one enemy at one rank can give.
type Outcome struct {
	Exp, Bits  int64
	Card, Item int32 // 0 when it cannot drop one
}

// Round is one round of an area: how many enemies appear and which.
type Round struct {
	Enemies  map[int32]bool
	Min, Max int
	Ranks    []int32
}

// Rules are the checks for one area.
type Rules struct {
	Area   Area
	Rounds []Round
	table  map[[2]int32]Outcome // (enemy, rank)
}

// ErrNotSupported marks areas that use table features the server does not
// check yet; the battle is refused instead of guessed.
var ErrNotSupported = errors.New("area uses a battle rule the server does not support yet")

// Rules builds the checks for an area.
func (b *Battles) Rules(areaID int32) (*Rules, error) {
	area, ok := b.areas[areaID]
	if !ok {
		return nil, fmt.Errorf("area %d is not in the game files", areaID)
	}
	sets := b.sets[areaID]
	if len(sets) == 0 {
		return nil, fmt.Errorf("area %d has no enemy table", areaID)
	}
	r := &Rules{Area: area, table: map[[2]int32]Outcome{}}
	for n := int32(1); n <= area.Rounds; n++ {
		set, ok := sets[n]
		if !ok {
			set, ok = sets[-1]
		}
		if !ok {
			return nil, fmt.Errorf("area %d round %d has no enemy group", areaID, n)
		}
		members := b.groups[set.group]
		if len(members) == 0 || set.rankMin < 1 || set.rankMin > set.rankMax || set.rankMax > 10 || set.countMin < 1 || set.countMin > set.countMax {
			return nil, fmt.Errorf("area %d round %d: enemy group %d is empty or out of range", areaID, n, set.group)
		}
		round := Round{Enemies: map[int32]bool{}, Min: int(set.countMin), Max: int(set.countMax)}
		for k := set.rankMin; k <= set.rankMax; k++ {
			round.Ranks = append(round.Ranks, k)
		}
		for _, m := range members {
			// Boss flag 2 lets the battle pick the rank, and a group item rate
			// overrides the enemy's drop: neither is checked yet.
			if m.bossFlag == 2 || m.itemRate != -1 {
				return nil, fmt.Errorf("area %d round %d: %w", areaID, n, ErrNotSupported)
			}
			round.Enemies[m.enemy] = true
		}
		for id := range round.Enemies {
			e, ok := b.enemies[id]
			if !ok {
				return nil, fmt.Errorf("enemy %d is not in the game files", id)
			}
			drops, ok := b.dropsets[e.dropset]
			if !ok {
				return nil, fmt.Errorf("enemy %d: drop set %d is not in the game files", id, e.dropset)
			}
			for _, k := range round.Ranks {
				// The game reads every rank up to this one without checking.
				for j := int32(1); j <= k; j++ {
					if _, ok := b.ranks[[2]int32{e.rankType, j}]; !ok {
						return nil, fmt.Errorf("enemy %d: rank %d is not in the game files", id, j)
					}
				}
				r.table[[2]int32{id, k}] = outcome(e, b.ranks[[2]int32{e.rankType, k}], drops, k)
			}
		}
		r.Rounds = append(r.Rounds, round)
	}
	return r, nil
}

// The game computes these in 32-bit floating point and truncates.
func scaled(base, rate int32) int64 {
	return int64(float32(base) * (float32(rate) / float32(10000)))
}

func threshold(rate, inc int32) int64 {
	return int64((float32(rate) / float32(100)) * (float32(inc) / float32(10000)))
}

func outcome(e enemy, k rank, drops [10]int32, level int32) Outcome {
	o := Outcome{Exp: scaled(e.exp, k.exp), Bits: scaled(e.bits, k.bits)}
	if e.card > 0 && threshold(e.cardRate, k.card) > 0 {
		o.Card = e.card
	}
	if item := drops[level-1]; item > 0 && threshold(e.itemRate, k.item) > 0 {
		o.Item = item
	}
	return o
}

// ValidLineup says whether the enemies, in order, fit the area's rounds.
func (r *Rules) ValidLineup(enemies []int32) bool {
	if len(enemies) == 0 {
		return false
	}
	memo := map[[2]int]bool{}
	var fits func(i, n int) bool
	fits = func(i, n int) bool {
		if n == len(r.Rounds) {
			return i == len(enemies)
		}
		key := [2]int{i, n}
		if v, ok := memo[key]; ok {
			return v
		}
		ok := false
		for c := r.Rounds[n].Min; c <= r.Rounds[n].Max && !ok; c++ {
			ok = i+c <= len(enemies) && r.inRound(enemies[i:i+c], n) && fits(i+c, n+1)
		}
		memo[key] = ok
		return ok
	}
	return fits(0, 0)
}

func (r *Rules) inRound(enemies []int32, n int) bool {
	for _, e := range enemies {
		if !r.Rounds[n].Enemies[e] {
			return false
		}
	}
	return true
}

// Result is what the game reports at the end of a battle.
type Result struct {
	Exp, Bits int64
	Cards     []int32
	Items     []int32
}

// maxReadings bounds the work of one check, so a strange report is refused
// quickly instead of slowing the server down.
const maxReadings = 1 << 16

// Check confirms that some choice of ranks and drops for this lineup gives
// exactly the reported experience, at least the reported Bits, and every
// reported drop, each from a different enemy.
func (r *Rules) Check(enemies []int32, got Result) error {
	if got.Exp < 0 || got.Bits < 0 {
		return errors.New("negative experience or Bits")
	}
	if len(got.Cards)+len(got.Items) > len(enemies) {
		return errors.New("more drops than enemies")
	}
	w := newWanted(got.Cards, got.Items)
	readings, err := r.readings(enemies, w)
	if err != nil {
		return err
	}
	best := int64(-1)
	full := w.full()
	for k, bits := range readings {
		if k.exp == got.Exp && k.cov == full && bits > best {
			best = bits
		}
	}
	if best < 0 {
		return errors.New("the reported experience and drops cannot come from these enemies")
	}
	if got.Bits > best {
		return fmt.Errorf("the reported %d Bits are more than these enemies give (%d)", got.Bits, best)
	}
	return nil
}

// wanted tracks how many of each reported drop are still to be explained.
type wanted struct {
	ids  []int32 // cards first, then items; item ids are stored negated to keep them apart
	need []byte
}

func newWanted(cards, items []int32) wanted {
	count := map[int32]int{}
	for _, c := range cards {
		count[c]++
	}
	for _, i := range items {
		count[-i-1]++
	}
	var w wanted
	for id := range count {
		w.ids = append(w.ids, id)
	}
	sort.Slice(w.ids, func(i, j int) bool { return w.ids[i] < w.ids[j] })
	for _, id := range w.ids {
		n := count[id]
		if n > 255 {
			n = 255
		}
		w.need = append(w.need, byte(n))
	}
	return w
}

func (w wanted) zero() string { return string(make([]byte, len(w.ids))) }
func (w wanted) full() string { return string(w.need) }

func (w wanted) index(card bool, id int32) int {
	key := id
	if !card {
		key = -id - 1
	}
	for i, x := range w.ids {
		if x == key {
			return i
		}
	}
	return -1
}

type reading struct {
	exp int64
	cov string // drops explained so far, one byte per wanted id
}

// readings returns, for every reachable (experience, drops explained), the
// most Bits that reading can give.
func (r *Rules) readings(enemies []int32, w wanted) (map[reading]int64, error) {
	budget := 1 << 21
	spend := func(n int) error {
		budget -= n
		if budget < 0 {
			return errors.New("too many ways to read this battle; refused")
		}
		return nil
	}
	start := map[reading]int64{{0, w.zero()}: 0}

	step := func(states map[reading]int64, e int32, ranks []int32) (map[reading]int64, error) {
		out := map[reading]int64{}
		for s, bits := range states {
			for _, k := range ranks {
				o := r.table[[2]int32{e, k}]
				options := []string{s.cov}
				if o.Card != 0 {
					if i := w.index(true, o.Card); i >= 0 && s.cov[i] < w.need[i] {
						options = append(options, bump(s.cov, i))
					}
				}
				if o.Item != 0 {
					if i := w.index(false, o.Item); i >= 0 && s.cov[i] < w.need[i] {
						options = append(options, bump(s.cov, i))
					}
				}
				if err := spend(len(options)); err != nil {
					return nil, err
				}
				for _, cov := range options {
					key := reading{s.exp + o.Exp, cov}
					if old, ok := out[key]; !ok || bits+o.Bits > old {
						out[key] = bits + o.Bits
					}
				}
			}
		}
		if len(out) > maxReadings {
			return nil, errors.New("too many ways to read this battle; refused")
		}
		return out, nil
	}

	memo := map[[2]int]map[reading]int64{}
	var walk func(i, n int) (map[reading]int64, error)
	walk = func(i, n int) (map[reading]int64, error) {
		if n == len(r.Rounds) {
			if i == len(enemies) {
				return start, nil
			}
			return nil, nil
		}
		if v, ok := memo[[2]int{i, n}]; ok {
			return v, nil
		}
		merged := map[reading]int64{}
		round := r.Rounds[n]
		for c := round.Min; c <= round.Max; c++ {
			if i+c > len(enemies) || !r.inRound(enemies[i:i+c], n) {
				continue
			}
			rest, err := walk(i+c, n+1)
			if err != nil {
				return nil, err
			}
			if len(rest) == 0 {
				continue
			}
			states := start
			for _, e := range enemies[i : i+c] {
				if states, err = step(states, e, round.Ranks); err != nil {
					return nil, err
				}
			}
			if err := spend(len(states) * len(rest)); err != nil {
				return nil, err
			}
			for a, ba := range states {
				for b, bb := range rest {
					cov := []byte(a.cov)
					for k := range cov {
						if s := int(cov[k]) + int(b.cov[k]); s < int(w.need[k]) {
							cov[k] = byte(s)
						} else {
							cov[k] = w.need[k]
						}
					}
					key := reading{a.exp + b.exp, string(cov)}
					if old, ok := merged[key]; !ok || ba+bb > old {
						merged[key] = ba + bb
					}
				}
			}
			if len(merged) > maxReadings {
				return nil, errors.New("too many ways to read this battle; refused")
			}
		}
		memo[[2]int{i, n}] = merged
		return merged, nil
	}
	return walk(0, 0)
}

func bump(cov string, i int) string {
	b := []byte(cov)
	b[i]++
	return string(b)
}
