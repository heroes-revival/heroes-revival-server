package httpserver

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"revival/internal/assets"
	"revival/internal/bundle"
	"revival/internal/clock"
	"revival/internal/config"
	"revival/internal/game"
	"revival/internal/masters"
	"revival/internal/save"
	"revival/internal/testutil"
)

// harness starts a real server on a fake save, with made-up game files.
type harness struct {
	t     *testing.T
	srv   *httptest.Server
	store *save.Store
	logs  *bytes.Buffer
	clock *clock.Fixed
	tick  int
	env   *game.Env
}

func newHarness(t *testing.T, mode string) *harness {
	t.Helper()
	cfg, err := config.Parse([]byte(`{"unknown_calls": {"mode": "` + mode + `"}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Friends = config.Friends{MaxFriends: 2, Suggestions: 3, Companion: config.Companion{Name: "Partner", Team: []config.CompanionCard{{Card: 88}, {Card: 5, Level: 3}}}, Cards: []int64{5, 88}}
	clk := &clock.Fixed{T: time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)}
	store, err := save.Open(testutil.TempDir(t), clk.Now)
	if err != nil {
		t.Fatal(err)
	}
	files := testutil.TempDir(t)
	if err := os.MkdirAll(filepath.Join(files, "download"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(files, "download", "example_1.png"), []byte("not really a picture"), 0o644); err != nil {
		t.Fatal(err)
	}
	// example_2.png has the same content, so it is stored once and listed as an alias.
	index := `{"aliases": {"example_2.png": "download/example_1.png", "sneaky.png": "../outside.png"}}`
	if err := os.WriteFile(filepath.Join(files, "index.json"), []byte(index), 0o644); err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	battles, err := masters.LoadBattles(masters.InventedBattleTables())
	if err != nil {
		t.Fatal(err)
	}
	shopTables := masters.InventedShopTables()
	maps.Copy(shopTables, masters.InventedGrowthTables())
	shop, _, err := masters.BuildShop(shopTables, []masters.ShopSpec{{ID: 1, Price: -1}, {ID: 7, Price: -1}, {ID: 123, Price: -1},
		{ID: 99, Price: -1, Contents: []masters.Content{{Type: 1, Object: 88, Count: 1}, {Type: 2, Object: 2, Count: 3}}}})
	if err != nil {
		t.Fatal(err)
	}
	growth, err := masters.LoadGrowth(masters.InventedGrowthTables())
	if err != nil {
		t.Fatal(err)
	}
	eggs, err := game.BuildEggs([]config.Egg{
		{ID: 6, Name: "Coin egg", PayWith: "coin", Chances: map[string]float64{"1": 100}, Cards: []int64{5},
			Packs: []config.EggPack{{Cards: 1, Price: 300}, {Cards: 5, Bonus: 1, Price: 1500}}},
		{ID: 16, Name: "Ticket egg", PayWith: "item:28", Chances: map[string]float64{"3": 100}, Cards: []int64{88},
			Packs: []config.EggPack{{Cards: 1, Price: 1}}},
	}, growth, func(int64) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	b, err := bundle.Build(bundle.Tables{"example.tbl": []byte("invented")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	env := &game.Env{Save: store, Clock: clk, Config: cfg, Bundle: b,
		Downloads: []assets.Download{{Name: "card_0001.png", MD5: "aa"}, {Name: "enemy_0001.png", MD5: "bb"}, {Name: "card_0300.png", MD5: "cc"}},
		Cards: map[int64]masters.CardStats{88: {LevelLimit: 20, HP: 70, Attack: 60, Speed: 40, Defense: 40, Support: 50, Price: 30},
			5: {LevelLimit: 10, HP: 40, Attack: 20, Speed: 30, Defense: 20, Support: 10, Price: 8}},
		Battles: battles, Shop: shop, Growth: growth, Eggs: eggs}
	srv := httptest.NewServer(New(env, files, log.New(logs, "", 0)))
	t.Cleanup(srv.Close)
	return &harness{t: t, srv: srv, store: store, logs: logs, clock: clk, env: env}
}

// call sends a request shaped like the game's: a form with action and params.
func (h *harness) call(script, action, params string) (int, map[string]any) {
	h.t.Helper()
	h.tick++ // the game sends a new tick with every call
	form := url.Values{"action": {action}, "params": {params}, "token": {"x"}, "tsec": {strconv.Itoa(h.tick)}}
	resp, err := http.Post(h.srv.URL+"/"+script+".php?action="+action, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	return resp.StatusCode, out
}

func TestNameIsSaved(t *testing.T) {
	h := newHarness(t, "answer_empty")
	code, out := h.call("registAPI", "regist_name", `{"apiID":33,"name":"  Tamer  "}`)
	if code != 200 || out["result_code"] != "s110000" {
		t.Fatalf("got %d %v", code, out)
	}
	if h.store.View().Name != "Tamer" {
		t.Fatalf("name not saved: %q", h.store.View().Name)
	}
}

func TestRepeatedCallIsAnsweredFromReceipt(t *testing.T) {
	h := newHarness(t, "answer_empty")
	params := `{"apiID":35,"tutorial_step":40}`
	h.call("registAPI", "tutorial_step", params)
	before := len(h.store.View().Receipts)
	h.call("registAPI", "tutorial_step", params) // the game sends it again after a hiccup
	if after := len(h.store.View().Receipts); after != before {
		t.Fatalf("the repeat was run again (receipts %d -> %d)", before, after)
	}
	if h.store.View().TutorialStep != 40 {
		t.Fatal("step not saved")
	}
}

func TestTutorialNeverMovesBackwards(t *testing.T) {
	h := newHarness(t, "answer_empty")
	h.call("registAPI", "tutorial_step", `{"apiID":35,"tutorial_step":60}`)
	h.call("registAPI", "tutorial_step", `{"apiID":35,"tutorial_step":30}`)
	if got := h.store.View().TutorialStep; got != 60 {
		t.Fatalf("step went back to %d", got)
	}
}

func TestBadCallChangesNothing(t *testing.T) {
	h := newHarness(t, "answer_empty")
	code, _ := h.call("registAPI", "regist_name", `{"apiID":33}`)
	if code != http.StatusInternalServerError {
		t.Fatalf("expected an error, got %d", code)
	}
	if v := h.store.View(); v.Name != "" || len(v.Receipts) != 0 {
		t.Fatalf("a failed call changed the save: %+v", v)
	}
}

func TestUnknownCallIsLoggedAndAnswered(t *testing.T) {
	h := newHarness(t, "answer_empty")
	code, out := h.call("mysteryAPI", "something", `{"apiID":999}`)
	if code != 200 || out["result_code"] != "" {
		t.Fatalf("got %d %v", code, out)
	}
	if !strings.Contains(h.logs.String(), "UNKNOWN CALL mysteryAPI/something (api 999)") {
		t.Fatalf("not logged:\n%s", h.logs.String())
	}
}

func TestUnknownCallCanBeRefused(t *testing.T) {
	h := newHarness(t, "refuse")
	if code, _ := h.call("mysteryAPI", "something", `{}`); code != http.StatusNotImplemented {
		t.Fatalf("got %d", code)
	}
}

func TestGameFilesAreServedButTheFolderCannotBeEscaped(t *testing.T) {
	h := newHarness(t, "answer_empty")
	get := func(p string) int {
		resp, err := http.Get(h.srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := get("/main_resource/example_1.png?x=123"); code != 200 {
		t.Fatalf("file not served: %d", code)
	}
	if code := get("/main_resource/example_2.png"); code != 200 {
		t.Fatalf("alias not served: %d", code)
	}
	for _, p := range []string{"/main_resource/sneaky.png", "/main_resource/../go.mod", "/main_resource/%2e%2e/x", "/main_resource/missing.png", "/main_resource/C:%5Cwindows"} {
		if code := get(p); code != 404 {
			t.Errorf("%s answered %d", p, code)
		}
	}
}

func TestNonGameTrafficGetsNotFound(t *testing.T) {
	h := newHarness(t, "answer_empty")
	resp, err := http.Get(h.srv.URL + "/analytics/collect")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("got %d", resp.StatusCode)
	}
}

func TestResourceListOffersTheBundleFirst(t *testing.T) {
	h := newHarness(t, "answer_empty")
	code, out := h.call("commonAPI", "get_image_list", `{"apiID":50}`)
	if code != 200 || out["result_code"] != "S20000" {
		t.Fatalf("got %d %v", code, out)
	}
	if out["server_time"] != "2026-12-17 12:00:00" {
		t.Fatalf("server_time must sit next to result: %v", out["server_time"])
	}
	result := out["result"].(map[string]any)
	if !strings.HasPrefix(result["dldSrv"].(string), "http://127.0.0.1:") {
		t.Fatalf("download address should follow the address the game used: %v", result["dldSrv"])
	}
	files := result["file_list"].([]any)
	first := files[0].(map[string]any)
	if first["file_name"] != bundle.FileName || first["mode"] != "init" || len(files) != 4 {
		t.Fatalf("unexpected list: %v", files)
	}
	if files[1].(map[string]any)["mode"] != "" || files[2].(map[string]any)["mode"] != "init" {
		t.Fatalf("cards are fetched later, sprites at start: %v", files)
	}
	// The bundle itself can be downloaded and matches the MD5 offered.
	resp, err := http.Get(h.srv.URL + "/main_resource/" + bundle.FileName)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	sum := md5.Sum(data)
	if hex.EncodeToString(sum[:]) != first["md5"] {
		t.Fatal("downloaded bundle does not match the MD5 in the list")
	}
}

func TestNewPlayerLogin(t *testing.T) {
	h := newHarness(t, "answer_empty")
	code, out := h.call("homeAPI", "login", `{"apiID":0}`)
	if code != 200 || out["result_code"] != "s70000" {
		t.Fatalf("got %d %v", code, out)
	}
	r := out["result"].(map[string]any)
	if r["tutorial_step"] != float64(0) || r["serverTS"] != "2026-12-17 12:00:00" || r["level"] != float64(1) {
		t.Fatalf("unexpected login: %v", r)
	}
	if v, ok := r["action_point_recover_time"].(float64); !ok || v <= 0 {
		t.Fatalf("the energy recovery interval must be positive, or the game freezes: %v", r["action_point_recover_time"])
	}
	if r["pvp_enabled"] != float64(1) {
		t.Fatalf("pvp_enabled must be 1, or the map crashes: %v", r["pvp_enabled"])
	}
	if v, ok := r["max_digimon_count"].(float64); !ok || v < 7 {
		t.Fatalf("a new player needs room for more than the six tutorial cards: %v", r["max_digimon_count"])
	}
	if r["user_id"] != float64(h.store.View().PlayerID) {
		t.Fatal("login does not use the saved player id")
	}
	for _, list := range []string{"cards", "decks", "item", "quest"} {
		if _, ok := r[list].([]any); !ok {
			t.Errorf("%s must be a list", list)
		}
	}
}

// An invented first team, in the shape the game sends after the guided battle.
const firstTeam = `{"apiID":34,"decks":[
 {"card_id":5,"user_card_id":null,"deck_status":1,"level":1,"exp":0,"hp":40,"attack":20,"speed":30,"defense":20,"support":10,"price":0,"level_limit":0,"exceed_point":0,"locked":0},
 {"card_id":6,"user_card_id":null,"deck_status":2,"level":1,"exp":0,"hp":41,"attack":21,"speed":31,"defense":21,"support":11,"price":0,"level_limit":0,"exceed_point":0,"locked":0},
 {"card_id":7,"user_card_id":null,"deck_status":3,"level":1,"exp":0,"hp":42,"attack":22,"speed":32,"defense":22,"support":12,"price":0,"level_limit":0,"exceed_point":0,"locked":0}]}`

func TestTutorialTeamAndGift(t *testing.T) {
	h := newHarness(t, "answer_empty")
	if code, out := h.call("registAPI", "tutorial_complete", firstTeam); code != 200 || out["result_code"] != "" {
		t.Fatalf("tutorial_complete: %d %v", code, out)
	}
	// Sending the team again (a different call body) must not add cards twice.
	h.call("registAPI", "tutorial_complete", strings.Replace(firstTeam, `"apiID":34`, `"apiID":34,"msg_id":2`, 1))
	_, out := h.call("homeAPI", "login", `{"apiID":0}`)
	r := out["result"].(map[string]any)
	cards := r["cards"].([]any)
	teams := r["decks"].([]any)
	if len(cards) != 3 || len(teams) != 1 || len(teams[0].([]any)) != 3 {
		t.Fatalf("login after the tutorial: cards %v teams %v", cards, teams)
	}
	first := teams[0].([]any)[0].(map[string]any)
	if first["user_card_id"] != float64(10001) || first["card_id"] != float64(5) || first["deck_status"] != float64(1) || first["deck_status0"] != float64(1) {
		t.Fatalf("first team member: %v", first)
	}

	gift := `{"apiID":25,"gasha_id":"4","multiple":0,"offer_id":0,"free":0}`
	code, out := h.call("gashaAPI", "buy", gift)
	if code != 200 || out["result_code"] != "s50000" {
		t.Fatalf("gift: %d %v", code, out)
	}
	res := out["result"].(map[string]any)
	if items, ok := res["user_item"].([]any); !ok || len(items) != 0 {
		t.Fatalf("the free egg reply should carry an empty item list, got %v", res["user_item"])
	}
	got := res["new_cards"].([]any)[0].(map[string]any)
	if got["card_id"] != float64(88) || got["user_card_id"] != float64(10004) || got["hp"] != float64(70) || got["level_limit"] != float64(20) {
		t.Fatalf("gift card: %v", got)
	}
	if len(res["cards"].([]any)) != 4 {
		t.Fatal("the answer must list every owned card")
	}
	// The same call again (as after a crash) gets the same answer, not a second gift.
	_, again := h.call("gashaAPI", "buy", gift)
	if again["result"].(map[string]any)["new_cards"].([]any)[0].(map[string]any)["user_card_id"] != float64(10004) {
		t.Fatal("a repeated gift call gave something new")
	}
	if n := len(h.store.View().Cards); n != 4 {
		t.Fatalf("owned cards after a repeat: %d", n)
	}
	_, list := h.call("cardAPI", "list", `{"apiID":16}`)
	lr := list["result"].(map[string]any)
	if list["result_code"] != "" || len(lr["cards"].([]any)) != 4 || len(lr["decks"].([]any)) != 0 {
		t.Fatalf("card list: %v", list)
	}
	// Asking for the gift again never gives a second card; an egg not on sale is refused.
	h.call("gashaAPI", "buy", `{"apiID":25,"gasha_id":"4","msg_id":9}`)
	if n := len(h.store.View().Cards); n != 4 {
		t.Fatalf("owned cards after asking twice: %d", n)
	}
	if code, _ := h.call("gashaAPI", "buy", `{"apiID":25,"gasha_id":"999","multiple":0,"offer_id":0,"free":0}`); code != 500 {
		t.Fatalf("an egg not on sale: %d", code)
	}
}

func TestMapOpeningCalls(t *testing.T) {
	h := newHarness(t, "refuse")
	code, out := h.call("gashaAPI", "list", `{"apiID":24,"future":0}`)
	if code != 200 || out["result_code"] != "" || len(out["result"].(map[string]any)["gasha_info"].([]any)) != 2 {
		t.Fatalf("egg list: %d %v", code, out)
	}
	code, out = h.call("commonHomeAPI", "common_home", `{"apiID":88}`)
	if code != 200 {
		t.Fatalf("home: %d", code)
	}
	if c, ok := out["result_code"].(map[string]any); !ok || len(c) != 0 {
		t.Fatalf("home must send result_code as {}: %v", out["result_code"])
	}
	if _, ok := out["result"].(map[string]any)["friendpoints_list"].([]any); !ok {
		t.Fatalf("home without friendpoints_list: %v", out)
	}
	if code, out := h.call("shopAPI", "list", `{"apiID":28}`); code != 200 || out["result_code"] != "" {
		t.Fatalf("shop: %d %v", code, out)
	}
}
