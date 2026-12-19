// Package bundle builds the data bundle the game downloads at start: a ZIP of
// game tables, scrambled in the game's data file format.
//
// It starts from the tables in the player's own game files and applies a list
// of rules, each one a small, named change with the reason it is needed (for
// example, keeping the story chapters open forever). The result is the same
// every time for the same input, so the game only downloads it again when
// something really changed.
package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"revival/internal/gamefs"
	"sort"
	"time"

	"revival/internal/datafile"
)

// FileName is the name the game uses for the bundle. The scrambling depends
// on it, so it must not change.
const FileName = "data_resources_new_EN.dat"

// Tables is a set of table files by name, like "quest.tbl".
type Tables map[string][]byte

// Rule is one change applied to the tables.
type Rule struct {
	Name   string
	Reason string
	Apply  func(t Tables) error
}

// Bundle is a finished bundle.
type Bundle struct {
	Data  []byte // what the game downloads
	MD5   string // the game compares this to decide whether to download
	Names []string
}

// LoadTables reads the tables from a scrambled bundle file, such as the one
// in the player's game files.
func LoadTables(path string) (Tables, error) {
	raw, err := gamefs.ReadFile(path)
	if err != nil {
		return nil, err
	}
	plain, err := datafile.Decode(raw, FileName)
	if err != nil {
		return nil, err
	}
	body := plain[len(datafile.Prefix):]
	z, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, fmt.Errorf("%s does not contain the expected tables: %w", path, err)
	}
	t := Tables{}
	for _, f := range z.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		t[f.Name] = data
	}
	return t, nil
}

// ApplyOverrides replaces tables with the files of the same name found in
// dir (for example a card.tbl with added cards). Only names the game
// already has are accepted, so a typo cannot add a table the game ignores.
// A missing dir is not an error. It returns the names replaced.
func ApplyOverrides(t Tables, dir string) ([]string, error) {
	entries, err := gamefs.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var replaced []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if _, known := t[name]; !known {
			return nil, fmt.Errorf("%s is not one of the game tables", name)
		}
		data, err := gamefs.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		t[name] = data
		replaced = append(replaced, name)
	}
	return replaced, nil
}

// fixedTime is stored in the ZIP for every file so the bundle never changes
// just because it was built at a different moment.
var fixedTime = time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)

// Build applies the rules to a copy of base and packs the result.
func Build(base Tables, rules []Rule) (*Bundle, error) {
	t := Tables{}
	for k, v := range base {
		t[k] = append([]byte(nil), v...)
	}
	for _, r := range rules {
		if err := r.Apply(t); err != nil {
			return nil, fmt.Errorf("rule %q: %w", r.Name, err)
		}
	}
	names := make([]string, 0, len(t))
	for k := range t {
		names = append(names, k)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	buf.Write(datafile.Prefix)
	z := zip.NewWriter(&buf)
	for _, name := range names {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: fixedTime})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(t[name]); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	data, err := datafile.Encode(buf.Bytes(), FileName)
	if err != nil {
		return nil, err
	}
	sum := md5.Sum(data)
	return &Bundle{Data: data, MD5: hex.EncodeToString(sum[:]), Names: names}, nil
}
