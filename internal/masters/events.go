package masters

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"revival/internal/bundle"
	"revival/internal/tbl"
)

// EventChoice is one event the settings ask to show.
type EventChoice struct {
	Quest            int32
	Page             int32   // 0, or 20 to 29
	DifficultyGroups []int32 // empty keeps every group
	StageByStage     bool
	// From and Until limit the event to a window (zero: no limit).
	// EveryYear repeats it each year.
	From, Until time.Time
	EveryYear   bool
}

// Dated says whether the event has a window.
func (c EventChoice) Dated() bool { return !c.From.IsZero() || !c.Until.IsZero() }

// Window is the event's window that ends after now (for a yearly event,
// this year's or the next one). Zero times mean no limit.
func (c EventChoice) Window(now time.Time) (from, until time.Time) {
	if !c.EveryYear {
		return c.From, c.Until
	}
	length := c.Until.Sub(c.From)
	if length <= 0 { // the window crosses the new year
		length = c.Until.AddDate(1, 0, 0).Sub(c.From)
	}
	for y := now.Year() - 1; y <= now.Year()+1; y++ {
		start := c.From.AddDate(y-c.From.Year(), 0, 0)
		if end := start.Add(length); end.After(now) {
			return start, end
		}
	}
	return c.From, c.Until
}

// OpenAt says whether the event is open at now.
func (c EventChoice) OpenAt(now time.Time) bool {
	from, until := c.Window(now)
	return (from.IsZero() || !now.Before(from)) && (until.IsZero() || now.Before(until))
}

// Events are the events on show, checked against the game files.
type Events struct {
	quests map[int32]*event
	areas  map[int32]int32 // served area -> its quest
	before map[int32]int32 // served area -> area to win first (0 = none)
}

type event struct {
	choice EventChoice
	typ    int32
	areas  []int32        // served areas, ascending
	groups map[int32]bool // difficulty groups of the served areas
	chain  []int32        // stage order, for stage by stage events
}

// Field positions used here (see docs/data-formats.md).
const (
	questManage     = 0x04   // quest.tbl: the area the island starts
	areaGroup       = 0xC20  // quest_area.tbl: difficulty group (scenario id)
	areaBefore      = 0x1024 // quest_area.tbl: area to win first
	questTypeEventS = 4      // a special event: the island starts one area
)

