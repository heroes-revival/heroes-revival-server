package bundle

import (
	"fmt"

	"revival/internal/tbl"
)

// Rules is the list of changes applied to the player's tables, in order.
// Add new rules at the end, each with a reason a player could understand.
var Rules = []Rule{
	{
		Name:   "story chapters always open",
		Reason: "The story quests had start and end dates from when the game was online. They now open on 1970-01-01 and close on 2037-12-31, the last safe date the game can read, so every chapter is playable.",
		Apply:  storyAlwaysOpen,
	},
}

// DailyIslandOpen opens the seven daily quests (type 10, the Daily island
// on the events page) like the story. A quest whose opening scene is not in
// the player's app (scenes lists the ones that are) gets no scene, because
// the game would wait for it forever.
func DailyIslandOpen(scenes map[int32]bool) Rule {
	return Rule{
		Name:   "daily island always open",
		Reason: "The Daily island quests closed on 2018-01-01. They now stay open until 2037-12-31. Quests whose opening scene is missing from the app play without it.",
		Apply: func(t Tables) error {
			raw, ok := t["quest.tbl"]
			if !ok {
				return fmt.Errorf("quest.tbl is missing from the game files")
			}
			tab, err := tbl.Read(raw)
			if err != nil {
				return err
			}
			if tab.Stride < questEnd+questDateField {
				return fmt.Errorf("quest.tbl records are %d bytes, smaller than expected", tab.Stride)
			}
			for _, row := range tab.Rows {
				if tbl.Int(row, questType) != QuestTypeDaily || tbl.Int(row, questPage) != 0 {
					continue
				}
				if err := tbl.SetText(row, questStart, questDateField, PermanentStart); err != nil {
					return err
				}
				if err := tbl.SetText(row, questEnd, questDateField, PermanentEnd); err != nil {
					return err
				}
				if !scenes[tbl.Int(row, questScene)] {
					tbl.SetInt(row, questScene, 0)
				}
			}
			t["quest.tbl"] = tab.Bytes()
			return nil
		},
	}
}

// AddTables adds new tables (for example JSON tables the original data does
// not have). A name the data already has is refused.
func AddTables(name string, tables map[string][]byte) Rule {
	return Rule{
		Name:   name,
		Reason: "These tables do not exist in the original data.",
		Apply: func(t Tables) error {
			for n, raw := range tables {
				if _, taken := t[n]; taken {
					return fmt.Errorf("%s is already in the data", n)
				}
				t[n] = raw
			}
			return nil
		},
	}
}

// QuestTypeDaily is the quest type of the Daily island.
const QuestTypeDaily = 10

// Field positions in quest.tbl (see docs/data-formats.md).
const (
	questType      = 0x408
	questScene     = 0x414 // opening scene, pro_NNNN.zip in the app
	questPage      = 0x428 // 0 = events page, 1..9 = story map pages
	questStart     = 0x42C
	questEnd       = 0x444
	questDateField = 24
)

// PermanentStart and PermanentEnd make a window that is open for any date the
// game can represent.
const (
	PermanentStart = "1970-01-01 00:00:00"
	PermanentEnd   = "2037-12-31 00:00:00"
)

func storyAlwaysOpen(t Tables) error {
	raw, ok := t["quest.tbl"]
	if !ok {
		return fmt.Errorf("quest.tbl is missing from the game files")
	}
	tab, err := tbl.Read(raw)
	if err != nil {
		return err
	}
	if tab.Stride < questEnd+questDateField {
		return fmt.Errorf("quest.tbl records are %d bytes, smaller than expected", tab.Stride)
	}
	for _, row := range tab.Rows {
		if page := tbl.Int(row, questPage); page < 1 || page > 9 {
			continue
		}
		if err := tbl.SetText(row, questStart, questDateField, PermanentStart); err != nil {
			return err
		}
		if err := tbl.SetText(row, questEnd, questDateField, PermanentEnd); err != nil {
			return err
		}
	}
	t["quest.tbl"] = tab.Bytes()
	return nil
}

// EventEdit is how one event is shown.
type EventEdit struct {
	Quest, Page, Type int32
	Areas             map[int32]bool // the event's battles to keep; the others are removed
	NoGroups          bool           // stage by stage: the battles are not grouped by difficulty
}

// Field positions in quest_area.tbl.
const (
	areaQuestField = 0x04
	areaGroupField = 0xC20
	questManageID  = 0x04 // quest.tbl: the battle the island starts
)

