package main

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"revival/internal/gamefs"
	"slices"
	"strconv"
	"strings"

	"revival/internal/assets"
	"revival/internal/bundle"
	"revival/internal/config"
	"revival/internal/game"
	"revival/internal/masters"
)

// writeCatalog writes cards.csv and items.csv, read from the player's game
// files (with tables/override), into folder: the numbers the settings use.
func writeCatalog(cfg *config.Config, gameFiles, folder string, out io.Writer) error {
	tables, err := bundle.LoadTables(filepath.Join(gameFiles, filepath.FromSlash(TablesFile)))
	if err != nil {
		return fmt.Errorf("game files: %w (see docs/game-files.md)", err)
	}
	if _, err := bundle.ApplyOverrides(tables, filepath.Join(gameFiles, "tables", "override")); err != nil {
		return err
	}
	if err := masters.EditTables(tables, tableEdits(cfg.Battles)); err != nil {
		return fmt.Errorf("battles settings: %w", err)
	}
	battles, err := masters.LoadBattles(tables)
	if err != nil {
		return err
	}
	cards, err := masters.CardCatalog(tables)
	if err != nil {
		return err
	}
	items, err := masters.ItemCatalog(tables)
	if err != nil {
		return err
	}
	pictures, err := knownPictures(gameFiles)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	has := func(prefix string, image int32) string {
		if pictures[fmt.Sprintf("%s_%04d.png", prefix, image)] {
			return "yes"
		}
		return "no"
	}
	n := strconv.Itoa
	cardRows := [][]string{{"card", "name", "stars", "type", "attribute", "album", "level_limit",
		"hp", "attack", "speed", "defense", "support", "image", "card_picture", "portrait", "battle_sprite"}}
	for _, c := range cards {
		cardRows = append(cardRows, []string{n(int(c.ID)), c.Name, n(int(c.Stars)), n(int(c.Type)), n(int(c.Attribute)),
			n(int(c.Album)), n(int(c.LevelLimit)), n(int(c.HP)), n(int(c.Attack)), n(int(c.Speed)), n(int(c.Defense)),
			n(int(c.Support)), n(int(c.Image)), has("card", c.Image), has("ch", c.Image), has("enemy", c.Image)})
	}
	itemRows := [][]string{{"item", "name", "image", "icon", "description"}}
	for _, it := range items {
		icon := "no"
		if pictures[fmt.Sprintf("item_drop_%03d.png", it.Image)] {
			icon = "yes"
		}
		itemRows = append(itemRows, []string{n(int(it.ID)), it.Name, n(int(it.Image)), icon,
			strings.Join(strings.Fields(it.Caption), " ")})
	}
	cardName := map[int32]string{}
	for _, c := range cards {
		cardName[c.ID] = c.Name
	}
	itemName := map[int32]string{}
	for _, it := range items {
		itemName[it.ID] = it.Name
	}
	numbers := func(list []int32) string {
		var s []string
		for _, v := range list {
			s = append(s, n(int(v)))
		}
		return strings.Join(s, " ")
	}
	enemies := battles.EnemyCatalog()
	enemyRows := [][]string{{"enemy", "name", "exp", "bits", "card", "card_name", "card_chance",
		"item_set", "items_by_rank", "item_chance", "areas"}}
	for _, e := range enemies {
		enemyRows = append(enemyRows, []string{n(int(e.ID)), cardName[e.Image], n(int(e.Exp)), n(int(e.Bits)),
			n(int(e.Card)), cardName[e.Card], n(int(e.CardChance)), n(int(e.ItemSet)), numbers(e.Items[:]),
			n(int(e.ItemChance)), numbers(e.Areas)})
	}
	areas := battles.AreaCatalog(tables)
	areaRows := [][]string{{"area", "quest", "name", "energy", "rounds", "first_clear_rewards", "enemies"}}
	for _, a := range areas {
		var rewards []string
		for _, r := range a.Rewards {
			what := map[int32]string{1: "card", 2: "item", 3: "bits", 4: "friend_points", 7: "coin"}[r.Type]
			switch r.Type {
			case 1:
				what += fmt.Sprintf(" %d (%s)", r.ObjectID, cardName[r.ObjectID])
			case 2:
				what += fmt.Sprintf(" %d (%s)", r.ObjectID, itemName[r.ObjectID])
			}
			rewards = append(rewards, fmt.Sprintf("%s x%d", what, r.Count))
		}
		areaRows = append(areaRows, []string{n(int(a.ID)), n(int(a.Quest)), a.Name, n(int(a.Energy)), n(int(a.Rounds)),
			strings.Join(rewards, "; "), numbers(a.Enemies)})
	}
	for name, rows := range map[string][][]string{"cards.csv": cardRows, "items.csv": itemRows, "enemies.csv": enemyRows, "areas.csv": areaRows} {
		f, err := os.Create(filepath.Join(folder, name))
		if err != nil {
			return err
		}
		w := csv.NewWriter(f)
		w.WriteAll(rows)
		if err := w.Error(); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "Wrote %d cards, %d items, %d enemies and %d areas to %s\n", len(cards), len(items), len(enemies), len(areas), folder)
	return nil
}

