package bundle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"revival/internal/tbl"
)

// The game reads quests and quest areas from quest.json and quest_area.json
// when the bundle has them. Only that form carries some quest fields:
// auto battle, a minimum player level and leagues. So the last rule turns
// the two tables into JSON, with those fields added where wanted, and can
// append new quests and areas.

// Field is one JSON key of a converted row: an int32 or a text read from the
// table, or a single byte (flags).
type field struct {
	key    string
	offset int
	size   int // text size; 0 = int32; -1 = one byte
}

var questFields = []field{
	{"id", 0x00, 0}, {"type", questType, 0}, {"background_image_id", 0x40C, 0}, {"event_skit_id", 0x414, 0},
	{"event_skit_count", 0x418, 0}, {"banner_id", 0x41C, 0}, {"ranking_id", 0x420, 0}, {"pattern_id", 0x410, 0},
	{"manage_id", 0x04, 0}, {"max_energy", 0x424, 0}, {"world_map_page", questPage, 0}, {"name", 0x08, 0x3FE},
	{"start_date", questStart, questDateField}, {"end_date", questEnd, questDateField},
}

var areaFields = []field{
	{"id", 0x00, 0}, {"quest_id", 0x04, 0}, {"background_image_id", 0xC0C, 0}, {"round", 0xC10, 0},
	{"use_ap", 0xC14, 0}, {"scenario_id", areaGroupField, 0}, {"pop_up_table_flag", 0xC1C, -1}, {"manage_id", 0x08, 0},
	{"scenario_flg", 0x1022, -1}, {"before_quest_area_id", 0x1024, 0}, {"end_production_flag", 0x1028, 0},
	{"max_items", 0x102C, 0}, {"max_digimon", 0x1030, 0}, {"max_drops", 0x1034, 0},
	{"name", 0x0C, 0x3FE}, {"caption", 0x40A, 0x802}, {"scenario_name", 0xC24, 0x3FE},
}

// Row is a JSON row as ordered key/value pairs, so the bundle stays
// byte-for-byte the same for the same input.
type Row []KV

// KV is one key and value of a Row.
type KV struct {
	Key   string
	Value any
}

func (r Row) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, kv := range r {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(kv.Key)
		v, err := json.Marshal(kv.Value)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Get returns a row's value for key.
func (r Row) Get(key string) (any, bool) {
	for _, kv := range r {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return nil, false
}

func (r Row) id() int32 {
	v, _ := r.Get("id")
	n, _ := v.(int32)
	return n
}

func toRows(raw []byte, name string, fields []field) ([]Row, error) {
	tab, err := tbl.Read(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	need := 0
	for _, f := range fields {
		end := f.offset + max(f.size, 4)
		if f.size == -1 {
			end = f.offset + 1
		}
		need = max(need, end)
	}
	if tab.Stride < need {
		return nil, fmt.Errorf("%s records are %d bytes, smaller than expected", name, tab.Stride)
	}
	var rows []Row
	for _, r := range tab.Rows {
		row := make(Row, 0, len(fields)+3)
		for _, f := range fields {
			switch f.size {
			case 0:
				row = append(row, KV{f.key, tbl.Int(r, f.offset)})
			case -1:
				row = append(row, KV{f.key, int32(r[f.offset])})
			default:
				row = append(row, KV{f.key, tbl.Text(r, f.offset, f.size)})
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func tableJSON(rows []Row) ([]byte, error) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].id() < rows[j].id() })
	return json.Marshal(map[string][]Row{"table": rows})
}

// QuestExtras are added quest fields and new rows for QuestsAsJSON.
type QuestExtras struct {
	// Fields adds keys to existing quests, by quest id.
	Fields map[int32]Row
	// Quests and Areas are new rows (complete, in the game's key names).
	Quests, Areas []Row
}

// QuestsAsJSON turns quest.tbl and quest_area.tbl into quest.json and
// quest_area.json, adding extras. It must be the last rule that touches
// quests.
func QuestsAsJSON(extras QuestExtras) Rule {
	return Rule{
		Name:   "quests as JSON",
		Reason: "Auto battle, minimum levels and new quest kinds exist only in the JSON form of the quest tables.",
		Apply: func(t Tables) error {
			quests, err := toRows(t["quest.tbl"], "quest.tbl", questFields)
			if err != nil {
				return err
			}
			areas, err := toRows(t["quest_area.tbl"], "quest_area.tbl", areaFields)
			if err != nil {
				return err
			}
			seen := map[int32]bool{}
			for i, q := range quests {
				seen[q.id()] = true
				quests[i] = append(q, extras.Fields[q.id()]...)
			}
			for _, q := range extras.Quests {
				if seen[q.id()] {
					return fmt.Errorf("new quest %d already exists", q.id())
				}
				seen[q.id()] = true
				quests = append(quests, q)
			}
			seenArea := map[int32]bool{}
			for _, a := range areas {
				seenArea[a.id()] = true
			}
			for _, a := range extras.Areas {
				if seenArea[a.id()] {
					return fmt.Errorf("new quest area %d already exists", a.id())
				}
				seenArea[a.id()] = true
				areas = append(areas, a)
			}
			if t["quest.json"], err = tableJSON(quests); err != nil {
				return err
			}
			if t["quest_area.json"], err = tableJSON(areas); err != nil {
				return err
			}
			delete(t, "quest.tbl")
			delete(t, "quest_area.tbl")
			return nil
		},
	}
}

// AutoBattle allows auto battle (in battles already won) in these quests.
func AutoBattle(quests []int32) map[int32]Row {
	out := map[int32]Row{}
	for _, q := range quests {
		out[q] = Row{{"autobattle_mode", int32(1)}}
	}
	return out
}