// EventsOpen shows these events all year on the chosen pages.
func EventsOpen(edits []EventEdit, scenes map[int32]bool) Rule {
	return Rule{
		Name:   "events open",
		Reason: "The events had start and end dates from when the game was online. The chosen ones now stay open until 2037-12-31 on the page set in the settings. Battles of difficulty groups left out are removed, events whose difficulty picker cannot remember the choice become quests with a difficulty list, and missing opening scenes are skipped.",
		Apply: func(t Tables) error {
			byQuest := map[int32]EventEdit{}
			for _, e := range edits {
				byQuest[e.Quest] = e
			}
			quests, err := tbl.Read(t["quest.tbl"])
			if err != nil {
				return fmt.Errorf("quest.tbl: %w", err)
			}
			areas, err := tbl.Read(t["quest_area.tbl"])
			if err != nil {
				return fmt.Errorf("quest_area.tbl: %w", err)
			}
			if quests.Stride < questEnd+questDateField || areas.Stride < areaGroupField+4 {
				return fmt.Errorf("quest tables are smaller than expected")
			}
			found := 0
			for _, row := range quests.Rows {
				e, ok := byQuest[tbl.Int(row, 0)]
				if !ok {
					continue
				}
				found++
				if err := tbl.SetText(row, questStart, questDateField, PermanentStart); err != nil {
					return err
				}
				if err := tbl.SetText(row, questEnd, questDateField, PermanentEnd); err != nil {
					return err
				}
				tbl.SetInt(row, questPage, e.Page)
				tbl.SetInt(row, questType, e.Type)
				if !scenes[tbl.Int(row, questScene)] {
					tbl.SetInt(row, questScene, 0)
				}
			}
			if found != len(byQuest) {
				return fmt.Errorf("%d event quests are not in quest.tbl", len(byQuest)-found)
			}
			kept := areas.Rows[:0]
			for _, row := range areas.Rows {
				e, ok := byQuest[tbl.Int(row, areaQuestField)]
				if ok && !e.Areas[tbl.Int(row, 0)] {
					continue
				}
				if ok && e.NoGroups {
					tbl.SetInt(row, areaGroupField, 0)
				}
				kept = append(kept, row)
			}
			areas.Rows = kept
			t["quest.tbl"], t["quest_area.tbl"] = quests.Bytes(), areas.Bytes()
			return nil
		},
	}
}

// EventDates writes the windows of dated events into quest.tbl; the game
// shows an event only inside its window, by the server clock it gets.
func EventDates(dates map[int32][2]string) Rule {
	return Rule{
		Name:   "event dates",
		Reason: "Events with a start or end in the settings get those dates (in UTC, the clock the game gets) instead of staying open.",
		Apply: func(t Tables) error {
			quests, err := tbl.Read(t["quest.tbl"])
			if err != nil {
				return fmt.Errorf("quest.tbl: %w", err)
			}
			for _, row := range quests.Rows {
				if d, ok := dates[tbl.Int(row, 0)]; ok {
					if err := tbl.SetText(row, questStart, questDateField, d[0]); err != nil {
						return err
					}
					if err := tbl.SetText(row, questEnd, questDateField, d[1]); err != nil {
						return err
					}
				}
			}
			t["quest.tbl"] = quests.Bytes()
			return nil
		},
	}
}

// Join applies several rules as one.
func Join(rules ...Rule) Rule {
	return Rule{
		Name:   "per player",
		Reason: "Rules that depend on the player or the date.",
		Apply: func(t Tables) error {
			for _, r := range rules {
				if err := r.Apply(t); err != nil {
					return fmt.Errorf("%s: %w", r.Name, err)
				}
			}
			return nil
		},
	}
}

// EventStages points each stage by stage island (quest -> area) at the
// player's next stage.
func EventStages(stages map[int32]int32) Rule {
	return Rule{
		Name:   "event stages",
		Reason: "A stage by stage event starts the battle its quest names. It is set to the first stage the player has not won yet.",
		Apply: func(t Tables) error {
			quests, err := tbl.Read(t["quest.tbl"])
			if err != nil {
				return fmt.Errorf("quest.tbl: %w", err)
			}
			for _, row := range quests.Rows {
				if a, ok := stages[tbl.Int(row, 0)]; ok {
					tbl.SetInt(row, questManageID, a)
				}
			}
			t["quest.tbl"] = quests.Bytes()
			return nil
		},
	}
}
