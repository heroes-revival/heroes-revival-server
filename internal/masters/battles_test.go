package masters

import "testing"

func invented(t *testing.T) *Battles {
	t.Helper()
	b, err := LoadBattles(InventedBattleTables())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStoryOrderAndLevels(t *testing.T) {
	b := invented(t)
	none := func(int32) bool { return false }
	only := func(ids ...int32) func(int32) bool {
		return func(a int32) bool {
			for _, id := range ids {
				if a == id {
					return true
				}
			}
			return false
		}
	}
	if b.FirstStoryArea() != 1 || b.Unlocked(2, none) || !b.Unlocked(2, only(1)) || b.Unlocked(3, only(1)) || !b.Unlocked(3, only(2)) {
		t.Fatal("story areas must open one after the other")
	}
	if !b.Unlocked(3, only(3)) {
		t.Fatal("a cleared area stays open")
	}
	for total, want := range map[int64]int64{0: 1, 99: 1, 100: 2, 299: 2, 300: 3} {
		if got, ok := b.LevelFor(total); !ok || got != want {
			t.Fatalf("LevelFor(%d) = %d %v, want %d", total, got, ok, want)
		}
	}
	if _, ok := b.LevelFor(99999); ok {
		t.Fatal("experience past the last level must be refused")
	}
	if p, ok := b.Params(2); !ok || p.MaxEnergy != 16 {
		t.Fatalf("level 2 limits: %+v", p)
	}
	if got := b.FirstClear(2); len(got) != 2 || got[0] != (Reward{Type: 7, Count: 20}) {
		t.Fatalf("first clear rewards: %+v", got)
	}
}

func TestLineups(t *testing.T) {
	r, err := invented(t).Rules(2)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		enemies []int32
		ok      bool
	}{
		{[]int32{501, 503}, true},
		{[]int32{501, 502, 503}, true},
		{[]int32{503}, false},                // round 1 is missing
		{[]int32{501, 501, 501, 503}, false}, // at most two in round 1
		{[]int32{503, 501}, false},           // wrong order
		{[]int32{501, 999}, false},           // not in this area
	} {
		if got := r.ValidLineup(c.enemies); got != c.ok {
			t.Errorf("ValidLineup(%v) = %v, want %v", c.enemies, got, c.ok)
		}
	}
}

func TestRewardChecks(t *testing.T) {
	r, err := invented(t).Rules(2)
	if err != nil {
		t.Fatal(err)
	}
	v := []int32{501, 503}
	// 501 at rank 1 gives 10 exp / 5 Bits, at rank 2 20 exp / 7 Bits; 503 gives 50 / 30.
	for _, c := range []struct {
		name string
		got  Result
		ok   bool
	}{
		{"rank 1", Result{Exp: 60, Bits: 35}, true},
		{"rank 2", Result{Exp: 70, Bits: 37}, true},
		{"fewer Bits is fine", Result{Exp: 60, Bits: 0}, true},
		{"too many Bits", Result{Exp: 60, Bits: 36}, false},
		{"impossible exp", Result{Exp: 65, Bits: 1}, false},
		{"card from 501", Result{Exp: 60, Bits: 1, Cards: []int32{88}}, true},
		{"503 never drops its card", Result{Exp: 60, Bits: 1, Cards: []int32{88, 88}}, false},
		{"one item each", Result{Exp: 60, Bits: 1, Items: []int32{8, 8}}, true},
		{"card and item from different enemies", Result{Exp: 60, Bits: 1, Cards: []int32{88}, Items: []int32{8}}, true},
		{"item 9 needs rank 2", Result{Exp: 60, Bits: 1, Items: []int32{9}}, false},
		{"item 9 at rank 2", Result{Exp: 70, Bits: 1, Items: []int32{9}}, true},
		{"501 cannot drop twice", Result{Exp: 70, Bits: 1, Cards: []int32{88}, Items: []int32{9}}, false},
		{"more drops than enemies", Result{Exp: 60, Bits: 1, Items: []int32{8, 8, 8}}, false},
	} {
		err := r.Check(v, c.got)
		if (err == nil) != c.ok {
			t.Errorf("%s: Check(%+v) = %v, want ok=%v", c.name, c.got, err, c.ok)
		}
	}
}

func TestUnknownAreaIsRefused(t *testing.T) {
	if _, err := invented(t).Rules(42); err == nil {
		t.Fatal("an area that is not in the files must be refused")
	}
}
