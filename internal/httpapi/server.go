package httpapi

import (
	"encoding/json"
	"net/http"
	"time"
)

type response map[string]any

func New() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, response{"ok": true, "service": "amin-panel", "time": time.Now().UTC().Format(time.RFC3339)})
	})
	mux.HandleFunc("GET /api/v1/capabilities", func(w http.ResponseWriter, r *http.Request) {
		// Capabilities are intentionally conservative. An adapter is advertised
		// only after its implementation and integration tests are shipped.
		writeJSON(w, http.StatusOK, response{
			"apiVersion": "v1",
			"product": "AMIN PANEL",
			"runtime": "native-go",
			"protocols": []any{},
			"message": "No protocol adapter is enabled in this foundation build.",
		})
	})
	mux.Handle("/", http.FileServer(http.Dir("web")))
	return securityHeaders(mux)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
