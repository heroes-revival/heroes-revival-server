package masters

import (
	"encoding/binary"
	"testing"

	"revival/internal/tbl"
)

func TestCardsReadsStartingNumbers(t *testing.T) {
	const stride = 0x80
	b := make([]byte, 32+stride)
	binary.LittleEndian.PutUint32(b, tbl.Magic)
	binary.LittleEndian.PutUint32(b[8:], 1)
	row := b[32:]
	for off, v := range map[int]uint32{0: 7, cardLevelLimit: 15, cardHP: 40, cardAttack: 30, cardSpeed: 20, cardDefense: 10, cardSupport: 5, cardPrice: 12} {
		binary.LittleEndian.PutUint32(row[off:], v)
	}
	cards, err := Cards(b)
	if err != nil {
		t.Fatal(err)
	}
	if got := cards[7]; got != (CardStats{LevelLimit: 15, HP: 40, Attack: 30, Speed: 20, Defense: 10, Support: 5, Price: 12}) {
		t.Fatalf("got %+v", got)
	}
}
