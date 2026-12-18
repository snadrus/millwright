// Package server is the local HTTP API and static file host for the web UI.
package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"cncsim/internal/model"
	"cncsim/internal/physics"
	"cncsim/internal/samples"
	"cncsim/internal/sim"
	"cncsim/internal/simcore"
)

const maxBody = 8 << 20

// Handler serves the API and, when dir is non-empty, the static UI.
func Handler(dir string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		handleAPI(w, r)
	})
	if dir != "" {
		files := http.FileServer(http.Dir(dir))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, ".wasm") {
				w.Header().Set("Content-Type", "application/wasm")
			}
			files.ServeHTTP(w, r)
		})
	}
	return mux
}

// Listen serves until the process is stopped.
func Listen(addr, dir string) error {
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	s := &http.Server{
		Addr:              addr,
		Handler:           Handler(dir),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s.ListenAndServe()
}

func handleAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	path := r.URL.Path
	switch {
	case path == "/api/health" && r.Method == http.MethodGet:
		engine := simcore.EngineFallback
		if simcore.Available() {
			engine = simcore.EngineSimcore
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "name": "millwright", "engine": engine, "simcore": simcore.Available(),
		})
	case path == "/api/samples" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, samples.All())
	case strings.HasPrefix(path, "/api/samples/") && r.Method == http.MethodGet:
		id := strings.TrimPrefix(path, "/api/samples/")
		if id == "" || strings.Contains(id, "/") {
			http.NotFound(w, r)
			return
		}
		s, ok := samples.Get(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown sample"})
			return
		}
		writeJSON(w, http.StatusOK, s)
	case path == "/api/materials" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, physics.Library())
	case path == "/api/simulate" && r.Method == http.MethodPost:
		simulate(w, r)
	case path == "/api/simulate":
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
	default:
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

func simulate(w http.ResponseWriter, r *http.Request) {
	body := http.MaxBytesReader(w, r.Body, maxBody)
	defer body.Close()
	var req model.Request
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		status := http.StatusBadRequest
		var too *http.MaxBytesError
		if errors.As(err, &too) {
			status = http.StatusRequestEntityTooLarge
		}
		writeJSON(w, status, map[string]string{"error": "invalid request"})
		return
	}
	res, err := sim.Run(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}
