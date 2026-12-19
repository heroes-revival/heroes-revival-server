package httpserver

import "testing"

func TestAlbum(t *testing.T) {
	h := newHarness(t, "refuse")
	c := h.env.Cards[88]
	c.BookID = 3
	h.env.Cards[88] = c
	h.call("registAPI", "tutorial_complete", firstTeam)
	h.env.Config.Gifts = nil
	login := func() string {
		_, out := h.call("homeAPI", "login", `{"apiID":0}`)
		return result(t, out)["card_book"].(string)
	}
	if b := login(); b != "" {
		t.Fatalf("no album card owned yet: %q", b)
	}
	h.call("gashaAPI", "buy", `{"apiID":25,"gasha_id":"4","multiple":0,"offer_id":0,"free":1}`) // the tutorial gift, card 88
	if b := login(); b != "002" {
		t.Fatalf("after card 88 (album place 3): %q", b)
	}
	var id int64
	for _, card := range h.store.View().Cards {
		if card.CardID == 88 {
			id = card.ID
		}
	}
	if code, out := h.call("cardAPI", "sell", `{"apiID":12,"sell_list":[{"user_card_id":`+itoa(int(id))+`}]}`); code != 200 {
		t.Fatalf("sell: %d %v", code, out)
	}
	if b := login(); b != "002" {
		t.Fatalf("a sold card stays in the album: %q", b)
	}
}