// editorLists are the cards and items the account editor can give: cards
// with their pictures in the game files (without them the game shows blanks)
// that are more than fillers of the table, and items with a name.
func editorLists(tables map[string][]byte, gameFiles string) ([]game.EditorCard, []game.EditorItem, error) {
	cards, err := masters.CardCatalog(tables)
	if err != nil {
		return nil, nil, err
	}
	items, err := masters.ItemCatalog(tables)
	if err != nil {
		return nil, nil, err
	}
	pictures, err := knownPictures(gameFiles)
	if err != nil {
		return nil, nil, err
	}
	outCards, outItems := []game.EditorCard{}, []game.EditorItem{}
	for _, c := range cards {
		picture := fmt.Sprintf("card_%04d.png", c.Image)
		if c.Name != "" && c.LevelLimit > 1 && pictures[picture] && pictures[fmt.Sprintf("ch_%04d.png", c.Image)] {
			outCards = append(outCards, game.EditorCard{ID: int64(c.ID), Name: c.Name, Stars: int64(c.Stars), LevelLimit: int64(c.LevelLimit), Picture: picture})
		}
	}
	for _, it := range items {
		if it.Name != "" && it.Name != "Dummy" {
			outItems = append(outItems, game.EditorItem{ID: int64(it.ID), Name: it.Name, Description: strings.Join(strings.Fields(it.Caption), " ")})
		}
	}
	return outCards, outItems, nil
}

// friendsWithoutPictures lists the helper cards of the settings missing a
// card picture, portrait or battle sprite.
func friendsWithoutPictures(f config.Friends, tables map[string][]byte, gameFiles string) []int64 {
	cards, err := masters.CardCatalog(tables)
	if err != nil {
		return nil
	}
	pictures, err := knownPictures(gameFiles)
	if err != nil {
		return nil
	}
	image := map[int64]int32{}
	for _, c := range cards {
		image[int64(c.ID)] = c.Image
	}
	ids := slices.Clone(f.Cards)
	for _, c := range f.Companion.Team {
		ids = append(ids, c.Card)
	}
	var out []int64
	for _, id := range ids {
		for _, prefix := range []string{"card", "ch", "enemy"} {
			if !pictures[fmt.Sprintf("%s_%04d.png", prefix, image[id])] {
				out = append(out, id)
				break
			}
		}
	}
	return out
}

// knownPictures are the file names the game can show: those the server
// hands out and those inside the client app.
func knownPictures(gameFiles string) (map[string]bool, error) {
	names := map[string]bool{}
	downloads, err := assets.List(gameFiles)
	if err != nil {
		return nil, err
	}
	for _, d := range downloads {
		names[d.Name] = true
	}
	apps := gamefs.Apps(gameFiles)
	for _, app := range apps {
		z, err := zip.OpenReader(app)
		if err != nil {
			continue
		}
		for _, f := range z.File {
			if name, ok := strings.CutPrefix(f.Name, "assets/"); ok {
				names[name] = true
			}
		}
		z.Close()
	}
	return names, nil
}