// LoadEvents checks the chosen events against the game files.
func LoadEvents(tables map[string][]byte, choices []EventChoice) (*Events, error) {
	ev := &Events{quests: map[int32]*event{}, areas: map[int32]int32{}, before: map[int32]int32{}}
	if len(choices) == 0 {
		return ev, nil
	}
	read := func(name string, min int) ([][]byte, error) {
		raw, ok := tables[name]
		if !ok {
			return nil, fmt.Errorf("%s is missing from the game files", name)
		}
		t, err := tbl.Read(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if len(t.Rows) > 0 && t.Stride < min {
			return nil, fmt.Errorf("%s records are %d bytes, smaller than expected", name, t.Stride)
		}
		return t.Rows, nil
	}
	quests, err := read("quest.tbl", questPage+4)
	if err != nil {
		return nil, err
	}
	areas, err := read("quest_area.tbl", areaBefore+4)
	if err != nil {
		return nil, err
	}
	types := map[int32]int32{}
	pages := map[int32]int32{}
	for _, r := range quests {
		types[tbl.Int(r, 0)], pages[tbl.Int(r, 0)] = tbl.Int(r, questType), tbl.Int(r, questPage)
	}
	anchor := false
	for _, c := range choices {
		typ, ok := types[c.Quest]
		switch {
		case !ok:
			return nil, fmt.Errorf("event quest %d is not in the game files", c.Quest)
		case pages[c.Quest] != 0:
			return nil, fmt.Errorf("quest %d is not an event (it is on map page %d)", c.Quest, pages[c.Quest])
		case !slices.Contains([]int32{1, 3, 4, 6}, typ):
			return nil, fmt.Errorf("quest %d has type %d; events of types 1, 3, 4 and 6 are supported", c.Quest, typ)
		}
		if typ == questTypeEventS && c.Page == 0 && !c.Dated() {
			anchor = true
		}
		ev.quests[c.Quest] = &event{choice: c, typ: typ, groups: map[int32]bool{}}
	}
	if !anchor {
		return nil, fmt.Errorf("events need a quest of type 4 on page 0 with no start or end; without one the game cannot draw the events page")
	}
	groupsSeen := map[int32]map[int32]bool{}
	for _, r := range areas {
		e := ev.quests[tbl.Int(r, areaQuest)]
		if e == nil {
			continue
		}
		id, group := tbl.Int(r, 0), tbl.Int(r, areaGroup)
		if groupsSeen[e.choice.Quest] == nil {
			groupsSeen[e.choice.Quest] = map[int32]bool{}
		}
		groupsSeen[e.choice.Quest][group] = true
		if len(e.choice.DifficultyGroups) > 0 && !slices.Contains(e.choice.DifficultyGroups, group) {
			continue
		}
		e.areas = append(e.areas, id)
		e.groups[group] = true
		ev.areas[id] = e.choice.Quest
		ev.before[id] = tbl.Int(r, areaBefore)
	}
	for q, e := range ev.quests {
		for _, g := range e.choice.DifficultyGroups {
			if !groupsSeen[q][g] {
				return nil, fmt.Errorf("event %d has no difficulty group %d", q, g)
			}
		}
		sort.Slice(e.areas, func(i, j int) bool { return e.areas[i] < e.areas[j] })
		if e.choice.StageByStage {
			chain, err := stageOrder(e.areas, ev.before)
			if err != nil {
				return nil, fmt.Errorf("event %d cannot go stage by stage: %w", q, err)
			}
			e.chain = chain
		}
	}
	return ev, nil
}

// stageOrder follows "win first" links from the area that needs none.
func stageOrder(areas []int32, before map[int32]int32) ([]int32, error) {
	next := map[int32]int32{}
	for _, a := range areas {
		b := before[a]
		if _, dup := next[b]; dup {
			return nil, fmt.Errorf("two stages follow area %d", b)
		}
		if b != 0 && !slices.Contains(areas, b) {
			return nil, fmt.Errorf("area %d follows area %d, which is not shown", a, b)
		}
		next[b] = a
	}
	var chain []int32
	for a, ok := next[0]; ok; a, ok = next[a] {
		chain = append(chain, a)
		if len(chain) > len(areas) {
			return nil, fmt.Errorf("the stages go round in a loop")
		}
	}
	if len(chain) != len(areas) {
		return nil, fmt.Errorf("the stages do not form one line")
	}
	return chain, nil
}

// Has says whether an area belongs to an event on show.
func (ev *Events) Has(area int32) bool { _, ok := ev.areas[area]; return ok }

// Unlocked says whether an event area can be played: it needs no earlier
// win, or that win happened.
func (ev *Events) Unlocked(area int32, cleared func(int32) bool) bool {
	b, ok := ev.before[area]
	return ok && (b == 0 || cleared(b))
}

// Stages picks the area each stage by stage island starts: the first stage
// not won yet, or the last once all are won.
func (ev *Events) Stages(cleared func(int32) bool) map[int32]int32 {
	out := map[int32]int32{}
	for q, e := range ev.quests {
		if len(e.chain) == 0 {
			continue
		}
		out[q] = e.chain[len(e.chain)-1]
		for _, a := range e.chain {
			if !cleared(a) {
				out[q] = a
				break
			}
		}
	}
	return out
}

// Quests lists the event quests on show, ascending.
func (ev *Events) Quests() []int32 {
	var out []int32
	for q := range ev.quests {
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Edits are the data changes that show these events.
func (ev *Events) Edits() []bundle.EventEdit {
	var out []bundle.EventEdit
	for q, e := range ev.quests {
		typ := e.typ
		if typ == 3 && len(e.groups) > 1 {
			// A type 3 quest never records the difficulty picked; as type 1
			// the game keeps it apart (as the lab found on the device).
			typ = 1
		}
		keep := map[int32]bool{}
		for _, a := range e.areas {
			keep[a] = true
		}
		out = append(out, bundle.EventEdit{Quest: q, Page: e.choice.Page, Type: typ, Areas: keep, NoGroups: e.choice.StageByStage})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Quest < out[j].Quest })
	return out
}

// AreaOpen says whether an event area's event is open at now.
func (ev *Events) AreaOpen(area int32, now time.Time) bool {
	e := ev.quests[ev.areas[area]]
	return e == nil || e.choice.OpenAt(now)
}

// Dates are the start and end written into quest.tbl for the dated events
// at now, in the game's format (UTC, which is the clock the game gets).
func (ev *Events) Dates(now time.Time) map[int32][2]string {
	out := map[int32][2]string{}
	for q, e := range ev.quests {
		if !e.choice.Dated() {
			continue
		}
		from, until := e.choice.Window(now)
		d := [2]string{bundle.PermanentStart, bundle.PermanentEnd}
		if !from.IsZero() {
			d[0] = from.UTC().Format("2006-01-02 15:04:05")
		}
		if !until.IsZero() {
			d[1] = until.UTC().Format("2006-01-02 15:04:05")
		}
		out[q] = d
	}
	return out
}
