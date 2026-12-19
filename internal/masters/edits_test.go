package masters

import (
	"strings"
	"testing"
	"time"

	"revival/internal/tbl"
)

func i32(v int32) *int32 { return &v }

// editable are the invented battle tables plus cards and items.
func editable() map[string][]byte {
	t := InventedBattleTables()
	t["card.tbl"] = InventedGrowthTables()["card.tbl"]
	t["item.tbl"] = rows(itemImage+4, []map[int]int32{{0: 8}, {0: 9}, {0: 28}, {0: 40}})
	return t
}

func TestEditTables(t *testing.T) {
	tables := editable()
	err := EditTables(tables, TableEdits{
		Enemies:  []EnemyEdit{{Enemy: 502, Card: i32(88), CardChance: i32(4000), ItemSet: i32(7), ItemChance: i32(2500), Bits: i32(70)}},
		ItemSets: map[int32][10]int32{7: {40, 40, 40, 40, 40, 40, 40, 40, 40, 9}, 1: {28}},
		Rewards:  map[int32][]RewardEdit{4: {{Type: 2, Object: 40, Count: 3}}, 6: {}},
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadBattles(tables)
	if err != nil {
		t.Fatal(err)
	}
	if card, ok := b.CanDropCard(502); !ok || card != 88 {
		t.Fatal("enemy 502 now drops card 88")
	}
	if e := b.enemies[502]; e.bits != 70 || e.exp != 20 || e.dropset != 7 || e.itemRate != 2500 {
		t.Fatalf("enemy 502 changed fields only: %+v", e)
	}
	if b.dropsets[7][0] != 40 || b.dropsets[7][9] != 9 || b.dropsets[1][0] != 28 || b.dropsets[1][1] != 0 {
		t.Fatalf("item sets: %v %v", b.dropsets[7], b.dropsets[1])
	}
	if r := b.FirstClear(4); len(r) != 1 || r[0].ObjectID != 40 || r[0].Count != 3 {
		t.Fatalf("area 4 rewards replaced: %v", r)
	}
	if len(b.FirstClear(6)) != 0 || len(b.FirstClear(2)) != 2 {
		t.Fatal("area 6 emptied, area 2 untouched")
	}
	// The same settings give the same bytes (the game would download again otherwise).
	same := func() map[string][]byte {
		x := editable()
		if err := EditTables(x, TableEdits{ItemSets: map[int32][10]int32{7: {40}, 3: {9}, 1: {28}},
			Rewards: map[int32][]RewardEdit{4: {{2, 40, 3}}, 6: {}, 2: {{7, 0, 5}}}}); err != nil {
			t.Fatal(err)
		}
		return x
	}
	a, b2 := same(), same()
	for _, name := range []string{"quest_reward.tbl", "enemy_dropset.tbl"} {
		if string(a[name]) != string(b2[name]) {
			t.Fatalf("%s differs between two runs", name)
		}
	}
	if r, _ := tbl.Read(a["quest_reward.tbl"]); len(r.Rows) != 2 {
		t.Fatalf("rewards rows: %d", len(r.Rows))
	}

	for name, bad := range map[string]TableEdits{
		"enemy 999":      {Enemies: []EnemyEdit{{Enemy: 999}}},
		"card 77":        {Enemies: []EnemyEdit{{Enemy: 501, Card: i32(77)}}},
		"item set 5":     {Enemies: []EnemyEdit{{Enemy: 501, ItemSet: i32(5)}}},
		"item 12":        {ItemSets: map[int32][10]int32{3: {12}}},
		"area 77":        {Rewards: map[int32][]RewardEdit{77: {}}},
		"item 13 is not": {Rewards: map[int32][]RewardEdit{4: {{2, 13, 1}}}},
	} {
		fresh := editable()
		if err := EditTables(fresh, bad); err == nil || !strings.Contains(err.Error(), strings.Fields(name)[0]) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEventWindows(t *testing.T) {
	at := func(s string) time.Time { v, _ := time.Parse("2006-01-02 15:04", s); return v }
	once := EventChoice{From: at("2026-12-24 18:00"), Until: at("2026-12-26 00:00")}
	for when, open := range map[string]bool{"2026-12-24 17:59": false, "2026-12-24 18:00": true, "2026-12-25 23:59": true, "2026-12-26 00:00": false, "2027-12-25 00:00": false} {
		if once.OpenAt(at(when)) != open {
			t.Errorf("once at %s: want %v", when, open)
		}
	}
	yearly := EventChoice{From: at("2020-12-20 00:00"), Until: at("2020-01-06 00:00"), EveryYear: true}
	for when, open := range map[string]bool{"2026-12-19 23:00": false, "2026-12-31 10:00": true, "2027-01-05 10:00": true, "2027-01-06 00:00": false, "2031-12-25 00:00": true} {
		if yearly.OpenAt(at(when)) != open {
			t.Errorf("yearly at %s: want %v", when, open)
		}
	}
	if from, until := yearly.Window(at("2027-03-01 00:00")); from != at("2027-12-20 00:00") || until != at("2028-01-06 00:00") {
		t.Errorf("after the window the next one comes: %v %v", from, until)
	}
	if !(EventChoice{}).OpenAt(at("2026-01-01 00:00")) {
		t.Error("no dates: always open")
	}
	tables := InventedBattleTables()
	if _, err := LoadEvents(tables, []EventChoice{{Quest: 4, From: at("2026-12-24 18:00")}}); err == nil {
		t.Error("the page 0 anchor cannot have dates")
	}
}
