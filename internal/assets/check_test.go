package assets

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"revival/internal/testutil"
)

func TestCheck(t *testing.T) {
	dir := testutil.TempDir(t)
	if _, err := Check(dir); !os.IsNotExist(err) {
		t.Fatalf("an empty folder has no index: %v", err)
	}
	var list []string
	for _, name := range []string{"download/a.png", "download/b.png", "download/c.png", "tables/override/x.tbl"} {
		list = append(list, fmt.Sprintf(`{"path":%q,"size":4,"sha256":"%x"}`, name, sha256.Sum256([]byte("good"))))
		full := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte("good"), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "index.json"), []byte(`{"files":[`+strings.Join(list, ",")+`]}`), 0o644)
	if r, err := Check(dir); err != nil || r.Files != 4 || len(r.Missing)+len(r.Damaged) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	os.WriteFile(filepath.Join(dir, "download", "a.png"), []byte("evil"), 0o644)
	os.Remove(filepath.Join(dir, "download", "b.png"))
	os.WriteFile(filepath.Join(dir, "tables", "override", "x.tbl"), []byte("my own"), 0o644)
	r, err := Check(dir)
	if err != nil || fmt.Sprint(r.Missing, r.Damaged) != "[download/b.png] [download/a.png]" {
		t.Fatalf("%+v %v", r, err)
	}
}
