package main

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"revival/internal/assets"
	"revival/internal/config"
	"revival/internal/game"
	"revival/internal/testutil"
)

func write(t *testing.T, name, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChangeTexts(t *testing.T) {
	dir := testutil.TempDir(t)
	write(t, filepath.Join(dir, "download", textFile), "\x05\x00Hello\x03\x00Bye")
	env := &game.Env{Config: &config.Config{Texts: []config.Text{{From: "Hello", To: "Hi"}, {From: "Nothing", To: "x"}}}}
	downloads := []assets.Download{{Name: "a.png", MD5: "a"}, {Name: textFile, MD5: "old"}}
	missing, err := changeTexts(env, dir, downloads)
	if err != nil || len(missing) != 1 || missing[0] != "Nothing" {
		t.Fatalf("%v %v", missing, err)
	}
	want := []byte("\x02\x00Hi\x03\x00Bye")
	if !bytes.Equal(env.Changed[textFile], want) || downloads[1].MD5 != fmt.Sprintf("%x", md5.Sum(want)) || downloads[0].MD5 != "a" {
		t.Fatalf("%q %v", env.Changed, downloads)
	}
}

func TestPatcherVersion(t *testing.T) {
	dir := testutil.TempDir(t)
	patcher, files := filepath.Join(dir, "patch"), filepath.Join(dir, "game-files")
	if patcherVersion(patcher, files) != "" {
		t.Fatal("no patcher, no version")
	}
	write(t, patcher, "one")
	write(t, filepath.Join(dir, "rules", "known-builds.json"), "{}")
	first := patcherVersion(patcher, files)
	write(t, filepath.Join(dir, "rules", "known-builds.json"), "{ }")
	if first == "" || patcherVersion(patcher, files) == first {
		t.Fatal("new rules are a new version")
	}
	before := patcherVersion(patcher, files)
	write(t, filepath.Join(files, "client", "scenes", "a.zip"), "scene")
	if patcherVersion(patcher, files) == before {
		t.Fatal("new scenes are a new version")
	}
}
