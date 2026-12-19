package masters

import (
	"encoding/binary"

	"revival/internal/tbl"
)

// InventedBattleTables builds a tiny made-up world in the game's table
// format, for tests. Nothing in it comes from the game.
//
//	Quest 1: area 1 (the tutorial, 1 round).
//	Quest 2: area 2 (2 rounds: 1-2 of enemies 501/502 at rank 1-2, then boss 503)
//	         and area 3 (1 round).
//	Enemy 501: 10 exp, 5 Bits, may drop card 88 or item 8 (rank 1) / 9 (rank 2).
//	Enemy 502: 20 exp, 7 Bits, drops nothing.
//	Enemy 503: 50 exp, 30 Bits, may drop item 8.
//	Quest 3: a Daily island quest (type 10, events page) with area 4
//	         (1 round of enemy 502, 2 energy; reward 10 premium currency).
//	Quest 4: an event (type 4, events page) with stage 5, then stage 6
//	         (needs 5 won), both 1 round of enemy 502 at 2 energy, in
//	         difficulty groups 7 and 8; stage 6 gives item 28 on its first win.
//	Quest 2 allows auto battle once an area is cleared.
//	Area 2 first clear: 20 premium currency and item 28.
//	Levels: 2 at 100 exp, 3 at 300, 4 at 99999 (the end).
func InventedBattleTables() map[string][]byte {
	t := map[string][]byte{}
	t["quest.tbl"] = rows(0x45C, []map[int]int32{
		{0: 1, questType: 0, questPage: 1},
		{0: 2, questType: 0, questPage: 1, questAuto: 1},
		{0: 3, questType: questTypeDaily, questPage: 0},
		{0: 4, questType: questTypeEventS, questPage: 0, questManage: 5},
	})
	t["quest_area.tbl"] = rows(0x1038, []map[int]int32{
		{0: 1, areaQuest: 1, areaRounds: 1, areaEnergy: 3},
		{0: 2, areaQuest: 2, areaRounds: 2, areaEnergy: 4},
		{0: 3, areaQuest: 2, areaRounds: 1, areaEnergy: 5},
		{0: 4, areaQuest: 3, areaRounds: 1, areaEnergy: 2},
		{0: 5, areaQuest: 4, areaRounds: 1, areaEnergy: 2, areaGroup: 7},
		{0: 6, areaQuest: 4, areaRounds: 1, areaEnergy: 2, areaGroup: 8, areaBefore: 5},
	})
	t["enemy_tableset.tbl"] = rows(32, []map[int]int32{
		{0: 1, 4: 1, 8: -1, 12: 1, 16: 1, 20: 1, 24: 1, 28: 1},
		{0: 2, 4: 2, 8: -1, 12: 2, 16: 1, 20: 2, 24: 1, 28: 2},
		{0: 3, 4: 2, 8: 2, 12: 3, 16: 1, 20: 1, 24: 1, 28: 1},
		{0: 4, 4: 3, 8: -1, 12: 2, 16: 1, 20: 1, 24: 1, 28: 1},
		{0: 5, 4: 4, 8: -1, 12: 4, 16: 1, 20: 1, 24: 1, 28: 1},
		{0: 6, 4: 5, 8: -1, 12: 4, 16: 1, 20: 1, 24: 1, 28: 1},
		{0: 7, 4: 6, 8: -1, 12: 4, 16: 1, 20: 1, 24: 1, 28: 1},
	})
	t["enemy_encount.tbl"] = rows(32, []map[int]int32{
		{0: 1, 4: 1, 8: 501, 20: -1, 28: -1},
		{0: 2, 4: 2, 8: 501, 20: -1, 28: -1},
		{0: 3, 4: 2, 8: 502, 20: -1, 28: -1},
		{0: 4, 4: 3, 8: 503, 20: 1, 28: -1},
		{0: 5, 4: 4, 8: 502, 20: -1, 28: -1},
	})
	enemy := func(id, exp, bits, card, cardRate, itemRate int32) map[int]int32 {
		f := func(i int) int { return enemyBase + 4*i }
		return map[int]int32{0: id, f(0): 1, f(7): exp, f(8): bits, f(10): card, f(11): cardRate, f(12): 1, f(13): itemRate}
	}
	t["enemy_param.tbl"] = rows(enemyBase+16*4, []map[int]int32{
		enemy(501, 10, 5, 88, 5000, 2000),
		enemy(502, 20, 7, 0, 0, 0),
		enemy(503, 50, 30, 88, 0, 3000),
	})
	t["enemy_dropset.tbl"] = rows(44, []map[int]int32{{0: 1, 4: 8, 8: 9}})
	t["enemy_rankset.tbl"] = rows(44, []map[int]int32{
		{0: 1, 4: 1, 8: 1, 28: 10000, 32: 10000, 36: 10000, 40: 10000},
		{0: 2, 4: 1, 8: 2, 28: 20000, 32: 15000, 36: 10000, 40: 10000},
	})
	t["quest_reward.tbl"] = rows(24, []map[int]int32{
		{0: 1, 4: 2, 8: 7, 12: 0, 16: 20},
		{0: 2, 4: 2, 8: 2, 12: 28, 16: 1},
		{0: 3, 4: 4, 8: 7, 12: 0, 16: 10},
		{0: 4, 4: 4, 8: 3, 12: 0, 16: 999, rewardDeleted: 1}, // removed: never given
		{0: 5, 4: 6, 8: 2, 12: 28, 16: 1},
	})
	t["exp_table.tbl"] = rows(20, []map[int]int32{
		{0: 1, 4: 1, 8: 0, 12: 0}, {0: 2, 4: 2, 8: 100, 12: 100},
		{0: 3, 4: 3, 8: 200, 12: 300}, {0: 4, 4: 4, 8: 99699, 12: 99999},
	})
	t["parameter_table.tbl"] = rows(20, []map[int]int32{
		{0: 1, 4: 1, 8: 15, 12: 10}, {0: 2, 4: 2, 8: 16, 12: 11},
		{0: 3, 4: 3, 8: 17, 12: 11}, {0: 4, 4: 4, 8: 18, 12: 12},
	})
	return t
}

