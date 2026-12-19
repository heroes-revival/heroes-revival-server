// play starts the Heroes Revival server.
//
//	play                     start the server (double-clicking does the same)
//	play export <file>       copy your save to a file
//	play import <file>       replace your save with a file (the current one is backed up)
//	play check               check the settings and the game files without starting
//
// The first start creates config.jsonc and a save folder next to the program.
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"revival/internal/gamefs"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"revival/internal/assets"
	"revival/internal/bundle"
	"revival/internal/clock"
	"revival/internal/config"
	"revival/internal/game"
	"revival/internal/httpserver"
	"revival/internal/masters"
	"revival/internal/save"
	"revival/internal/texts"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "\nCould not continue:", err)
		pauseIfDoubleClicked()
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	// On Android, Go does not know the phone's time zone; the app passes it.
	if loc, err := time.LoadLocation(os.Getenv("TZ")); err == nil && os.Getenv("TZ") != "" {
		time.Local = loc
	}
	home, err := programFolder()
	if err != nil {
		return err
	}
	cfgPath := filepath.Join(home, "config.jsonc")
	if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
		settings := config.Default()
		if os.Getenv("REVIVAL_HOME") != "" { // inside an app: only for this phone, which already has the app
			settings = bytes.Replace(settings, []byte(`"address": "0.0.0.0"`), []byte(`"address": "127.0.0.1"`), 1)
			settings = bytes.Replace(settings, []byte(`"make": true`), []byte(`"make": false`), 1)
		}
		if err := os.WriteFile(cfgPath, settings, 0o644); err != nil {
			return fmt.Errorf("cannot create %s: %w", cfgPath, err)
		}
		fmt.Fprintln(out, "Created the settings file", cfgPath)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("%s: %w", cfgPath, err)
	}
	saveDir := inside(home, cfg.Folders.Save)
	gameFiles := inside(home, cfg.Folders.GameFiles)
	clk := clock.System{Location: cfg.Location}
	if app := os.Getenv("REVIVAL_DATA"); app != "" { // the app that holds the game files
		if err := gamefs.UseApp(app, gameFiles); err != nil {
			return err
		}
	}

	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	switch command {
	case "check":
		fmt.Fprintln(out, "Settings are fine.")
		return checkGameFiles(out, gameFiles)
	case "export", "import":
		if len(args) != 2 {
			return fmt.Errorf("usage: play %s <file>", command)
		}
		if serverRunning(cfg.Server.Port) {
			return fmt.Errorf("play is still running; stop it first (Ctrl+C in its window), then run this again")
		}
		store, err := save.Open(saveDir, clk.Now)
		if err != nil {
			return err
		}
		if command == "export" {
			if err := store.Export(args[1]); err != nil {
				return err
			}
			fmt.Fprintln(out, "Save copied to", args[1])
			return nil
		}
		if err := store.Import(args[1]); err != nil {
			return err
		}
		fmt.Fprintln(out, "Save imported. Your previous save is in", filepath.Join(saveDir, "backups"))
		return nil
	case "catalog":
		if len(args) != 2 {
			return fmt.Errorf("usage: play catalog <folder>")
		}
		return writeCatalog(cfg, gameFiles, args[1], out)
	case "":
		return serve(cfg, home, saveDir, gameFiles, clk, out)
	default:
		return fmt.Errorf("unknown command %q (use: play, play check, play catalog <folder>, play export <file>, play import <file>)", command)
	}
}

