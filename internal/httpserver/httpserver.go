// Package httpserver connects the network to the game rules.
package httpserver

import (
	"bytes"
	"log"
	"net/http"
	"strings"
	"time"

	"revival/internal/assets"
	"revival/internal/bundle"
	"revival/internal/game"
	"revival/internal/wire"
)

// New builds the server's request handler.
func New(env *game.Env, gameFiles string, logger *log.Logger) http.Handler {
	mux := http.NewServeMux()
	files := assets.Handler(gameFiles)
	mux.Handle(assets.Prefix, logged(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The data bundle is built by the server, not read from a file.
		if r.URL.Path == assets.Prefix+bundle.FileName {
			if b, err := env.CurrentBundle(); err != nil {
				logger.Printf("data bundle: %v", err)
				http.Error(w, "data bundle could not be built", http.StatusInternalServerError)
				return
			} else if b != nil {
				w.Header().Set("Content-Type", "application/octet-stream")
				http.ServeContent(w, r, bundle.FileName, time.Time{}, bytes.NewReader(b.Data))
				return
			}
		}
		if data, ok := env.Changed[strings.TrimPrefix(r.URL.Path, assets.Prefix)]; ok {
			w.Header().Set("Content-Type", "application/octet-stream")
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
			return
		}
		files.ServeHTTP(w, r)
	})))
	mux.Handle(EditorPath, editor(env, gameFiles, logger))
	mux.Handle("/", logged(logger, calls(env, logger)))
	return mux
}

func calls(env *game.Env, logger *log.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := wire.Parse(r)
		if err != nil {
			// The game also sends analytics to other places at startup.
			// Those are not game calls, so they simply get "not found".
			http.NotFound(w, r)
			return
		}
		call, known := game.Lookup(req)
		if !known {
			logger.Printf("UNKNOWN CALL %s (api %d) params=%s", req.Name(), req.APIID, clip(req.Raw))
			if env.Config.UnknownCalls.Mode == "refuse" {
				http.Error(w, "unknown call", http.StatusNotImplemented)
				return
			}
			_ = wire.Write(w, wire.Response{Code: ""})
			return
		}
		body, err := game.Serve(env, call, req)
		if err != nil {
			// The game shows its own error dialog for a server error. The save
			// was not changed, because handlers only save on success.
			logger.Printf("ERROR %s: %v", req.Name(), err)
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
}

// logged writes one readable line per request.
func logged(logger *log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &status{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.Printf("%s %s -> %d (%d ms)", r.Method, r.URL.Path, rec.code, time.Since(start).Milliseconds())
	})
}

type status struct {
	http.ResponseWriter
	code int
}

func (s *status) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func clip(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		return s[:300] + "..."
	}
	return s
}
