package game

import (
	"slices"
	"strings"

	"revival/internal/save"
)

// syncAlbum records the album places of the cards the player owns now.
func syncAlbum(ctx *Ctx, a *save.Account) {
	for _, c := range a.Cards {
		book := ctx.Cards[c.CardID].BookID
		if book <= 0 || book > 4000 {
			continue
		}
		if i, found := slices.BinarySearch(a.Album, book); !found {
			a.Album = slices.Insert(a.Album, i, book)
		}
	}
}

// albumString is the album as the game reads it: one character per album
// place, "2" for a card the player has owned, "0" otherwise.
func albumString(ctx *Ctx, a *save.Account) string {
	owned := slices.Clone(a.Album)
	for _, c := range a.Cards {
		if book := ctx.Cards[c.CardID].BookID; book > 0 && book <= 4000 && !slices.Contains(owned, book) {
			owned = append(owned, book)
		}
	}
	if len(owned) == 0 {
		return ""
	}
	b := []byte(strings.Repeat("0", int(slices.Max(owned))))
	for _, book := range owned {
		b[book-1] = '2'
	}
	return string(b)
}
