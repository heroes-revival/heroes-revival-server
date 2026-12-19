// Package assets hands the game the files it downloads: pictures, sounds and
// the data bundle. They come from the game-files folder that each player
// prepares from their own copy of the game. This project ships none of them.
package assets

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"revival/internal/gamefs"
	"sort"
	"strings"
)

// Prefix is where the game asks for downloads.
const Prefix = "/main_resource/"

// Handler serves the game's downloads from dir/download under Prefix.
//
// Identical files are stored once. If dir/index.json lists aliases (extra
// names for a stored file), those names are served too. Only plain file
// names are accepted; anything that tries to leave the folder gets "not found".
func Handler(dir string) http.Handler {
	aliases := loadAliases(dir)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, Prefix)
		clean := path.Clean("/" + name)[1:]
		if name == "" || clean != name || strings.Contains(name, "\\") || strings.Contains(name, ":") {
			http.NotFound(w, r)
			return
		}
		stored := "download/" + clean
		if target, ok := aliases[clean]; ok {
			stored = target
		}
		full := filepath.Join(dir, filepath.FromSlash(stored))
		info, err := gamefs.Stat(full)
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType(name))
		gamefs.Serve(w, r, full)
	})
}

// Download is a file the game may download, as listed for the game.
type Download struct {
	Name string
	MD5  string
}

// List reads the downloadable files from dir/index.json: every stored file
// under each of its names. A missing index gives an empty list.
func List(dir string) ([]Download, error) {
	var index struct {
		Files []struct {
			Path  string   `json:"path"`
			MD5   string   `json:"md5"`
			Names []string `json:"names"`
		} `json:"files"`
	}
	data, err := gamefs.ReadFile(filepath.Join(dir, "index.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &index); err != nil {
		return nil, fmt.Errorf("index.json: %w", err)
	}
	var list []Download
	for _, f := range index.Files {
		if !strings.HasPrefix(f.Path, "download/") {
			continue
		}
		for _, name := range f.Names {
			list = append(list, Download{Name: name, MD5: f.MD5})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

// Read returns the contents of a file the game downloads.
func Read(dir, name string) ([]byte, error) {
	stored := "download/" + name
	if target, ok := loadAliases(dir)[name]; ok {
		stored = target
	}
	return gamefs.ReadFile(filepath.Join(dir, filepath.FromSlash(stored)))
}

// loadAliases reads the "aliases" map from index.json: name -> stored path.
// A missing or unreadable index simply means there are no aliases.
func loadAliases(dir string) map[string]string {
	var index struct {
		Aliases map[string]string `json:"aliases"`
	}
	data, err := gamefs.ReadFile(filepath.Join(dir, "index.json"))
	if err != nil || json.Unmarshal(data, &index) != nil {
		return nil
	}
	safe := map[string]string{}
	for name, target := range index.Aliases {
		if strings.HasPrefix(target, "download/") && path.Clean(target) == target {
			safe[name] = target
		}
	}
	return safe
}

func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".json":
		return "application/json"
	case ".ogg":
		return "audio/ogg"
	default:
		return "application/octet-stream"
	}
}
