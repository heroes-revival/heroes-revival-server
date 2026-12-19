package httpserver

import (
	"archive/zip"
	_ "embed"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"

	"revival/internal/game"
	"revival/internal/gamefs"
)

// EditorPath is where the account editor is.
const EditorPath = "/editor/"

//go:embed editor.html
var editorPage []byte

// editor serves the account editor page and its two calls. It only answers
// a browser on the computer that runs the server.
func editor(env *game.Env, gameFiles string, logger *log.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+EditorPath+"{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-ancestors 'none'")
		_, _ = w.Write(editorPage)
	})
	mux.HandleFunc("GET "+EditorPath+"icon.png", func(w http.ResponseWriter, r *http.Request) {
		icon := appIcon(gameFiles)
		if icon == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(icon)
	})
	answer := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET "+EditorPath+"data", func(w http.ResponseWriter, r *http.Request) {
		answer(w, http.StatusOK, map[string]any{"account": game.EditorState(env), "cards": env.EditorCards, "items": env.EditorItems})
	})
	mux.HandleFunc("POST "+EditorPath+"change", func(w http.ResponseWriter, r *http.Request) {
		// Another site open in the same browser cannot send this type
		// without asking first, and is never allowed.
		if r.Header.Get("Content-Type") != "application/json" {
			answer(w, http.StatusUnsupportedMediaType, map[string]any{"error": "send JSON"})
			return
		}
		var e game.Edit
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		d.DisallowUnknownFields()
		if err := d.Decode(&e); err != nil {
			answer(w, http.StatusBadRequest, map[string]any{"error": "some value is not a whole number: " + err.Error()})
			return
		}
		if err := game.ApplyEdit(env, e); err != nil {
			answer(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		logger.Printf("account changed in the editor")
		answer(w, http.StatusOK, map[string]any{"account": game.EditorState(env)})
	})
	mux.HandleFunc("GET "+EditorPath+"save", func(w http.ResponseWriter, r *http.Request) {
		data, err := env.Save.Data()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="heroes-save.json"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST "+EditorPath+"save", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			answer(w, http.StatusUnsupportedMediaType, map[string]any{"error": "send JSON"})
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
		if err == nil {
			err = env.Save.ImportData(data)
		}
		if err != nil {
			answer(w, http.StatusBadRequest, map[string]any{"error": "this file is not a save, or it is damaged"})
			logger.Printf("save not loaded: %v", err)
			return
		}
		logger.Printf("save loaded in the editor")
		answer(w, http.StatusOK, map[string]any{"account": game.EditorState(env)})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sameComputer(r) {
			http.Error(w, "The account editor only opens on the computer that runs play.", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// sameComputer says whether a request comes from this computer and was typed
// with its own address (not a site's name pointed at it), from this page.
func sameComputer(r *http.Request) bool {
	mine := func(host string) bool {
		ip := net.ParseIP(host)
		if ip == nil {
			return host == "localhost"
		}
		if ip.IsLoopback() {
			return true
		}
		local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
		return ok && ip.Equal(local.IP)
	}
	from, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !mine(from) {
		return false
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	if !mine(host) {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		return err == nil && u.Host == r.Host
	}
	return true
}

// appIcon is the icon of the player's own copy of the game, for the browser's
// tab. It is nil when there is none.
func appIcon(gameFiles string) []byte {
	for _, app := range gamefs.Apps(gameFiles) {
		z, err := zip.OpenReader(app)
		if err != nil {
			continue
		}
		defer z.Close()
		f, err := z.Open("res/drawable-xxxhdpi-v4/icon.png")
		if err != nil {
			continue
		}
		defer f.Close()
		if icon, err := io.ReadAll(f); err == nil {
			return icon
		}
	}
	return nil
}
