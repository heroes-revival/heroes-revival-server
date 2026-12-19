package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"revival/internal/save"
)

func TestLoadPackedOnlyOnce(t *testing.T) {
	other, err := save.Open(t.TempDir(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	set := func(s *save.Store, bits int64) {
		t.Helper()
		if err := s.Update(func(a *save.Account) error { a.Bits = bits; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	files := t.TempDir()
	pack := func(bits int64) {
		t.Helper()
		set(other, bits)
		if err := other.Export(filepath.Join(files, "save-to-load.json")); err != nil {
			t.Fatal(err)
		}
	}
	store, err := save.Open(t.TempDir(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int64) {
		t.Helper()
		if err := loadPacked(store, files); err != nil {
			t.Fatal(err)
		}
		if got := store.View().Bits; got != want {
			t.Errorf("Bits = %d, want %d", got, want)
		}
	}
	set(store, 1)
	pack(50)
	check(1) // outside an app nothing is loaded
	t.Setenv("REVIVAL_DATA", "app")
	check(50)
	set(store, 60) // playing on
	check(60)
	pack(70) // a newer app with another save
	check(70)
	if err := os.WriteFile(filepath.Join(files, "save-to-load.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := loadPacked(store, files); err == nil || store.View().Bits != 70 {
		t.Error("a damaged save was loaded")
	}
}