func serve(cfg *config.Config, home, saveDir, gameFiles string, clk clock.Clock, out io.Writer) error {
	store, err := save.Open(saveDir, clk.Now)
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(saveDir, "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()
	logger := log.New(io.MultiWriter(logFile, out), "", log.LstdFlags)

	if err := loadPacked(store, gameFiles); err != nil {
		logger.Printf("the save inside the app was not loaded: %v", err)
	}
	env := &game.Env{Save: store, Clock: clk, Config: cfg}
	gameNote := loadGameFiles(env, gameFiles)
	address := net.JoinHostPort(cfg.Server.Address, strconv.Itoa(cfg.Server.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("port %d is busy or not allowed (is another copy of play already running?): %w", cfg.Server.Port, err)
	}
	srv := &http.Server{
		Handler:           httpserver.New(env, gameFiles, logger),
		ReadHeaderTimeout: 30 * time.Second,
	}

	fmt.Fprintln(out)
	fmt.Fprintln(out, "Heroes Revival server is running.")
	fmt.Fprintf(out, "  On this computer:  http://127.0.0.1:%d\n", cfg.Server.Port)
	if cfg.Server.Address != "127.0.0.1" {
		for _, ip := range lanAddresses() {
			fmt.Fprintf(out, "  On your network:   http://%s:%d   <- use this address when patching the game\n", ip, cfg.Server.Port)
		}
	}
	account := store.View()
	fmt.Fprintf(out, "  Player:            %s (id %d)\n", nameOr(game.PlayerName(env, account)), account.PlayerID)
	fmt.Fprintf(out, "  Save folder:       %s\n", saveDir)
	fmt.Fprintf(out, "  Account editor:    http://%s%s   (only on this computer)\n", editorHost(cfg.Server.Address, cfg.Server.Port), httpserver.EditorPath)
	fmt.Fprintf(out, "  Game files:        %s\n", gameNote)
	if note := prepareApp(cfg, home, gameFiles); note != "" {
		fmt.Fprintf(out, "  Game app:          %s\n", note)
	}
	for _, note := range store.Notes {
		fmt.Fprintln(out, "  Note:", note)
	}
	fmt.Fprintf(out, "  Knows %d game calls so far.\n", len(game.Calls()))
	fmt.Fprintln(out, "Leave this window open while you play. Press Ctrl+C to stop.")
	fmt.Fprintln(out)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(listener) }()
	select {
	case err := <-failed:
		return err
	case <-stop:
	}
	fmt.Fprintln(out, "Stopping... your progress is already saved.")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// gameSettings are the rows of the game's settings table. Each switch that
// turns a feature on is listed only once this server answers its calls.
func gameSettings(c *config.Config) map[string]string {
	out := map[string]string{
		// The "speed x2" reminder opens on the shop item 90, which the shop
		// does not sell; without this the game crashes when it fires.
		"reminder_enable_speed2x": "0",
		// No real money: no purchase screens, no VIP.
		"iap_enabled": "0",
		"vip_enabled": "0",
		// No social network: no "like our page" popups or friends from it.
		"reminder_enable_likeFBpage":       "0",
		"max_game_launches_for_fb_popup":   "1000000000",
		"max_fb_friends_in_companion_list": "0",
		// Shown on the battle result screen; the server pays the same.
		"battle_reward_friend": strconv.Itoa(c.Economy.FriendPointsPerBattle),
		// Page 0 shows "Events" portals to pages 20 to 29.
		"all_events_enabled": map[bool]string{true: "1", false: "0"}[c.Events.Open],
		// The auto battle button.
		"autobattle_enabled": map[bool]string{true: "1", false: "0"}[c.AutoBattle],
		// The missions button.
		"enable_missions": map[bool]string{true: "1", false: "0"}[len(c.Missions) > 0],
	}
	if t := c.Training; t.Open {
		// The training zone: slots, experience per step, level limits by rarity.
		out["training_nb_slots"] = strconv.Itoa(t.Slots)
		out["training_unit_time"] = strconv.FormatInt(t.SecondsPerStep, 10)
		out["training_unit_xp"] = strconv.FormatInt(t.ExpPerStep, 10)
		for _, r := range []string{"common", "uncommon", "rare", "queen", "king", "god", "godplus", "sp", "spplus", "lr"} {
			out["training_max_lvl_"+r] = strconv.FormatInt(t.MaxLevel, 10)
		}
	}
	return out
}

// appScenes lists the opening scenes (assets/pro_NNNN.zip) inside the
// original app in game-files/client. Without the app it lists none, and
// quests then play without their scene.
func appScenes(dir string) map[int32]bool {
	scenes := map[int32]bool{}
	apps := gamefs.Apps(dir)
	for _, app := range apps {
		z, err := zip.OpenReader(app)
		if err != nil {
			continue
		}
		for _, f := range z.File {
			var n int32
			if _, err := fmt.Sscanf(f.Name, "assets/pro_%04d.zip", &n); err == nil && f.Name == fmt.Sprintf("assets/pro_%04d.zip", n) {
				scenes[n] = true
			}
		}
		z.Close()
	}
	return scenes
}

// TablesFile is where the game tables are inside the game-files folder.
const TablesFile = "tables/ios-1.0.13-data_resources_new_EN.dat"

// checkGameFiles tells whether the game-files folder is in its place and
// complete.
func checkGameFiles(out io.Writer, dir string) error {
	r, err := assets.Check(dir)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the game files are not in place: there is no %s (see docs/game-files.md)", filepath.Join(dir, "index.json"))
	}
	if err != nil {
		return err
	}
	show := func(what string, names []string) {
		if len(names) == 0 {
			return
		}
		fmt.Fprintf(out, "%d %s:\n", len(names), what)
		for _, n := range names[:min(len(names), 10)] {
			fmt.Fprintln(out, "  "+n)
		}
		if len(names) > 10 {
			fmt.Fprintln(out, "  ...")
		}
	}
	show("game files are missing", r.Missing)
	show("game files are damaged or different", r.Damaged)
	if len(r.Missing)+len(r.Damaged) > 0 {
		return errors.New("copy the game-files folder again (see docs/game-files.md)")
	}
	fmt.Fprintf(out, "Game files are complete (%d files).\n", r.Files)
	return nil
}

// loadGameFiles builds the data bundle and reads the download list. Missing
// game files are not an error: the server still starts and says so.
func loadGameFiles(env *game.Env, dir string) string {
	tables, err := bundle.LoadTables(filepath.Join(dir, filepath.FromSlash(TablesFile)))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "missing (" + dir + "). See docs/game-files.md."
		}
		return "could not be read: " + err.Error()
	}
	replaced, err := bundle.ApplyOverrides(tables, filepath.Join(dir, "tables", "override"))
	if err != nil {
		return "table overrides could not be read: " + err.Error()
	}
	if err := masters.EditTables(tables, tableEdits(env.Config.Battles)); err != nil {
		return "battles settings: " + err.Error()
	}
	cards, err := masters.Cards(tables["card.tbl"])
	if err != nil {
		return "card table could not be read: " + err.Error()
	}
	battles, err := masters.LoadBattles(tables)
	if err != nil {
		return "battle tables could not be read: " + err.Error()
	}
	scenes := appScenes(dir)
	events := &masters.Events{}
	if env.Config.Events.Open {
		var choices []masters.EventChoice
		for _, e := range env.Config.Events.Quests {
			choices = append(choices, masters.EventChoice{Quest: e.Quest, Page: e.Page,
				DifficultyGroups: e.DifficultyGroups, StageByStage: e.StageByStage,
				From: e.From, Until: e.Until, EveryYear: e.EveryYear})
		}
		if events, err = masters.LoadEvents(tables, choices); err != nil {
			return "events: " + err.Error()
		}
	}
	settings := gameSettings(env.Config)
	extras := bundle.QuestExtras{Fields: map[int32]bundle.Row{}}
	var added []bundle.Rule
	if env.Config.Tower.Open {
		tower, err := game.BuildTower(env.Config.Tower, cards)
		if err != nil {
			return "tower: " + err.Error()
		}
		for k, v := range tower.Settings {
			settings[k] = v
		}
		extras.Quests, extras.Areas = tower.Extras.Quests, tower.Extras.Areas
		added = append(added, bundle.AddTables("tower tables", tower.Tables))
	}
	if env.Config.PvP.Open {
		pvp := game.BuildPvP(env.Config.PvP)
		for k, v := range pvp.Settings {
			settings[k] = v
		}
		extras.Quests = append(extras.Quests, pvp.Quests...)
		extras.Areas = append(extras.Areas, pvp.Areas...)
	}
	rules := append(slices.Clone(bundle.Rules), bundle.GameSettings(settings))
	rules = append(rules, added...)
	if env.Config.DailyIsland.Open {
		rules = append(rules, bundle.DailyIslandOpen(scenes))
	}
	if env.Config.Events.Open {
		rules = append(rules, bundle.EventsOpen(events.Edits(), scenes))
		env.Events = events
	}
	if env.Config.AutoBattle {
		auto := append(battles.StoryQuests(), events.Quests()...)
		extras.Fields = bundle.AutoBattle(auto)
		battles.AllowAuto(auto)
	}
	maker, err := bundle.NewMaker(tables, rules, bundle.QuestsAsJSON(extras))
	if err != nil {
		return "could not be prepared: " + err.Error()
	}
	b, _ := maker.For("", nil)
	env.BundleFor = func(a *save.Account) (*bundle.Bundle, error) {
		stages := events.Stages(func(area int32) bool { return a.HasCleared(int64(area)) })
		dates := events.Dates(env.Clock.Now())
		if len(stages) == 0 && len(dates) == 0 {
			return maker.For("", nil)
		}
		rule := bundle.Join(bundle.EventStages(stages), bundle.EventDates(dates))
		return maker.For(fmt.Sprint(stages, dates), &rule)
	}
	downloads, err := assets.List(dir)
	if err != nil {
		return "download list could not be read: " + err.Error()
	}
	unknownTexts, err := changeTexts(env, dir, downloads)
	if err != nil {
		return "texts: " + err.Error()
	}
	for i, m := range env.Config.Missions {
		if r := m.Reward; r.What == "card" && r.Instead != nil {
			if _, ok := cards[r.Number]; !ok {
				env.Config.Missions[i].Reward = *r.Instead
			}
		}
	}
	known := map[int64]bool{}
	for id := range cards {
		known[id] = true
	}
	items, err := masters.ItemIDs(tables)
	if err != nil {
		return err.Error()
	}
	// A prize whose card or item is not in the game files becomes its "instead".
	for _, season := range env.Config.PvP.Seasons {
		for _, mark := range season {
			for k, p := range mark.Prizes {
				missing := (p.What == "card" && !known[p.Number]) || (p.What == "item" && !items[p.Number])
				if missing && p.Instead == nil {
					return fmt.Sprintf("pvp prize %s %d is not in the game files and has no \"instead\"", p.What, p.Number)
				}
				if missing {
					mark.Prizes[k] = *p.Instead
				}
			}
		}
	}
	if err := game.CheckFriends(env.Config.Friends, known); err != nil {
		return err.Error()
	}
	shop, skipped, err := masters.BuildShop(tables, game.ShopSpecs(env.Config))
	if err != nil {
		return "shop tables could not be read: " + err.Error()
	}
	growth, err := masters.LoadGrowth(tables)
	if err != nil {
		return "card growth tables could not be read: " + err.Error()
	}
	art := map[string]bool{}
	for _, d := range downloads {
		art[d.Name] = true
	}
	eggs, err := game.BuildEggs(env.Config.Eggs, growth, func(image int64) bool { return art[fmt.Sprintf("card_%04d.png", image)] })
	if err != nil {
		return "eggs could not be prepared: " + err.Error()
	}
	daily, err := masters.LoadDaily(tables, env.Config.DailyLogin.Calendar)
	if err != nil {
		return "daily login calendar could not be read: " + err.Error()
	}
	env.Bundle, env.Downloads, env.Cards, env.Battles, env.Shop, env.Growth, env.Eggs, env.Daily = b, downloads, cards, battles, shop, growth, eggs, daily
	if env.EditorCards, env.EditorItems, err = editorLists(tables, dir); err != nil {
		return "account editor lists: " + err.Error()
	}
	note := ""
	if len(replaced) > 0 {
		note = fmt.Sprintf(", %d replaced from tables/override", len(replaced))
	}
	if len(skipped) > 0 {
		note += fmt.Sprintf(", shop products %v left out (their item or card is not in the game files)", skipped)
	}
	if len(unknownTexts) > 0 {
		note += fmt.Sprintf(", texts %q are not in the game", unknownTexts)
	}
	if blank := friendsWithoutPictures(env.Config.Friends, tables, dir); len(blank) > 0 {
		note += fmt.Sprintf(", friends cards %v lack a picture and will show blank", blank)
	}
	return fmt.Sprintf("ready (%d tables%s, %d downloadable files)", len(b.Names), note, len(downloads))
}

