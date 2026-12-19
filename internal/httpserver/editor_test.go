package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"revival/internal/game"
	"revival/internal/save"
)

func editorHarness(t *testing.T) *harness {
	h := newHarness(t, "answer_empty")
	h.env.EditorCards = []game.EditorCard{{ID: 88, Name: "Example", Stars: 3, LevelLimit: 20, Picture: "card_0001.png"}}
	h.env.EditorItems = []game.EditorItem{{ID: 2, Name: "Example item"}, {ID: 8, Name: "Other item"}}
	return h
}

func (h *harness) edit(body string) (int, map[string]any) {
	h.t.Helper()
	resp, err := http.Post(h.srv.URL+EditorPath+"change", "application/json", strings.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (h *harness) backups() int {
	found, _ := filepath.Glob(filepath.Join(h.store.Dir(), "backups", "account-*.json"))
	return len(found)
}

func TestEditorChangesTheAccount(t *testing.T) {
	h := editorHarness(t)
	if err := h.store.Update(func(a *save.Account) error {
		a.AddCard(save.Card{CardID: 5, Level: 1})
		a.AddItems(2, 7)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before := h.backups()
	code, out := h.edit(`{"name":" Tamer ","level":3,"bits":5000,"coins":900,"friend_points":40,"box_slots":2,
		"cards":[{"card":88,"level":0,"count":2},{"card":88,"level":4,"count":1}],"items":[{"item":2,"count":0},{"item":8,"count":12}]}`)
	if code != 200 {
		t.Fatalf("got %d %v", code, out)
	}
	a := h.store.View()
	if a.Name != "Tamer" || a.Level != 3 || a.Exp != 300 || a.Bits != 5000 || a.Coins != 900 || a.FriendPoints != 40 {
		t.Fatalf("not applied: %+v", a)
	}
	if len(a.Cards) != 4 || a.Slots != 4 {
		t.Fatalf("%d cards, %d slots; the box should grow to fit 4", len(a.Cards), a.Slots)
	}
	gain, err := h.env.Growth.StatGain(88, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if c := a.Cards[1]; c.Level != 20 || c.Exp != 19*200 || c.HP != 70+gain[0] || c.LevelLimit != 20 || c.ID == a.Cards[2].ID {
		t.Fatalf("top level card: %+v", c)
	}
	if a.Cards[3].Level != 4 {
		t.Fatalf("level 4 card: %+v", a.Cards[3])
	}
	if a.Items[0].Count != 0 || a.Items[1] != (save.Item{ID: 8, Count: 12}) {
		t.Fatalf("items: %+v", a.Items)
	}
	if h.backups() != before+1 {
		t.Fatal("no backup was kept")
	}
}

func TestEditorRefusesWhatWouldBreakTheAccount(t *testing.T) {
	h := editorHarness(t)
	if code, out := h.edit(`{"cards":[{"card":88,"level":0,"count":1}]}`); code != 400 || !strings.Contains(out["error"].(string), "tutorial") {
		t.Fatalf("cards before the tutorial: %d %v", code, out)
	}
	if err := h.store.Update(func(a *save.Account) error { a.AddCard(save.Card{CardID: 5, Level: 1}); a.Bits = 3; return nil }); err != nil {
		t.Fatal(err)
	}
	before := h.backups()
	for _, body := range []string{
		`{"name":""}`, `{"name":"more than twelve"}`, `{"level":0}`, `{"level":4}`, `{"bits":-1}`, `{"coins":100000000}`,
		`{"box_slots":0}`, `{"box_slots":999999}`, `{"items":[{"item":77,"count":1}]}`, `{"items":[{"item":2,"count":1000}]}`,
		`{"cards":[{"card":5,"count":1}]}`, `{"cards":[{"card":88,"level":21,"count":1}]}`, `{"cards":[{"card":88,"count":0}]}`,
		`{"cards":[{"card":88,"count":9223372036854775807}]}`, `{"cards":[{"card":88,"count":1000},{"card":88,"count":1000}]}`,
		`{"bits":1.5}`, `{"typo":1}`, `{"bits":99,"level":4}`,
	} {
		if code, out := h.edit(body); code != 400 || out["error"] == "" {
			t.Errorf("%s: got %d %v", body, code, out)
		}
	}
	if a := h.store.View(); a.Bits != 3 || len(a.Cards) != 1 || a.Name != "" || h.backups() != before {
		t.Fatalf("a refused edit changed something: %+v", a)
	}
}

func TestEditorOnlyOpensOnThisComputer(t *testing.T) {
	h := editorHarness(t)
	handler := New(h.env, "", log.New(io.Discard, "", 0))
	for _, c := range []struct {
		from, host, origin string
		want               int
	}{
		{"127.0.0.1:5000", "127.0.0.1:18080", "", 200},
		{"[::1]:5000", "localhost:18080", "http://localhost:18080", 200},
		{"192.168.0.5:5000", "192.168.0.5:18080", "", 200}, // its own network address
		{"192.168.0.9:5000", "192.168.0.5:18080", "", 403}, // the phone
		{"192.168.0.9:5000", "127.0.0.1:18080", "", 403},
		{"127.0.0.1:5000", "evil.example:18080", "", 403}, // a site's name pointed here
		{"127.0.0.1:5000", "127.0.0.1:18080", "http://evil.example", 403},
		{"127.0.0.1:5000", "127.0.0.1:18080", "null", 403},
	} {
		for _, path := range []string{"", "data"} {
			r := httptest.NewRequest("GET", EditorPath+path, nil)
			r.RemoteAddr, r.Host = c.from, c.host
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.168.0.5"), Port: 18080}))
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != c.want {
				t.Errorf("%+v %q: got %d", c, path, w.Code)
			}
		}
	}
	resp, err := http.Post(h.srv.URL+EditorPath+"change", "text/plain", strings.NewReader(`{"bits":5}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType || h.store.View().Bits != 0 {
		t.Fatalf("a plain form was accepted: %d", resp.StatusCode)
	}
}

func TestDefaultNameIsShownUntilOneIsChosen(t *testing.T) {
	h := editorHarness(t)
	h.env.Config.Player.DefaultName = "Somebody"
	if got := game.PlayerName(h.env, h.store.View()); got != "Somebody" {
		t.Fatalf("got %q", got)
	}
	h.call("registAPI", "regist_name", `{"apiID":33,"name":"Tamer"}`)
	if got := game.PlayerName(h.env, h.store.View()); got != "Tamer" {
		t.Fatalf("got %q", got)
	}
}

func TestEditorMovesTheSave(t *testing.T) {
	h := editorHarness(t)
	if code, _ := h.edit(`{"name":"Before","bits":77}`); code != 200 {
		t.Fatal(code)
	}
	resp, err := http.Get(h.srv.URL + EditorPath + "save")
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	h.edit(`{"name":"After","bits":1}`)
	load := func(body, kind string) int {
		resp, err := http.Post(h.srv.URL+EditorPath+"save", kind, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := load(string(saved), "text/plain"); code != 415 {
		t.Error("another site could load a save:", code)
	}
	for _, bad := range []string{"", "{}", "nonsense", strings.Replace(string(saved), "77", "78", 1)} {
		if code := load(bad, "application/json"); code != 400 {
			t.Errorf("accepted %.20q: %d", bad, code)
		}
	}
	if a := h.store.View(); a.Name != "After" {
		t.Error("a bad file changed the account")
	}
	before := h.backups()
	if code := load(string(saved), "application/json"); code != 200 {
		t.Fatal(code)
	}
	if a := h.store.View(); a.Name != "Before" || a.Bits != 77 || h.backups() != before+1 {
		t.Error(a.Name, a.Bits, h.backups(), before)
	}
}
