// Package gamefs reads the game files, from their folder or, when the server
// is inside a game app, from the archive stored in that app.
package gamefs

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Entry is the name of the archive inside the app. It is stored without
// compression, so it is read in place.
const Entry = "assets/heroes-data.zip"

var (
	packed *zip.Reader // the archive, when there is one
	root   string      // the folder it stands for
	opened io.Closer   // the app's file, kept open
)

// UseApp makes every file under dir come from the archive inside an app.
func UseApp(app, dir string) error {
	f, err := os.Open(app) // stays open while the server runs
	if err != nil {
		return err
	}
	if err := useFile(f, dir); err != nil {
		f.Close()
		return err
	}
	return nil
}

func useFile(f *os.File, dir string) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	outer, err := zip.NewReader(f, info.Size())
	if err != nil {
		return err
	}
	for _, e := range outer.File {
		if e.Name != Entry {
			continue
		}
		at, err := e.DataOffset()
		if err != nil {
			return err
		}
		if e.Method != zip.Store {
			return fmt.Errorf("%s is compressed", Entry)
		}
		size := int64(e.UncompressedSize64)
		inner, err := zip.NewReader(io.NewSectionReader(f, at, size), size)
		if err != nil {
			return err
		}
		packed, root, opened = inner, filepath.Clean(dir), f
		return nil
	}
	return fmt.Errorf("%s is not in the app", Entry)
}

// inside gives the name a file has in the archive.
func inside(name string) (string, bool) {
	if packed == nil {
		return "", false
	}
	rel, err := filepath.Rel(root, name)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// ReadFile is os.ReadFile.
func ReadFile(name string) ([]byte, error) {
	if in, ok := inside(name); ok {
		return fs.ReadFile(packed, in)
	}
	return os.ReadFile(name)
}

// Open is os.Open, for reading from start to end.
func Open(name string) (fs.File, error) {
	if in, ok := inside(name); ok {
		return packed.Open(in)
	}
	return os.Open(name)
}

// Stat is os.Stat.
func Stat(name string) (fs.FileInfo, error) {
	if in, ok := inside(name); ok {
		return fs.Stat(packed, in)
	}
	return os.Stat(name)
}

// ReadDir is os.ReadDir.
func ReadDir(name string) ([]fs.DirEntry, error) {
	if in, ok := inside(name); ok {
		return fs.ReadDir(packed, in)
	}
	return os.ReadDir(name)
}

// Serve answers a request with a file.
func Serve(w http.ResponseWriter, r *http.Request, name string) {
	if _, ok := inside(name); !ok {
		http.ServeFile(w, r, name)
		return
	}
	data, err := ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "cannot read the file", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, filepath.Base(name), time.Time{}, bytes.NewReader(data))
}

// Apps lists the copies of the game app to look into: the one in
// game-files/client or, inside an app, the app named by REVIVAL_APP.
func Apps(dir string) []string {
	if app := os.Getenv("REVIVAL_APP"); app != "" {
		return []string{app}
	}
	apps, _ := filepath.Glob(filepath.Join(dir, "client", "*.apk"))
	return apps
}
