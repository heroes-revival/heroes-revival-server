package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"revival/internal/gamefs"
	"strings"
)

// Report is the result of checking the game-files folder.
type Report struct {
	Files   int      // files listed in index.json
	Missing []string // listed, but not there
	Damaged []string // there, but not as listed
}

// Check compares every file of the folder with the fingerprints in its
// index.json. Tables in tables/override are meant to be edited, so they only
// have to be there.
func Check(dir string) (Report, error) {
	var index struct {
		Files []struct {
			Path   string `json:"path"`
			Size   int64  `json:"size"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	data, err := gamefs.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil {
		return Report{}, err
	}
	if err := json.Unmarshal(data, &index); err != nil {
		return Report{}, fmt.Errorf("index.json: %w", err)
	}
	r := Report{Files: len(index.Files)}
	for _, f := range index.Files {
		name := filepath.Join(dir, filepath.FromSlash(f.Path))
		info, err := gamefs.Stat(name)
		if err != nil {
			r.Missing = append(r.Missing, f.Path)
			continue
		}
		if strings.HasPrefix(f.Path, "tables/override/") {
			continue
		}
		if info.Size() != f.Size || fingerprint(name) != f.SHA256 {
			r.Damaged = append(r.Damaged, f.Path)
		}
	}
	return r, nil
}

func fingerprint(name string) string {
	f, err := gamefs.Open(name)
	if err != nil {
		return ""
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}
