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

func TestFlattenEngineClientsUsesProtocolIdentityAndInbound(t *testing.T) {
	settings,_:=json.Marshal(map[string]any{"clients":[]any{map[string]any{"id":"uuid-1","email":"alice","enable":true}}})
	inbound,_:=json.Marshal(map[string]any{"id":7,"remark":"edge-vless","port":443,"protocol":"vless","settings":string(settings)})
	rows:=flattenEngineClients([]json.RawMessage{inbound},[]string{"ALICE"},map[string]int64{"alice":1730000000},true)
	if len(rows)!=1 { t.Fatalf("rows=%#v",rows) }
	if rows[0]["inboundId"]!=7 || rows[0]["identity"]!="uuid-1" || rows[0]["email"]!="alice" {
		t.Fatalf("unexpected flattened client: %#v",rows[0])
	}
	if rows[0]["online"] != true || rows[0]["lastOnline"] != int64(1730000000) {
		t.Fatalf("live state was not projected: %#v", rows[0])
	}
}

func TestClientIdentityUsesPasswordForUserPasswordProtocols(t *testing.T) {
	got:=clientIdentity("l2tp",map[string]any{"id":"alice","password":"secret"})
	if got!="secret" { t.Fatalf("identity=%q, want password",got) }
}

func TestEngineProtocolAllowlistIncludesXrayAndVPNProtocols(t *testing.T) {
	for _, protocol := range []string{
		"pptp", "l2tp", "l2tp-raw", "openvpn", "openconnect", "sstp", "ikev2",
		"wireguard", "wg-c", "amneziawg", "awg", "gre", "mtproto", "ssh",
		"vless", "vmess", "trojan", "shadowsocks", "anytls", "tuic", "naive",
		"hysteria", "hysteria2",
	} {
		if !validProtocol(protocol) {
			t.Errorf("validProtocol(%q) = false", protocol)
		}
	}
}
