package bundle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApplyOverrides(t *testing.T) {
	tables := Tables{"card.tbl": []byte("old"), "item.tbl": []byte("items")}
	if got, err := ApplyOverrides(tables, filepath.Join(t.TempDir(), "none")); err != nil || got != nil {
		t.Fatalf("a missing folder is fine: %v %v", got, err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "card.tbl"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ApplyOverrides(tables, dir)
	if err != nil || len(got) != 1 || string(tables["card.tbl"]) != "new" || string(tables["item.tbl"]) != "items" {
		t.Fatalf("override: %v %v %q", got, err, tables["card.tbl"])
	}
	if err := os.WriteFile(filepath.Join(dir, "cards.tbl"), []byte("typo"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyOverrides(tables, dir); err == nil {
		t.Fatal("a name the game does not have must be refused")
	}
}
