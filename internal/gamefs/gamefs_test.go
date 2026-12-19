package gamefs

import (
	"archive/zip"
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func archive(t *testing.T, method uint16, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	zw.Close()
	return buf.Bytes()
}

func TestUseApp(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "save.json")
	os.WriteFile(outside, []byte("save"), 0o600)
	inner := archive(t, zip.Deflate, map[string][]byte{"index.json": []byte("{}"), "download/a.png": []byte("picture")})
	app := filepath.Join(dir, "app.apk")
	files := filepath.Join(dir, "game-files")

	os.WriteFile(app, archive(t, zip.Deflate, map[string][]byte{Entry: inner}), 0o600)
	if err := UseApp(app, files); err == nil {
		t.Error("accepted a compressed archive")
	}
	os.WriteFile(app, archive(t, zip.Store, map[string][]byte{"other": inner}), 0o600)
	if err := UseApp(app, files); err == nil {
		t.Error("accepted an app without the archive")
	}
	good := filepath.Join(dir, "good.apk")
	os.WriteFile(good, archive(t, zip.Store, map[string][]byte{Entry: inner}), 0o600)
	if err := UseApp(good, files); err != nil {
		t.Fatal(err)
	}
	defer func() {
		opened.Close()
		packed, root = nil, ""
	}()
	if b, err := ReadFile(filepath.Join(files, "download", "a.png")); err != nil || string(b) != "picture" {
		t.Error(string(b), err)
	}
	if b, err := ReadFile(outside); err != nil || string(b) != "save" {
		t.Error("files outside the folder must come from the disk:", err)
	}
	if list, err := ReadDir(filepath.Join(files, "download")); err != nil || len(list) != 1 {
		t.Error(list, err)
	}
	w := httptest.NewRecorder()
	Serve(w, httptest.NewRequest("GET", "/a.png", nil), filepath.Join(files, "download", "a.png"))
	if w.Code != 200 || w.Body.String() != "picture" {
		t.Error(w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	Serve(w, httptest.NewRequest("GET", "/b.png", nil), filepath.Join(files, "download", "b.png"))
	if w.Code != 404 {
		t.Error("a missing file answered", w.Code)
	}
}
