package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	w := httptest.NewRecorder()
	New().ServeHTTP(w, r)
	if w.Code != http.StatusOK { t.Fatalf("status = %d", w.Code) }
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil { t.Fatal(err) }
	if body["ok"] != true || body["service"] != "amin-panel" { t.Fatalf("unexpected body: %#v", body) }
}

func TestCapabilitiesDoNotClaimUnimplementedProtocols(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/capabilities", nil)
	w := httptest.NewRecorder()
	New().ServeHTTP(w, r)
	if w.Code != http.StatusOK { t.Fatalf("status = %d", w.Code) }
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil { t.Fatal(err) }
	protocols, ok := body["protocols"].([]any)
	if !ok || len(protocols) != 0 { t.Fatalf("foundation must not advertise unimplemented protocols: %#v", body["protocols"]) }
}