// textFile is the game's list of texts, one of its downloads.
const textFile = "texts_EN.bin"

// changeTexts applies the "texts" setting to the text file the game downloads,
// and gives the file its new MD5 so the game fetches it. It returns the texts
// the game does not have.
func changeTexts(env *game.Env, dir string, downloads []assets.Download) (missing []string, err error) {
	env.Changed = map[string][]byte{}
	at := slices.IndexFunc(downloads, func(d assets.Download) bool { return d.Name == textFile })
	if at < 0 || len(env.Config.Texts) == 0 {
		return nil, nil
	}
	changes := map[string]string{}
	for _, t := range env.Config.Texts {
		changes[t.From] = t.To
	}
	data, err := assets.Read(dir, textFile)
	if err != nil {
		return nil, err
	}
	if data, missing, err = texts.Replace(data, changes); err != nil {
		return nil, err
	}
	env.Changed[textFile] = data
	downloads[at].MD5 = fmt.Sprintf("%x", md5.Sum(data))
	return missing, nil
}

// serverRunning tells whether a server already answers on this computer's port.
func serverRunning(port int) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// programFolder is where play lives; settings and saves go next to it.
// "go run" builds into a temporary folder, so then the current folder is used.
func programFolder() (string, error) {
	if home := os.Getenv("REVIVAL_HOME"); home != "" {
		return home, nil // inside an app the program lives in a folder it cannot write
	}
	exe, err := os.Executable()
	if err != nil {
		return os.Getwd()
	}
	dir := filepath.Dir(exe)
	if tmp := os.TempDir(); tmp != "" && isWithin(dir, tmp) {
		return os.Getwd()
	}
	return dir, nil
}