// rows builds a table whose records hold the given 32-bit fields.
// InventedShopTables builds a made-up shop: product 1 sells one item 2 for
// 75, product 7 sells ten of item 8 for 100, product 123 sells one item 33
// for 90, and product 99 is a pack (no single item).
func InventedShopTables() map[string][]byte {
	t := map[string][]byte{}
	t["shop_product.tbl"] = rows(productDeleted+4, []map[int]int32{
		{0: 1, productItem: 2, productQuantity: 1, productPrice: 75},
		{0: 7, productItem: 8, productQuantity: 10, productPrice: 100},
		{0: 123, productItem: 33, productQuantity: 1, productPrice: 90},
		{0: 99, productItem: -1, productQuantity: -1, productPrice: 500},
	})
	return t
}

// InventedGrowthTables builds made-up card growth tables:
//
//	Card 5: type 1, rarity 0, leader capacity 1, limit 10, attribute 1, up to 4 limit breaks.
//	Card 6 and 7: like 5 but attribute 2.
//	Card 88: rarity 2, leader capacity 2, limit 20, attribute 1.
//	Card 300: limit 30, numbers 80/60/50/40/30 (what card 5 evolves into).
//	Growth per level: type 1 adds 2/1/1/1/1, type 2 adds 3/2/2/2/2.
//	Card level n needs (n-1)*200 total exp, up to level 40.
//	Evolution 1: card 5 -> 300; slot 1 any attribute 2 card, slot 2 a card 88
//	(by species), both level 1+; uses 2 of item 8.
//	Limit break: card 88 with one more card 88; card 5 needs card 6 (not supported).
func InventedGrowthTables() map[string][]byte {
	t := map[string][]byte{}
	card := func(id, limit, attr, rarity, capacity int32, stats [5]int32) map[int]int32 {
		m := map[int]int32{0: id, cardKey: id, cardType: 1, cardRarity: rarity, cardLeaderCapacity: capacity,
			cardLevelLimit: limit, cardAttribute: attr, cardImage: id, cardExceedPoints: 4, cardExceedGrowthType: 2}
		for i, off := range []int{cardHP, cardAttack, cardSpeed, cardDefense, cardSupport} {
			m[off] = stats[i]
		}
		return m
	}
	small := [5]int32{40, 20, 30, 20, 10}
	t["card.tbl"] = rows(cardExceedGrowthType+4, []map[int]int32{
		card(5, 10, 1, 0, 1, small), card(6, 10, 2, 0, 1, small), card(7, 10, 2, 0, 1, small),
		card(88, 20, 1, 2, 2, [5]int32{70, 60, 40, 40, 50}), card(300, 30, 1, 3, 3, [5]int32{80, 60, 50, 40, 30}),
	})
	var grow []map[int]int32
	for typ := int32(1); typ <= 2; typ++ {
		for zone := int32(0); zone < 3; zone++ {
			grow = append(grow, map[int]int32{0: typ*10 + zone, 4: typ, 8: 0, 12: zone,
				0x10: typ + 1, 0x14: typ, 0x18: typ, 0x1C: typ, 0x20: typ})
		}
	}
	t["card_levelup_param.tbl"] = rows(0x24, grow)
	var levels []map[int]int32
	for n := int32(1); n <= 40; n++ {
		levels = append(levels, map[int]int32{0: n, 4: n, 8: 200, 12: (n - 1) * 200})
	}
	t["card_exp_table.tbl"] = rows(0x10, levels)
	evo := map[int]int32{0: 1, 4: 5, 8: 300, 13 * 4: 8, 14 * 4: 2}
	for s := 0; s < 5; s++ {
		evo[(3+s)*4], evo[(8+s)*4] = -1, 0
	}
	evo[3*4], evo[8*4] = 2, 1 // slot 1: attribute 2, level 1
	t["card_evolution.tbl"] = rows(64, []map[int]int32{evo})
	t["card_evolution_material.tbl"] = rows(20, []map[int]int32{
		{0: 1, 4: 1, 8: 2, 12: 88, 16: 1}, // slot 2: card 88, level 1
		{0: 2, 4: 1, 8: 0, 12: 0, 16: 0},  // an unused placeholder row
	})
	t["card_exceed_limit.tbl"] = rows(48, []map[int]int32{
		{0: 1, 4: 88, 8: 88, 12: 0, 16: 88, 36: -1, 40: -1},
		{0: 2, 4: 5, 8: 5, 12: 0, 16: 6, 36: -1, 40: -1},
	})
	return t
}

func rows(stride int, records []map[int]int32) []byte {
	b := make([]byte, 32+stride*len(records))
	binary.LittleEndian.PutUint32(b, tbl.Magic)
	binary.LittleEndian.PutUint32(b[8:], uint32(len(records)))
	for i, rec := range records {
		for off, v := range rec {
			binary.LittleEndian.PutUint32(b[32+i*stride+off:], uint32(v))
		}
	}
	return b
}
