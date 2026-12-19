// Package masters reads facts about the game (cards, quests, ...) from the
// tables in the player's game files, so the server never ships game content.
package masters

import (
	"fmt"

	"revival/internal/tbl"
)

// CardStats are a card's starting numbers at level 1.
type CardStats struct {
	LevelLimit, HP, Attack, Speed, Defense, Support int64
	Price                                           int64 // Bits per level when sold
	BookID                                          int64 // place in the album; 0 = not in it
	Rarity                                          int64 // 0 to 9 (stars minus one)
}

// Field positions in card.tbl (see docs/data-formats.md).
const (
	cardLevelLimit = 0x30
	cardHP         = 0x34
	cardAttack     = 0x38
	cardSpeed      = 0x3C
	cardDefense    = 0x40
	cardSupport    = 0x44
	cardPrice      = 0x7C
)

// Cards reads card.tbl into a map from card id to its starting numbers.
func Cards(raw []byte) (map[int64]CardStats, error) {
	t, err := tbl.Read(raw)
	if err != nil {
		return nil, fmt.Errorf("card.tbl: %w", err)
	}
	if len(t.Rows) > 0 && t.Stride < cardPrice+4 {
		return nil, fmt.Errorf("card.tbl records are %d bytes, smaller than expected", t.Stride)
	}
	out := make(map[int64]CardStats, len(t.Rows))
	for _, r := range t.Rows {
		out[int64(tbl.Int(r, 0))] = CardStats{
			LevelLimit: int64(tbl.Int(r, cardLevelLimit)),
			HP:         int64(tbl.Int(r, cardHP)),
			Attack:     int64(tbl.Int(r, cardAttack)),
			Speed:      int64(tbl.Int(r, cardSpeed)),
			Defense:    int64(tbl.Int(r, cardDefense)),
			Support:    int64(tbl.Int(r, cardSupport)),
			Price:      int64(tbl.Int(r, cardPrice)),
			BookID:     int64(tbl.Int(r, cardBookID)), // positions shared with growth.go
			Rarity:     int64(tbl.Int(r, cardRarity)),
		}
	}
	return out, nil
}