func isWithin(dir, parent string) bool {
	rel, err := filepath.Rel(parent, dir)
	return err == nil && rel != ".." && !filepath.IsAbs(rel) && (len(rel) < 3 || rel[:3] != ".."+string(filepath.Separator))
}

func inside(home, folder string) string {
	if filepath.IsAbs(folder) {
		return folder
	}
	return filepath.Join(home, folder)
}

// lanAddresses lists this computer's addresses on real networks (Wi-Fi or
// cable), skipping virtual adapters made by WSL, Hyper-V, Docker, VPNs and
// virtual machines, which a phone cannot reach.
func lanAddresses() []string {
	var list []string
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || isVirtual(iface.Name) {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil && ipnet.IP.IsPrivate() {
				list = append(list, ipnet.IP.String())
			}
		}
	}
	return list
}

func isVirtual(name string) bool {
	name = strings.ToLower(name)
	for _, word := range []string{"vethernet", "wsl", "hyper-v", "docker", "virtualbox", "vmware", "vbox", "tailscale", "zerotier", "tun", "tap", "utun", "br-", "veth"} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

// editorHost is the address of the editor on this computer: 127.0.0.1,
// unless the server listens on one network address only.
func editorHost(address string, port int) string {
	if ip := net.ParseIP(address); ip == nil || ip.IsUnspecified() {
		address = "127.0.0.1"
	}
	return net.JoinHostPort(address, strconv.Itoa(port))
}

func nameOr(name string) string {
	if name == "" {
		return "(new player, name not chosen yet)"
	}
	return name
}

// pauseIfDoubleClicked keeps the window open long enough to read an error
// when play was started by double-clicking instead of from a terminal.
func pauseIfDoubleClicked() {
	if len(os.Args) == 1 {
		fmt.Fprintln(os.Stderr, "Press Enter to close.")
		_, _ = fmt.Scanln()
	}
}

// tableEdits turns the battles settings into table changes.
func tableEdits(b config.Battles) masters.TableEdits {
	e := masters.TableEdits{ItemSets: map[int32][10]int32{}, Rewards: map[int32][]masters.RewardEdit{}}
	for _, c := range b.Enemies {
		e.Enemies = append(e.Enemies, masters.EnemyEdit{Enemy: c.Enemy, Card: c.Card, CardChance: c.CardChance,
			ItemSet: c.ItemSet, ItemChance: c.ItemChance, Exp: c.Exp, Bits: c.Bits})
	}
	for _, s := range b.ItemSets {
		var ranks [10]int32
		for i := range ranks {
			ranks[i] = s.Items[min(i, len(s.Items)-1)]
		}
		e.ItemSets[s.ID] = ranks
	}
	for _, r := range b.FirstClearRewards {
		list := []masters.RewardEdit{}
		for _, p := range r.Rewards {
			list = append(list, masters.RewardEdit{Type: int32(config.GiftTypes[p.What]), Object: int32(p.Number), Count: int32(p.Count)})
		}
		e.Rewards[r.Area] = list
	}
	return e
}
