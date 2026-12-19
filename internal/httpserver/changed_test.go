package httpserver

import (
	"io"
	"net/http"
	"testing"

	"revival/internal/assets"
)

func TestChangedDownload(t *testing.T) {
	h := newHarness(t, "refuse")
	h.env.Changed = map[string][]byte{"texts_EN.bin": []byte("new")}
	resp, err := http.Get(h.srv.URL + assets.Prefix + "texts_EN.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if body, _ := io.ReadAll(resp.Body); resp.StatusCode != 200 || string(body) != "new" {
		t.Fatalf("%d %q", resp.StatusCode, body)
	}
}
